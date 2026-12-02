import AppKit
import MagosProtocol
import UserNotifications

/// Posts one notification for each question of a waiting session, and takes
/// it away when the session no longer waits on it. The ids of the questions
/// that it posted stay in UserDefaults, so a new start of the app or of the
/// core posts no question twice.
@MainActor
final class Notifier: NSObject, UNUserNotificationCenterDelegate {
  private static let key = "notifiedQuestions"
  private let store: SessionStore
  private let center = UNUserNotificationCenter.current()
  /// Whether the person allows notifications, as the settings said at their
  /// last read. A post that they do not allow fails, and its question would
  /// count as posted.
  private var allowed = false
  /// The questions that waited for a post at the last read of the settings.
  /// The settings are read again for each new question, as the person can
  /// change them while the app runs in the tray, and when the app comes to
  /// the front.
  private var checked: Set<String> = []
  /// The ids whose notifications this run took away: a lost session keeps
  /// its questions, and each entry would take them away again.
  private var removed: Set<String> = []

  init(store: SessionStore) {
    self.store = store
  }

  func start() {
    center.delegate = self
    store.changed.append { [weak self] in self?.update($0) }
    // The Dock badge shows only when the person allows badges too.
    Task {
      _ = try? await center.requestAuthorization(options: [.alert, .badge])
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
    let status = await center.notificationSettings().authorizationStatus
    allowed = status == .authorized || status == .provisional
    update(store.overview)
  }

  func update(_ overview: Overview) {
    let waiting = overview.sessions.filter { $0.status == .waiting }
    let waitingNow = Set(waiting.flatMap { $0.questions.map(\.id.uuidString) })
    let present = Set(overview.sessions.flatMap { $0.questions.map(\.id.uuidString) })
    let before = Set(UserDefaults.standard.stringArray(forKey: Self.key) ?? [])
    // An id leaves only when its question leaves the overview: a session
    // that waits again on the same question gets no second notification.
    var notified = before.intersection(present)
    let fresh = waitingNow.subtracting(notified)
    checked.formIntersection(waitingNow)
    if !fresh.isSubset(of: checked) {
      // A new question: read the settings first, and post after it.
      checked.formUnion(fresh)
      Task { await refresh() }
    } else if allowed {
      for session in waiting {
        for question in session.questions where fresh.contains(question.id.uuidString) {
          post(question, of: session)
          notified.insert(question.id.uuidString)
        }
      }
    }
    let gone = before.subtracting(waitingNow).subtracting(removed)
    remove(gone)
    removed = removed.union(gone).intersection(present)
    if notified != before {
      UserDefaults.standard.set(Array(notified), forKey: Self.key)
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
    content.title = displayTitle(session)
    content.body = question.text
    content.userInfo = ["session": session.id.uuidString]
    let id = question.id.uuidString
    // The add is asynchronous, and the remove of a question that closed
    // meanwhile can come before it: then the notification goes here.
    center.add(UNNotificationRequest(identifier: id, content: content, trigger: nil)) {
      [weak self] _ in
      Task { @MainActor in
        guard let self else { return }
        let waiting = self.store.overview.sessions.filter { $0.status == .waiting }
        if !waiting.contains(where: { $0.questions.contains { $0.id.uuidString == id } }) {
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
