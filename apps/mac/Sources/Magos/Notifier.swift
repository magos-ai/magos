import Foundation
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

  init(store: SessionStore) {
    self.store = store
  }

  func start() {
    center.delegate = self
    center.requestAuthorization(options: [.alert]) { _, _ in }
    store.changed.append { [weak self] in self?.update($0) }
  }

  func update(_ overview: Overview) {
    let waiting = overview.sessions.filter { $0.status == .waiting }
    let waitingNow = Set(waiting.flatMap { $0.questions.map(\.id.uuidString) })
    let present = Set(overview.sessions.flatMap { $0.questions.map(\.id.uuidString) })
    let before = Set(UserDefaults.standard.stringArray(forKey: Self.key) ?? [])
    // An id leaves only when its question leaves the overview: a session
    // that waits again on the same question gets no second notification.
    var notified = before.intersection(present)
    for session in waiting {
      for question in session.questions where !notified.contains(question.id.uuidString) {
        post(question, of: session)
        notified.insert(question.id.uuidString)
      }
    }
    center.removeDeliveredNotifications(withIdentifiers: Array(before.subtracting(waitingNow)))
    if notified != before {
      UserDefaults.standard.set(Array(notified), forKey: Self.key)
    }
  }

  /// The text of a secret question is no secret: `secret` marks its answer.
  private func post(_ question: Question, of session: Session) {
    let content = UNMutableNotificationContent()
    content.title = displayTitle(session)
    content.body = question.text
    content.userInfo = ["session": session.id.uuidString]
    center.add(
      UNNotificationRequest(identifier: question.id.uuidString, content: content, trigger: nil))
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
