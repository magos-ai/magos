import Foundation
import MagosProtocol
import Testing

@testable import Magos

/// Only an entry that ends a session `done` is a finish, not a welcome.
@MainActor
@Test func finishedHoldsOnlyLiveDone() {
  func session(_ status: Status) -> Session {
    Session(
      id: UUID(), servo: UUID(), harness: "claude", status: status, connected: true,
      questions: [], lastStep: nil, title: "T", model: nil, startedAt: 0,
      endedAt: status == .done ? 1 : nil, workspace: nil)
  }
  let (a, b) = (session(.working), session(.working))
  let store = SessionStore()
  store.replace(Overview(sessions: [session(.done), a, b]), stored: 1, servos: [])
  #expect(store.finished == nil)
  #expect(
    store.take(
      LogEntry(
        seq: 2, at: 2, servo: nil, session: a.id,
        body: .ended(Ended(outcome: .failed, text: "")))))
  #expect(store.finished == nil)
  let done = LogEntry(
    seq: 3, at: 3, servo: nil, session: b.id, body: .ended(Ended(outcome: .done, text: "")))
  #expect(store.take(done))
  #expect(store.finished == done)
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
