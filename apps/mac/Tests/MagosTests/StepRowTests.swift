import Foundation
import MagosProtocol
import Testing

@testable import Magos

private let minute = 60_000

private func step(
  _ status: Status, questions: [Question] = [], paused: Bool? = nil, step: String? = "Review"
) -> Session {
  Session(
    id: UUID(), servo: UUID(), harness: "codex", status: status, connected: true,
    questions: questions, title: "Read the change", startedAt: 0, task: UUID(), step: step,
    paused: paused)
}

/// A talk that was asked at 1 minute, and rests since `rested`.
private func talk(rested: Int? = nil) -> Talk {
  let id = UUID()
  var talk = Talk(session: id)
  talk.add(
    LogEntry(
      seq: 1, at: minute, servo: nil, session: id,
      body: .sent(Sent(command: UUID(), text: "Review it"))))
  if let rested {
    talk.add(
      LogEntry(seq: 2, at: rested, servo: nil, session: id, body: .turnEnded(TurnEnded())))
  }
  return talk
}

@Test func theWordsOfAStepThatWorks() {
  #expect(stepWords(step(.working), talk(), now: 5 * minute + 1) == "Working · 4 min")
  #expect(stepWords(step(.starting), talk(), now: minute + 1) == "Working · 1 min")
  #expect(stepWords(step(.working), nil, now: 3 * minute) == "Working · 3 min", "from its start")
}

@Test func theWordsOfAStepThatReplied() {
  #expect(
    stepWords(step(.waiting), talk(rested: 13 * minute), now: 90 * minute) == "Replied · 12 min")
  #expect(stepWords(step(.waiting), nil, now: 90 * minute) == "Replied")
}

@Test func theWordsOfAStepThatAsksOrIsPaused() {
  let asks = step(.waiting, questions: [sampleQuestion()])
  #expect(stepWords(asks, talk(rested: 2 * minute), now: 9 * minute) == "Waiting for you")
  #expect(stepWords(step(.working, paused: true), talk(), now: 9 * minute) == "Paused")
}

@Test(arguments: [
  (Status.done, "Done"), (.failed, "Failed"), (.cancelled, "Cancelled"), (.lost, "Lost"),
])
func theWordsOfAStepThatEnded(_ status: Status, _ words: String) {
  // A lost session keeps its questions.
  #expect(stepWords(step(status, questions: [sampleQuestion()]), talk(), now: 9 * minute) == words)
}

@Test func theNameOfAStepIsOneLine() {
  #expect(stepName(step(.working)) == "Review")
  #expect(stepName(step(.working, step: "\n Review the diff \nand the tests")) == "Review the diff")
  #expect(stepName(step(.working, step: nil)) == "Read the change")
  #expect(stepName(step(.working, step: " \n")) == "Read the change")
}

@Test func theToolOfAStepIsItsHarnessAndItsModel() {
  var session = step(.starting)
  #expect(stepTool(session) == "Codex")
  session.model = "gpt-5"
  #expect(stepTool(session) == "Codex · gpt-5")
}
