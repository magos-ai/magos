import Foundation
import MagosProtocol
import Testing

@testable import Magos

/// Each entry that ends a session `done` is a finish, also two in one read of
/// the link; a welcome, another outcome and the end of a step are none.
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
  var step = session(.waiting)
  step.task = c.id
  let store = SessionStore()
  var got: [LogEntry] = []
  let watch = store.finished.sink { got.append($0) }
  defer { watch.cancel() }
  store.replace(Overview(sessions: [session(.done), a, b, c, step]), stored: 1, servos: [])
  let (one, two) = (ended(3, b, .done), ended(4, c, .done))
  #expect(store.take(ended(2, a, .failed)))
  #expect(store.take(one))
  #expect(store.take(two))
  #expect(!store.take(two))
  #expect(store.take(ended(5, step, .done)))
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

/// A paused task stays in the tray, and nothing counts its questions.
@MainActor
@Test func aPausedTaskIsOpenAndCountsNothing() {
  func session(_ status: Status, paused: Bool?) -> Session {
    let question = Question(
      id: UUID(), header: "", text: "Merge it?", form: .text(FreeText()), secret: false,
      attachments: [], callId: nil)
    return Session(
      id: UUID(), servo: UUID(), harness: "claude", status: status, connected: true,
      questions: [question], lastStep: nil, title: "T", model: nil, startedAt: 0, endedAt: nil,
      workspace: nil, agent: nil, paused: paused, taskPaused: paused)
  }
  let store = SessionStore()
  let paused = session(.waiting, paused: true)
  store.replace(
    Overview(sessions: [paused, session(.done, paused: nil)]), stored: 1, servos: [])
  #expect(store.openTasks.map(\.id) == [paused.id])
  #expect(store.waitingCount == 0)
  #expect(store.openQuestionCount == 0)
}
