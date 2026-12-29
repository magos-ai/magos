import Foundation
import MagosProtocol
import Testing

@testable import Magos

private func question(_ text: String) -> Question {
  Question(
    id: UUID(), header: "", text: text, form: .text(FreeText()), secret: false,
    attachments: [], callId: nil)
}

private func session(
  _ status: Status, title: String = "Fix the login bug", step: String? = nil,
  questions: [Question] = [], endedAt: Int? = nil,
  paused: Bool? = nil
) -> Session {
  Session(
    id: UUID(), servo: UUID(), harness: "claude", status: status, connected: true,
    questions: questions, lastStep: step, title: title, model: nil, startedAt: 0,
    endedAt: endedAt, workspace: nil, agent: nil, paused: paused)
}

private func agent(_ sessions: [Session], linked: Bool = true, online: Int = 1) -> AgentStatus {
  AgentStatus.of(sessions, linked: linked, runnersOnline: online)
}

@Test func noLinkIsOffEvenWithAWaitingSession() {
  let result = agent([session(.waiting)], linked: false)
  #expect(result.state == .off)
  #expect(result.caption == "No link to the core")
}

@Test func waitingWithQuestionsCountsThem() {
  let two = session(.waiting, questions: [question("Merge it?"), question("Now?")])
  #expect(agent([two]).state == .waiting)
  #expect(agent([two]).caption == "2 questions")
  #expect(agent([two]).line == "Merge it?")
  #expect(agent([session(.waiting, questions: [question("Merge it?")])]).caption == "1 question")
}

@Test func waitingWithoutQuestionsIsYourTurn() {
  let step = agent([session(.waiting, step: "Ran the tests")])
  #expect(step.state == .waiting)
  #expect(step.caption == "Your turn")
  #expect(step.line == "Ran the tests")
  #expect(agent([session(.waiting)]).line == "Fix the login bug")
}

@Test func aQuietTaskLeavesTheAgentFree() {
  let reply = session(.waiting)
  func status(_ quiet: Set<UUID>, _ sessions: [Session]) -> AgentStatus {
    AgentStatus.of(sessions, linked: true, runnersOnline: 1, quiet: quiet)
  }
  #expect(status([], [reply]).caption == "Your turn")
  #expect(status([reply.taskID], [reply]).state == .idle)
  #expect(status([reply.taskID], [reply]).caption == "Free")
  let asks = session(.waiting, questions: [question("Merge it?")])
  #expect(status([asks.taskID], [asks, session(.working)]).state == .working)
}

@Test func workingShowsTheLastStep() {
  let result = agent([session(.working, step: "Reading files")])
  #expect(result.state == .working)
  #expect(result.caption == "Working")
  #expect(result.line == "Reading files")
  #expect(agent([session(.starting)]).line == "Fix the login bug")
}

@Test func waitingBeatsWorking() {
  #expect(agent([session(.working), session(.waiting)]).state == .waiting)
}

@Test func offlineRunnerWithoutLiveSessionsIsOff() {
  let result = agent([session(.done, endedAt: 1000)], online: 0)
  #expect(result.state == .off)
  #expect(result.caption == "Runner offline")
}

@Test func endedSessionIsFree() {
  let result = agent([session(.done, endedAt: 1000)])
  #expect(result.state == .idle)
  #expect(result.caption == "Free")
  #expect(result.line == "Fix the login bug")
  #expect(result.ended == Date(timeIntervalSince1970: 1))
}

@Test func noSessionIsFree() {
  let result = agent([])
  #expect(result.state == .idle)
  #expect(result.line == "No sessions yet")
  #expect(result.ended == nil)
}

/// The card counts the open questions of every waiting session, as the tile
/// and the badge do, and shows the question of the newest one that has one.
@Test func waitingCountsTheQuestionsOfEachWaitingSession() {
  let older = session(.waiting, questions: [question("Merge it?")])
  let newest = agent([session(.waiting, step: "Ran the tests"), older])
  #expect(newest.caption == "1 question")
  #expect(newest.line == "Merge it?")
  let two = agent([session(.waiting, questions: [question("Now?")]), older])
  #expect(two.caption == "2 questions")
  #expect(two.line == "Now?")
}

/// The newest working session gives the line.
@Test func theNewestSessionGivesTheLine() {
  let working = agent([session(.working, step: "Newest"), session(.working, step: "Older")])
  #expect(working.line == "Newest")
}

/// A working session shows `working` also with no runner online.
@Test func workingBeatsAnOfflineRunner() {
  #expect(agent([session(.working)], online: 0).state == .working)
}

/// A failed or lost session that ended last gives `failed`, with the words
/// of its status, its title and its end time.
@Test func aFailedOrLostLastSessionIsFailed() {
  let failed = agent([session(.failed, title: "Deploy", endedAt: 2000)])
  #expect(failed.state == .failed)
  #expect(failed.caption == "Failed")
  #expect(failed.line == "Deploy")
  #expect(failed.ended == Date(timeIntervalSince1970: 2))
  #expect(agent([session(.lost, endedAt: 2000)]).state == .failed)
  #expect(agent([session(.lost, endedAt: 2000)]).caption == "Lost")
}

@Test func cancelledIsFree() {
  let cancelled = agent([session(.cancelled, endedAt: 1000)])
  #expect(cancelled.state == .idle)
  #expect(cancelled.caption == "Free")
}

@Test func liveAndOfflineBeatAFailedSession() {
  let failed = session(.failed, endedAt: 2000)
  #expect(agent([session(.working), failed]).state == .working)
  #expect(agent([session(.waiting), failed]).state == .waiting)
  #expect(agent([failed], online: 0).state == .off)
}

/// `sessions` come in the order of the start; the session that ended last
/// decides.
@Test func theSessionThatEndedLastDecides() {
  let newerDone = session(.done, title: "Newer", endedAt: 1000)
  let olderFailed = session(.failed, title: "Older", endedAt: 2000)
  #expect(agent([newerDone, olderFailed]).state == .failed)
  #expect(agent([newerDone, olderFailed]).line == "Older")
  let olderDone = session(.done, title: "Older", endedAt: 3000)
  #expect(agent([newerDone, olderDone]).line == "Older")
}

@Test func aStepAtRestLeavesTheAgentFree() {
  func step(_ status: Status, of agent: Session, questions: [Question] = [], endedAt: Int? = nil)
    -> Session
  {
    var step = session(status, title: "Review", questions: questions, endedAt: endedAt)
    step.task = agent.id
    return step
  }
  func own(_ status: Status, endedAt: Int? = nil) -> Session {
    var own = session(status, endedAt: endedAt)
    own.task = own.id
    return own
  }
  let works = own(.working)
  #expect(agent([step(.waiting, of: works), works]).state == .working)
  let done = own(.done, endedAt: 1000)
  #expect(agent([step(.failed, of: done, endedAt: 2000), done]).state == .idle)

  let waits = own(.waiting)
  #expect(agent([step(.working, of: waits), waits]).state == .working, "it waits for its step")
  let asks = step(.waiting, of: waits, questions: [question("Merge it?")])
  #expect(agent([asks, waits]).caption == "1 question")
}

@Test func aPausedSessionLeavesItsAgentFree() {
  let asks = session(.waiting, questions: [question("Merge it?")], paused: true)
  let result = agent([asks, session(.working, paused: true)])
  #expect(result.state == .idle)
  #expect(result.caption == "Free")
  #expect(result.line == "")
}
