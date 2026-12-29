import AppKit
import MagosProtocol
import UserNotifications
import os

/// Posts one notification for each question of a waiting session, and takes
/// it away when the session no longer waits on it. `Notices` decides; this
/// class makes the calls to macOS.
@MainActor
final class Notifier: NSObject, UNUserNotificationCenterDelegate {
  private static let key = "notifiedQuestions"
  private nonisolated static let log = Logger(
    subsystem: "dev.kalinichenko.magos", category: "notifications")
  private let store: SessionStore
  private let center = UNUserNotificationCenter.current()
  private var notices = Notices(
    posted: Set(UserDefaults.standard.stringArray(forKey: Notifier.key) ?? []))
  /// What the last read gave: the log gets a line when it changes.
  private var setting: String?

  init(store: SessionStore) {
    self.store = store
  }

  func start() {
    center.delegate = self
    store.changed.append { [weak self] overview in
      guard let self else { return }
      self.run(self.notices.update(overview))
    }
    // The Dock badge shows only when the person allows badges too.
    Task {
      do {
        _ = try await center.requestAuthorization(options: [.alert, .badge])
      } catch {
        Self.log.error(
          "The request to allow notifications failed: \(error, privacy: .public)")
      }
      await refresh()
    }
    NotificationCenter.default.addObserver(
      forName: NSApplication.didBecomeActiveNotification, object: nil, queue: .main
    ) { [weak self] _ in
      MainActor.assumeIsolated {
        _ = Task { await self?.refresh() }
      }
    }
  }

  /// Reads whether the person allows notifications, and posts what waits.
  private func refresh() async {
    let settings = await center.notificationSettings()
    let status = settings.authorizationStatus
    let setting = Self.text(settings)
    if setting != self.setting {
      self.setting = setting
      Self.log.notice("Notifications: \(setting, privacy: .public)")
    }
    run(notices.read(allowed: status == .authorized || status == .provisional))
  }

  private static func text(_ settings: UNNotificationSettings) -> String {
    switch settings.authorizationStatus {
    case .notDetermined: "no answer to the request yet."
    case .denied: "not allowed."
    case .authorized, .provisional:
      settings.alertStyle == .none ? "allowed, but with no banner." : "allowed."
    default: "status \(settings.authorizationStatus.rawValue)."
    }
  }

  private func run(_ actions: Notices.Actions) {
    if actions.read {
      Task { await refresh() }
    }
    for (question, session) in actions.post {
      post(question, of: session)
    }
    for id in actions.skipped {
      Self.log.notice(
        "Question \(id, privacy: .public) not posted: notifications are not allowed now.")
    }
    remove(actions.remove)
    save()
  }

  private func save() {
    if Set(UserDefaults.standard.stringArray(forKey: Self.key) ?? []) != notices.posted {
      UserDefaults.standard.set(Array(notices.posted), forKey: Self.key)
    }
  }

  private func remove(_ ids: Set<String>) {
    guard !ids.isEmpty else { return }
    center.removePendingNotificationRequests(withIdentifiers: Array(ids))
    center.removeDeliveredNotifications(withIdentifiers: Array(ids))
  }

  /// The text of a secret question is no secret: `secret` marks its answer.
  private func post(_ question: Question, of session: Session) {
    let content = UNMutableNotificationContent()
    // The person knows the task, not the brief of its step.
    let agent = store.overview.sessions.first { $0.id == session.taskID }
    content.title = displayTitle(agent ?? session)
    content.body = question.text
    content.userInfo = ["session": session.id.uuidString]
    let id = question.id.uuidString
    center.add(UNNotificationRequest(identifier: id, content: content, trigger: nil)) {
      [weak self] error in
      if let error {
        Self.log.error(
          "Question \(id, privacy: .public) not posted: \(error, privacy: .public)")
      } else {
        Self.log.notice("Question \(id, privacy: .public) posted.")
      }
      let failed = error != nil
      Task { @MainActor in
        guard let self else { return }
        if failed {
          self.notices.failed(id)
          self.save()
        } else if !self.notices.waits(id) {
          // The question closed while the add ran, and its remove came first.
          self.remove([id])
        }
      }
    }
  }

  /// A click on a notification opens the window with its session selected.
  nonisolated func userNotificationCenter(
    _ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse
  ) async {
    let session = (response.notification.request.content.userInfo["session"] as? String)
      .flatMap(UUID.init(uuidString:))
    await MainActor.run { store.show(session) }
  }

  /// A notification shows while the app is in front too.
  nonisolated func userNotificationCenter(
    _ center: UNUserNotificationCenter, willPresent notification: UNNotification
  ) async -> UNNotificationPresentationOptions {
    [.banner, .list]
  }
}
