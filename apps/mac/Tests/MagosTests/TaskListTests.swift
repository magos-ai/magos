import Foundation
import MagosProtocol
import Testing

@testable import Magos

private let now = Date(timeIntervalSince1970: 100 * 86400)

/// The time `days` and `minutes` before now, in Unix ms.
private func ago(days: Int, minutes: Int = 0) -> Int {
  (100 * 86400 - days * 86400 - minutes * 60) * 1000
}

private func task(
  _ status: Status, started: Int = 0, ended: Int? = nil, step: String? = nil,
  paused: Bool? = nil
) -> TaskSummary {
  taskSummaries([
    Session(
      id: UUID(), servo: UUID(), harness: "claude", status: status, connected: true,
      questions: [], lastStep: nil, title: "Fix the login bug", model: nil, startedAt: started,
      endedAt: ended, workspace: nil, agent: nil, step: step, paused: paused, taskPaused: paused)
  ])[0]
}

private func list(_ tasks: [TaskSummary], keepDays: Int = 7) -> TaskList {
  TaskList(tasks, keepDays: keepDays, now: now)
}

@Test func openTasksGoByWhoseMoveItIs() {
  let paused = task(.working, started: 9, paused: true)
  let (newer, older) = (task(.working, started: 8), task(.starting, started: 7))
  let first = task(.waiting).steps[0]
  var last = task(.failed, started: 1, ended: 2).steps[0]
  last.task = first.id
  let failed = taskSummaries([first, last])[0]
  let waiting = task(.waiting, started: 1)
  #expect(
    list([paused, newer, older, failed, waiting]).open == [waiting, failed, newer, older, paused])
}

@Test func anOldTaskThatIsOpenStays() {
  let open = task(.waiting, started: ago(days: 90))
  #expect(list([open]).open == [open])
}

@Test func aFinishedTaskStaysForTheDaysOfTheSetting() {
  let inside = task(.done, ended: ago(days: 6, minutes: 23 * 60))
  let outside = task(.done, ended: ago(days: 7, minutes: 1))
  let tasks = list([outside, inside])
  #expect(tasks.finished == [inside])
  #expect(tasks.older == [outside])
  #expect(list([outside], keepDays: 0).finished == [outside], "always")
}

@Test func theTaskThatEndedLastComesFirst() {
  let long = task(.done, started: 1, ended: ago(days: 1))
  let short = task(.done, started: 2, ended: ago(days: 2))
  #expect(list([short, long]).finished == [long, short])
}

@Test func theRowNamesTheLastStep() {
  #expect(stateTitle(task(.failed, ended: 1)) == "Failed")
  #expect(stateTitle(task(.failed, ended: 1, step: "Review")) == "Review · failed")
  #expect(stateTitle(task(.working, paused: true)) == "Paused")
  #expect(stateWords(task(.working, paused: true).state) == "paused")
}
