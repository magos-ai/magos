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
  paused: Bool? = nil, title: String = "Fix the login bug"
) -> TaskSummary {
  taskSummaries([
    Session(
      id: UUID(), servo: UUID(), harness: "claude", status: status, connected: true,
      questions: [], lastStep: nil, title: title, model: nil, startedAt: started,
      endedAt: ended, workspace: nil, agent: nil, step: step, paused: paused, taskPaused: paused)
  ])[0]
}

private func list(_ tasks: [TaskSummary], keepDays: Int = 7) -> TaskList {
  TaskList(tasks, keepDays: keepDays, now: now)
}

@Test func openTasksGoByWhoseMoveItIs() {
  let paused = task(.working, started: 9, paused: true)
  let (newer, older) = (task(.working, started: 8), task(.starting, started: 7))
  let first = task(.failed, ended: 2).agent
  var last = task(.waiting, started: 1).agent
  last.task = first.id
  let failed = taskSummaries([first, last])[0]
  let waiting = task(.waiting, started: 1)
  #expect(
    list([paused, newer, older, failed, waiting]).open == [waiting, failed, newer, older, paused])
}

@Test func aSeenReplyStandsWithTheWorkingOnes() {
  var asks = task(.waiting, started: 1).steps[0]
  asks.questions = [sampleQuestion()]
  let question = taskSummaries([asks])[0]
  let first = task(.failed, ended: 2).agent
  var last = task(.waiting, started: 1).agent
  last.task = first.id
  let failed = taskSummaries([first, last])[0]
  let (newer, older) = (task(.working, started: 9), task(.working, started: 7))
  let (reply, paused) = (task(.waiting, started: 8), task(.working, started: 10, paused: true))
  let tasks = [paused, newer, reply, older, failed, question]
  #expect(
    TaskList(tasks, keepDays: 7, now: now, quiet: [reply.id]).open
      == [question, failed, newer, reply, older, paused])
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
  #expect(list([outside], keepDays: 0).finished == [outside], "always")
}

@Test func theTaskThatEndedLastComesFirst() {
  let long = task(.done, started: 1, ended: ago(days: 1))
  let short = task(.done, started: 2, ended: ago(days: 2))
  #expect(list([short, long]).finished == [long, short])
}

@Test func theStepNamesTheStateWhileItWorks() {
  var agent = task(.waiting).agent
  func title(_ status: Status) -> String {
    var step = task(status, started: 1, step: "Review").agent
    step.task = agent.id
    return stateTitle(taskSummaries([agent, step])[0])
  }
  #expect(title(.working) == "Review · working")
  #expect(title(.waiting) == "Replied")
  #expect(title(.failed) == "Replied")
  agent.questions = [sampleQuestion()]
  #expect(title(.waiting) == "Waiting for you")
  #expect(title(.working) == "Waiting for you")
}

@Test func theWordsOfAState() {
  #expect(stateTitle(task(.failed, ended: 1)) == "Failed")
  #expect(stateTitle(task(.working, paused: true)) == "Paused")
  #expect(stateWords(task(.working, paused: true).state) == "paused")
}

@Test func theWordsOfAReply() {
  #expect(stateTitle(task(.waiting)) == "Replied")
  var asks = task(.waiting).steps[0]
  asks.questions = [sampleQuestion()]
  #expect(stateTitle(taskSummaries([asks])[0]) == "Waiting for you")
}

@Test func theFilterFindsAPartOfTheNameInAnyCaseAndWithNoAccents() {
  let billing = task(.working, title: "#21 Billing migration")
  let menu = task(.done, ended: 2, title: "Café menu")
  let prices = task(.done, ended: 1, title: "Поднять Цены")
  let page = list([billing, menu, prices], keepDays: 0)
  #expect(page.named("bill", closed: false) == [billing])
  #expect(page.named("#21", closed: false) == [billing])
  #expect(page.named(" CAFE ", closed: false) == [menu])
  #expect(page.named("цены", closed: false) == [prices])
  #expect(page.named("shop", closed: false) == [])
}

@Test func theFilterTakesTheNameThatTheRowShows() {
  let end = String(repeating: "long ", count: 60) + "needle"
  let long = task(.done, ended: 2, title: end)
  let blank = task(.done, ended: 1, title: " ")
  let page = list([long, blank], keepDays: 0)
  #expect(page.named("needle", closed: false) == [long])
  #expect(page.named("claude", closed: false) == [blank], "it shows its harness")
}

@Test func thePageShowsTheOpenTasksFirstAndClosedOnlyTheEndedOnes() {
  let working = task(.working, started: 1)
  let waiting = task(.waiting, started: 2)
  let old = task(.done, ended: ago(days: 90))
  let new = task(.failed, ended: ago(days: 1))
  let page = list([working, waiting, old, new], keepDays: 0)
  #expect(page.named("", closed: false) == [waiting, working, new, old])
  #expect(page.named("  ", closed: true) == [new, old])
  #expect(page.named("login", closed: true) == [new, old])
}

@Test func thePageGroupsTheOpenTasksAndThenEachMonth() {
  let month = { (ms: Int) in
    Date(timeIntervalSince1970: Double(ms) / 1000).formatted(
      .dateTime.month(.wide).year().locale(.app()))
  }
  let open = task(.waiting, started: 1, title: "Fix it")
  let first = task(.done, ended: ago(days: 1), title: "Fix the menu")
  let second = task(.failed, ended: ago(days: 2), title: "Draw it")
  let old = task(.done, ended: ago(days: 70), title: "Fix the form")
  let page = list([open, first, second, old], keepDays: 0)
  let (new, past) = (month(ago(days: 1)), month(ago(days: 70)))
  #expect(
    page.sections("", closed: false) == [
      TaskSection(title: "Open", tasks: [open]), TaskSection(title: new, tasks: [first, second]),
      TaskSection(title: past, tasks: [old]),
    ])
  #expect(page.sections("draw", closed: false) == [TaskSection(title: new, tasks: [second])])
  #expect(page.sections("", closed: true).map(\.title) == [new, past])
  #expect(page.sections("shop", closed: false) == [])
}

@Test func theDateIsTheEndOfAClosedTaskAndTheStartOfAnOpenOne() {
  let day = { (ms: Int, style: Date.FormatStyle) in
    Date(timeIntervalSince1970: Double(ms) / 1000).formatted(
      style.day().month(.abbreviated).locale(.app()))
  }
  let (start, end) = (ago(days: 9), ago(days: 2))
  #expect(dateWords(task(.done, started: start, ended: end), now: now) == day(end, .dateTime))
  #expect(dateWords(task(.working, started: start), now: now) == "since \(day(start, .dateTime))")
  let lastYear = ago(days: 200)
  #expect(
    dateWords(task(.working, started: lastYear), now: now)
      == "since \(day(lastYear, .dateTime.year()))")
}

@Test func theRowSaysWhatTheTaskDoesOrHowItWent() {
  var asks = task(.waiting).steps[0]
  #expect(detailWords(taskSummaries([asks])[0]) == nil, "its turn ended, with no question")
  asks.questions = [
    Question(
      id: UUID(), header: "Tax", text: "Round each line?", form: .text(FreeText()), secret: false,
      attachments: [])
  ]
  #expect(detailWords(taskSummaries([asks])[0]) == "Round each line?")

  var works = task(.working).steps[0]
  works.lastStep = "Edit menu.swift"
  #expect(detailWords(taskSummaries([works])[0]) == "Edit menu.swift")
  var next = task(.working, started: works.startedAt + 1).steps[0]
  next.task = works.id
  next.lastStep = "Run the tests"
  #expect(detailWords(taskSummaries([works, next])[0]) == "Run the tests", "the last step")
  works.paused = true
  works.taskPaused = true
  #expect(detailWords(taskSummaries([works])[0]) == nil, "a paused task does nothing")

  let hour = 3_600_000
  let spec = task(.done, started: 0, ended: hour).steps[0]
  #expect(detailWords(taskSummaries([spec])[0]) == "took 1 hour")
  let day = task(.done, started: 0, ended: 24 * hour - 1).steps[0]
  #expect(detailWords(taskSummaries([day])[0]) == "took 23 hours", "not 24 hours")
  let short = task(.failed, started: 0, ended: 400).steps[0]
  #expect(detailWords(taskSummaries([short])[0]) == "took 1 second", "not 0 seconds")
  var review = task(.failed, started: 2 * hour, ended: 50 * hour).steps[0]
  review.task = spec.id
  #expect(detailWords(taskSummaries([spec, review])[0]) == "1 step · took 2 days")
  var tests = task(.done, started: hour, ended: 2 * hour).steps[0]
  tests.task = spec.id
  #expect(detailWords(taskSummaries([spec, tests, review])[0]) == "2 steps · took 2 days")
}

@Test func theWordsOfATimeAreEnglishOnEachMac() {
  let russian = Locale.app(on: Locale(identifier: "ru_RU"))
  #expect(Duration.seconds(7200).formatted(.units(width: .wide).locale(russian)) == "2 hours")
}
