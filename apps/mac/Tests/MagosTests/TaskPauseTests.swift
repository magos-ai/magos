import Foundation
import MagosProtocol
import Testing

@testable import Magos

/// The pause of a task and the way on, as the menus of a row send them.
@MainActor
final class TaskPauseTests {
  private let core = FakeCore()
  private let store: SessionStore
  private let task = UUID()

  init() {
    store = SessionStore(send: core.send)
  }

  @Test func aPauseAndAWayOnNameTheTask() async {
    core.answer(.done)
    await store.pause(task).value
    core.answer(.alreadyDone)
    await store.goOn(task).value
    guard case .pauseTask(let pause) = core.sent[0], case .continueTask(let goOn) = core.sent[1]
    else {
      Issue.record("sent \(core.sent)")
      return
    }
    #expect([pause.task, goOn.task] == [task, task])
    #expect(store.taskRefusals == [:])
  }

  @Test func theRowSaysWhyTheCoreRefused() async {
    core.answer(.refused, reason: "update the Servo")
    await store.pause(task).value
    #expect(store.taskRefusals == [task: "update the Servo"])
    core.answer(.done)
    await store.pause(task).value
    #expect(store.taskRefusals == [:], "the next command clears it")
  }

  @Test func aLaterResultClearsTheRefusalOfAnOlderCommand() async {
    core.answer(.refused, reason: "update the Servo")
    let older = store.pause(task)
    let newer = store.goOn(task)
    await older.value
    #expect(store.taskRefusals == [task: "update the Servo"])
    core.answer(.done)
    await newer.value
    #expect(store.taskRefusals == [:])
  }

  @Test func aCoreThatGoesAwayIsSaidToo() async {
    core.answer(.unavailable)
    await store.goOn(task).value
    #expect(store.taskRefusals == [task: "The core did not change the task."])
  }
}
