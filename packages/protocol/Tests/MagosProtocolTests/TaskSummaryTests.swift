import Foundation
import Testing

@testable import MagosProtocol

private let task = UUID()

/// A step of the task `task`. The first one has its id.
private func step(
  _ status: Status, first: Bool = false, at: Int = 1, questions: Int = 0, paused: Bool? = nil,
  taskPaused: Bool? = nil, endedAt: Int? = nil
) -> Session {
  Session(
    id: first ? task : UUID(), servo: UUID(), harness: "claude", status: status, connected: true,
    questions: (0..<questions).map { _ in
      Question(
        id: UUID(), header: "", text: "Merge it?", form: .text(FreeText()), secret: false,
        attachments: [], callId: nil)
    },
    lastStep: nil, title: "T", model: nil, startedAt: first ? 0 : at, endedAt: endedAt,
    workspace: nil, agent: nil, task: task, paused: paused, taskPaused: taskPaused)
}

private func only(_ steps: Session...) throws -> TaskSummary {
  let tasks = taskSummaries(steps)
  try #require(tasks.count == 1)
  return tasks[0]
}

@Test func pausedTask() throws {
  let summary = try only(
    step(.done, first: true, taskPaused: true, endedAt: 1), step(.working, paused: true))
  #expect(summary.state == .paused)
  #expect(summary.isOpen)
}

@Test func pausedTaskWhoseStepsAllEndedIsOpen() throws {
  let summary = try only(step(.done, first: true, taskPaused: true, endedAt: 1))
  #expect(summary.state == .paused)
  #expect(summary.isOpen)
  #expect(summary.endedAt == nil)
}

/// A message woke one step of a paused task: the paused steps say nothing.
@Test func pausedTaskWithAWokenStep() throws {
  let summary = try only(
    step(.working, first: true, taskPaused: true),
    step(.waiting, questions: 1, paused: true))
  #expect(summary.state == .status(.working))
}

@Test func anOpenQuestionBeatsWork() throws {
  let summary = try only(step(.waiting, first: true, questions: 1), step(.working))
  #expect(summary.state == .status(.waiting))
}

/// A lost session keeps its questions, but it has ended.
@Test func theQuestionOfALostStepDoesNotWait() throws {
  let summary = try only(
    step(.lost, first: true, questions: 1, endedAt: 1), step(.working, questions: 0))
  #expect(summary.state == .status(.working))
}

@Test func workBeatsAStepThatWaitsForItsNextMessage() throws {
  #expect(try only(step(.waiting, first: true), step(.starting)).state == .status(.working))
}

@Test(arguments: [Status.failed, .lost])
func aFailedStepLeavesTheStateOfTheAgent(_ status: Status) throws {
  let summary = try only(step(.waiting, first: true), step(status, endedAt: 2))
  #expect(summary.state == .status(.waiting))
}

/// The task stays open: the person still has the step to finish.
@Test func aFailedAgentBeatsAStepAtRest() throws {
  let summary = try only(step(.failed, first: true, endedAt: 1), step(.waiting))
  #expect(summary.state == .status(.failed))
  #expect(summary.isOpen)
}

@Test func anEndedTaskHasTheStatusOfItsAgent() throws {
  let summary = try only(
    step(.failed, first: true, endedAt: 9), step(.done, endedAt: 5))
  #expect(summary.state == .status(.failed))
  #expect(!summary.isOpen)
  #expect(summary.endedAt == 9)
}

/// A session of an older build names no task: it is a task of one step.
@Test func aSessionWithNoTaskIsATask() {
  let old = Session(
    id: UUID(), servo: UUID(), harness: "claude", status: .working, connected: true,
    questions: [], lastStep: nil, title: "Old", model: nil, startedAt: 5, endedAt: nil,
    workspace: nil, agent: nil)
  let tasks = taskSummaries([step(.working), step(.done, first: true, endedAt: 1), old])
  #expect(tasks.map(\.id) == [old.id, task])
  #expect(tasks[0].steps == [old])
  #expect(tasks[1].steps.map(\.startedAt) == [0, 1])
}

@Test func aPausedSessionNeitherWaitsNorWorks() {
  #expect(step(.waiting).waits)
  #expect(!step(.waiting, paused: true).waits)
  #expect(step(.starting).works)
  #expect(!step(.working, paused: true).works)
}

@Test func theFirstSessionIsTheAgent() throws {
  let agent = step(.waiting, first: true)
  let review = step(.working)
  #expect(!agent.isStep)
  #expect(review.isStep)
  #expect(try only(review, agent).agent == agent)
  var old = agent
  old.task = nil
  #expect(!old.isStep, "a session of an older build")
}

@Test func theQuestionsOfTheAgentComeFirst() throws {
  let agent = step(.waiting, first: true, questions: 1)
  let review = step(.waiting, at: 1, questions: 2)
  let lost = step(.lost, at: 2, questions: 1, endedAt: 3)
  #expect(try only(lost, review, agent).openQuestions == agent.questions + review.questions)
}

/// The clock of the core can go back between two steps.
@Test func theFirstStepHasTheIdOfTheTask() throws {
  let summary = try only(step(.working, at: -5), step(.done, first: true, endedAt: 1))
  #expect(summary.steps[0].id == task)
}

@Test func thePauseIsOfferedOnlyWhereTheCoreTakesIt() throws {
  let offers = { (steps: [Session]) in
    let task = taskSummaries(steps)[0]
    return [task.canPause, task.canContinue]
  }
  #expect(offers([step(.working, first: true)]) == [true, false])
  #expect(offers([step(.done, first: true, endedAt: 1)]) == [false, false])
  #expect(offers([step(.waiting, first: true, paused: true, taskPaused: true)]) == [false, true])
  let woken = [step(.working, first: true, taskPaused: true), step(.waiting, paused: true)]
  #expect(offers(woken) == [true, true], "a message woke a step")
  var old = step(.working, first: true)
  old.task = nil
  #expect(offers([old]) == [false, false], "the task is from an older build")
}
