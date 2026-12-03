import Foundation
import MagosProtocol
import Testing

@testable import Magos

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
