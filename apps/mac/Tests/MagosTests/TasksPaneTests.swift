import Foundation
import MagosProtocol
import Testing

@testable import Magos

@Test func keepChoicesHoldAnotherValueInItsOrder() {
  #expect(keepChoices(7).map(\.days) == [1, 7, 30, 0])
  #expect(keepChoices(7).map(\.title) == ["1 day", "7 days", "30 days", "Always"])
  #expect(keepChoices(14).map(\.days) == [1, 7, 14, 30, 0])
  #expect(keepChoices(14)[2].title == "14 days")
  #expect(keepChoices(90).map(\.days) == [1, 7, 30, 90, 0])
}

@MainActor
struct KeepTaskDaysTests {
  let core = FakeCore()
  let store: SessionStore

  init() {
    store = SessionStore(send: core.send)
    store.keepTaskDays = 7
  }

  /// The pop-up shows the choice at once, and the panel follows the core.
  @Test func aChoiceHoldsAfterItsResult() async {
    let change = store.keepTasks(days: 30)
    while core.sent.isEmpty { await Task.yield() }
    guard case .changeSettings(let sent) = core.sent[0] else {
      Issue.record("sent \(core.sent)")
      return
    }
    #expect(sent.settings == Settings(keepTaskDays: 30))
    #expect(store.keepTaskDays == 7)
    #expect(store.chosenTaskDays == 30)
    core.answer(.done)
    await change.value
    #expect(store.keepTaskDays == 30)
    #expect(store.chosenTaskDays == nil)
    #expect(store.keepRefusal == nil)
  }

  @Test func aRefusalKeepsTheOldValue() async {
    core.answer(.refused, reason: "keep the tasks for 0 to 365 days")
    await store.keepTasks(days: 30).value
    #expect(store.keepTaskDays == 7)
    #expect(store.chosenTaskDays == nil)
    #expect(store.keepRefusal == "keep the tasks for 0 to 365 days")
    core.answer(.done)
    await store.keepTasks(days: 1).value
    #expect(store.keepRefusal == nil)
  }

  /// Of two quick choices, the last one stays on the pop-up.
  @Test func theLastOfTwoChoicesShows() async {
    let first = store.keepTasks(days: 30)
    while core.sent.count < 1 { await Task.yield() }
    let second = store.keepTasks(days: 1)
    while core.sent.count < 2 { await Task.yield() }
    core.answer(.done)
    await first.value
    #expect(store.chosenTaskDays == 1)
    core.answer(.done)
    await second.value
    #expect(store.keepTaskDays == 1)
    #expect(store.chosenTaskDays == nil)
  }

  /// The core took the choice before the link broke. The value of the welcome
  /// after it can be a newer one of another client.
  @Test func aResendKeepsTheValueOfTheWelcome() async {
    core.answer(.alreadyDone)
    await store.keepTasks(days: 1).value
    #expect(store.keepTaskDays == 7)
    #expect(store.chosenTaskDays == nil)
    #expect(store.keepRefusal == nil)
  }
}
