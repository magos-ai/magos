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
  questions: [Question] = [], endedAt: Int? = nil
) -> Session {
  Session(
    id: UUID(), servo: UUID(), harness: "claude", status: status, connected: true,
    questions: questions, lastStep: step, title: title, model: nil, startedAt: 0,
    endedAt: endedAt, workspace: nil)
}

private func agent(_ sessions: [Session], linked: Bool = true, online: Int = 1) -> WorkspaceAgent {
  WorkspaceAgent.of(sessions, linked: linked, runnersOnline: online)
}

@Test func noLinkIsOffEvenWithAWaitingSession() {
  let result = agent([session(.waiting)], linked: false)
  #expect(result.pose == .off)
  #expect(result.caption == "No link to the core")
}

@Test func waitingWithQuestionsCountsThem() {
  let two = session(.waiting, questions: [question("Merge it?"), question("Now?")])
  #expect(agent([two]).pose == .waiting)
  #expect(agent([two]).caption == "2 questions")
  #expect(agent([two]).line == "Merge it?")
  #expect(agent([session(.waiting, questions: [question("Merge it?")])]).caption == "1 question")
}

@Test func waitingWithoutQuestionsIsYourTurn() {
  let step = agent([session(.waiting, step: "Ran the tests")])
  #expect(step.pose == .waiting)
  #expect(step.caption == "Your turn")
  #expect(step.line == "Ran the tests")
  #expect(agent([session(.waiting)]).line == "Fix the login bug")
}

@Test func workingShowsTheLastStep() {
  let result = agent([session(.working, step: "Reading files")])
  #expect(result.pose == .working)
  #expect(result.caption == "Working")
  #expect(result.line == "Reading files")
  #expect(agent([session(.starting)]).line == "Fix the login bug")
}

@Test func waitingBeatsWorking() {
  #expect(agent([session(.working), session(.waiting)]).pose == .waiting)
}

@Test func offlineRunnerWithoutLiveSessionsIsOff() {
  let result = agent([session(.done, endedAt: 1000)], online: 0)
  #expect(result.pose == .off)
  #expect(result.caption == "Runner offline")
}

@Test func endedSessionIsFree() {
  let result = agent([session(.done, endedAt: 1000)])
  #expect(result.pose == .idle)
  #expect(result.caption == "Free")
  #expect(result.line == "Fix the login bug")
  #expect(result.ended == Date(timeIntervalSince1970: 1))
}

@Test func noSessionIsFree() {
  let result = agent([])
  #expect(result.pose == .idle)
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

/// The newest session gives the line: of the ended ones, and of the working
/// ones.
@Test func theNewestSessionGivesTheLine() {
  let ended = agent([
    session(.done, title: "Newest", endedAt: 2000), session(.done, title: "Older", endedAt: 1000),
  ])
  #expect(ended.line == "Newest")
  let working = agent([session(.working, step: "Newest"), session(.working, step: "Older")])
  #expect(working.line == "Newest")
}

/// A working session shows `working` also with no runner online.
@Test func workingBeatsAnOfflineRunner() {
  #expect(agent([session(.working)], online: 0).pose == .working)
}
