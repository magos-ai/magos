import Foundation
import MagosProtocol
import Testing

@testable import Magos

/// Each entry that ends a session `done` is a finish, also two in one read of
/// the link; a welcome and another outcome are none.
@MainActor
@Test func finishedSendsEachLiveDone() {
  func session(_ status: Status) -> Session {
    Session(
      id: UUID(), servo: UUID(), harness: "claude", status: status, connected: true,
      questions: [], lastStep: nil, title: "T", model: nil, startedAt: 0,
      endedAt: status == .done ? 1 : nil, workspace: nil, agent: nil)
  }
  func ended(_ seq: Int, _ session: Session, _ outcome: Ending) -> LogEntry {
    LogEntry(
      seq: seq, at: seq, servo: nil, session: session.id,
      body: .ended(Ended(outcome: outcome, text: "")))
  }
  let (a, b, c) = (session(.working), session(.working), session(.working))
  let store = SessionStore()
  var got: [LogEntry] = []
  let watch = store.finished.sink { got.append($0) }
  defer { watch.cancel() }
  store.replace(Overview(sessions: [session(.done), a, b, c]), stored: 1, servos: [])
  let (one, two) = (ended(3, b, .done), ended(4, c, .done))
  #expect(store.take(ended(2, a, .failed)))
  #expect(store.take(one))
  #expect(store.take(two))
  #expect(!store.take(two))
  #expect(got == [one, two])
}

/// The welcome gives the Servos online, and the log adds and takes them away.
@MainActor
@Test func onlineFollowsTheLog() {
  let a = UUID()
  let b = UUID()
  let store = SessionStore()
  store.replace(Overview(sessions: []), stored: 4, servos: [a])
  #expect(store.online == [a])
  #expect(
    store.take(
      LogEntry(
        seq: 5, at: 0, servo: b, session: nil, body: .servoConnected(ServoConnected(live: [])))
    ))
  #expect(
    store.take(LogEntry(seq: 6, at: 0, servo: a, session: nil, body: .servoLost(ServoLost()))))
  #expect(store.online == [b])
  // The next welcome gives the whole set again.
  store.replace(Overview(sessions: []), stored: 6, servos: [a])
  #expect(store.online == [a])
}
