import Foundation
import MagosProtocol
import Testing

@testable import Magos

private let session = UUID()

private func entry(_ seq: Int, _ at: Int, _ body: EventBody, of id: UUID = session) -> LogEntry {
  LogEntry(seq: seq, at: at, servo: nil, session: id, body: body)
}

/// The talk of entries numbered from 1, each one at its milliseconds.
private func talk(_ bodies: (Int, EventBody)...) -> Talk {
  var talk = Talk(session: session)
  for (index, (at, body)) in bodies.enumerated() { talk.add(entry(index + 1, at, body)) }
  return talk
}

private func call(_ id: String, _ name: String = "Grep", _ arg: String = "card_token") -> EventBody
{
  .toolCall(ToolCall(callId: id, name: name, arg: arg, input: "{}"))
}

private func text(_ text: String) -> EventBody { .text(AgentText(text: text)) }

private func ended(_ outcome: Ending, _ text: String = "") -> EventBody {
  .ended(Ended(outcome: outcome, text: text))
}

private func question(_ id: UUID, secret: Bool = false) -> EventBody {
  let options = [
    Option(label: "Keep it for 30 days", description: "", recommended: true),
    Option(label: "Drop it", description: "", recommended: false),
  ]
  return .question(
    Question(
      id: id, header: "Table", text: "What happens to the old table?",
      form: .choice(Choice(options: options, multiple: false, freeText: true)), secret: secret,
      attachments: []))
}

private func answered(_ id: UUID, _ options: [Int], _ text: String? = nil) -> EventBody {
  .answered(Answered(command: UUID(), question: id, options: options, text: text))
}

extension Talk {
  fileprivate var bodies: [Body] { rows.map(\.body) }
  fileprivate var actions: [Actions] {
    bodies.compactMap { if case .actions(let actions) = $0 { actions } else { nil } }
  }
}

@Test func theFirstMessageAndTheTextsAreRows() {
  let dispatched = Dispatched(command: UUID(), servo: UUID(), harness: "claude", prompt: "#23")
  let talk = talk(
    (0, .dispatched(dispatched)), (1, text("It moves billing.")),
    (2, .sent(Sent(command: UUID(), text: "Go on"))))
  #expect(talk.bodies == [.mine("#23"), .text("It moves billing."), .mine("Go on")])
  #expect(talk.rows.map(\.id) == [1, 2, 3])
}

@Test func callsBetweenTwoTextsAreOneRow() {
  let talk = talk((1_000, call("a")), (61_000, call("b", "Read")), (181_000, text("Done.")))
  #expect(talk.actions.map { $0.calls.map(\.line) } == [["Grep card_token", "Read card_token"]])
  #expect(talk.actions.map { $0.to - $0.from } == [180_000])
}

@Test(arguments: [
  EventBody.turnEnded(TurnEnded()), .sent(Sent(command: UUID(), text: "Wait")), question(UUID()),
  .paused(Paused(command: UUID())),
])
func theseCloseTheRow(_ closing: EventBody) {
  let talk = talk((0, call("a")), (1, closing), (2, call("b")))
  #expect(talk.actions.map(\.calls.count) == [1, 1])
}

@Test func aFailedCallSaysSo() {
  let failure = ToolResult(callId: "a", output: "exit 1", isError: true)
  // The result of a call can come after a text that stands under the call.
  let talk = talk((0, call("a")), (1, call("b")), (2, text("Hm.")), (3, .toolResult(failure)))
  #expect(talk.actions.first?.calls.map(\.failed) == [true, false])
}

@Test func theOutputIsNotKept() {
  let result = ToolResult(callId: "a", output: "the whole file", isError: false)
  let talk = talk((0, call("a")), (1, .toolResult(result)))
  #expect(!"\(talk)".contains("the whole file"))
}

@Test func aCallIsOneLine() throws {
  let script = "\n  cat <<E\n" + String(repeating: "a", count: 5_000)
  let lines = talk(
    (0, call("a", "Bash", script)), (1, call("b", "Bash", "x" + script)), (2, call("c", "Read", ""))
  )
  .actions[0].calls.map(\.line)
  #expect(lines == ["Bash cat <<E", "Bash x", "Read"])
  let long = talk((0, call("a", "Bash", String(repeating: "a", count: 5_000))))
  #expect(long.actions[0].calls[0].line.count <= 200)
}

@Test func aQuestionShowsWithItsAnswer() {
  let id = UUID()
  #expect(talk((0, question(id))).rows.isEmpty)
  let answer = answered(id, [0], "but tell me first")
  #expect(
    talk((0, question(id)), (1, answer)).bodies == [
      .choice(
        question: "What happens to the old table?",
        answer: "Keep it for 30 days\nbut tell me first")
    ])
}

@Test func twoQuestionsOfOneCallAreTwoRows() {
  let (a, b) = (UUID(), UUID())
  let talk = talk((0, question(a)), (1, question(b)), (2, answered(b, [1])), (3, answered(a, [0])))
  let answers = talk.bodies.map { if case .choice(_, let answer) = $0 { answer } else { "" } }
  #expect(answers == ["Drop it", "Keep it for 30 days"])
}

@Test func aSecretAnswerIsNotShown() {
  let id = UUID()
  let talk = talk((0, question(id, secret: true)), (1, answered(id, [], "hunter2")))
  #expect(talk.bodies == [.choice(question: "What happens to the old table?", answer: "Answered")])
  #expect(!"\(talk)".contains("hunter2"))
}

@Test func anUnknownOptionIsLeftOut() {
  let id = UUID()
  let talk = talk((0, question(id)), (1, answered(id, [7, -1], "yes")))
  #expect(talk.bodies == [.choice(question: "What happens to the old table?", answer: "yes")])
}

@Test func anEndShowsOnlyAFailure() {
  #expect(talk((0, ended(.failed, "limit"))).bodies == [.failure("limit")])
  #expect(talk((0, ended(.done, "All done."))).rows.isEmpty)
  #expect(talk((0, ended(.cancelled, "killed"))).rows.isEmpty)
}

@Test func aFailureWithNoTextStillSaysSo() {
  #expect(talk((0, ended(.failed, " \n"))).bodies == [.failure("The session failed.")])
  #expect(talk((0, .sessionLost(SessionLost()))).bodies == [.failure("The session was lost.")])
}

@Test func aForeignLinkHasNoAddress() {
  let own = LinkRef(id: UUID(), url: "https://a.example/1", title: "Pull request 1")
  let foreign = LinkRef(id: UUID(), url: "file:///x", title: "A file")
  #expect(
    talk((0, .link(own)), (1, .link(foreign))).bodies == [
      .link(title: "Pull request 1", url: URL(string: "https://a.example/1")),
      .link(title: "A file", url: nil),
    ])
}

@Test func aFileShowsItsName() {
  let file = FileRef(
    id: UUID(), name: "report.pdf", mediaType: "application/pdf", size: 1, sha256: "")
  #expect(talk((0, .file(file))).bodies == [.file("report.pdf")])
}

@Test func theSameEntriesTwiceAddNothing() {
  var talk = Talk(session: session)
  let entries = [entry(1, 0, text("One")), entry(2, 1, call("a"))]
  for entry in entries + entries { talk.add(entry) }
  #expect(talk.rows.count == 2)
  #expect(talk.actions.map(\.calls.count) == [1])
}

@Test func anotherSessionAddsNoRow() {
  var talk = Talk(session: session)
  talk.add(entry(4, 0, text("Not here"), of: UUID()))
  #expect(talk.rows.isEmpty)
  #expect(talk.last == 4)
}

private func started(_ prompt: String = "Review it", task: UUID? = session) -> EventBody {
  .dispatched(
    Dispatched(command: UUID(), servo: UUID(), harness: "codex", prompt: prompt, task: task))
}

@Test func aStepIsARowWhereItStarted() {
  let step = UUID()
  var talk = Talk(session: session)
  talk.add(entry(1, 0, text("I start a review.")))
  talk.add(entry(2, 1, started(), of: step))
  talk.add(entry(3, 2, text("Found it."), of: step))
  talk.add(entry(4, 3, text("Until then I wait.")))
  #expect(talk.bodies == [.text("I start a review."), .step(step), .text("Until then I wait.")])
}

@Test func twoStepsAreTwoRows() {
  let (a, b) = (UUID(), UUID())
  var talk = Talk(session: session)
  talk.add(entry(1, 0, started(), of: a))
  talk.add(entry(2, 0, started(), of: b))
  talk.add(entry(3, 0, started(task: UUID()), of: UUID()))
  #expect(talk.bodies == [.step(a), .step(b)])
}

@Test func theMessageOfAStepIsNoRow() {
  let told = Sent(command: UUID(), text: "The step ended its turn.", step: UUID())
  let talk = talk((0, call("a")), (1, .sent(told)), (2, call("b")))
  #expect(talk.rows.count == 1)
  #expect(talk.actions.map(\.calls.count) == [2])
}

@Test func aSecondMessageStartsTheTimeAgain() {
  let end = (90, EventBody.turnEnded(TurnEnded()))
  let first = talk((10, started()), (20, text("Two findings.")), end)
  #expect(first.asked == 10)
  #expect(first.rested == 90)
  let sent = EventBody.sent(Sent(command: UUID(), text: "Fix them"))
  let second = talk((10, started()), end, (200, sent))
  #expect(second.asked == 200)
  #expect(second.rested == nil)
}

/// The answer to a question starts the next turn too, and its time.
@Test func anAnswerStartsTheTimeAgain() {
  let id = UUID()
  let talk = talk(
    (10, started()), (20, question(id)), (30, .turnEnded(TurnEnded())), (40, answered(id, [0])))
  #expect(talk.asked == 40, "not the wait for the person")
  #expect(talk.rested == nil)
}

private struct CaseFile: Decodable { let entries: [LogEntry] }

@Test func theCaseFilesFold() throws {
  let folder = URL(filePath: #filePath).deletingLastPathComponent()
    .appending(path: "../../../../packages/protocol/cases")
  let files = try FileManager.default.contentsOfDirectory(
    at: folder, includingPropertiesForKeys: nil)
  #expect(files.count >= 6)
  for file in files {
    let entries = try JSONDecoder().decode(CaseFile.self, from: Data(contentsOf: file)).entries
    for id in Set(entries.compactMap(\.session)) {
      var talk = Talk(session: id)
      for entry in entries { talk.add(entry) }
      #expect(talk.last == entries.map(\.seq).max(), "\(file.lastPathComponent)")
      let answers = entries.count {
        if $0.session == id, case .answered = $0.body { true } else { false }
      }
      let choices = talk.bodies.count { if case .choice = $0 { true } else { false } }
      #expect(choices == answers, "\(file.lastPathComponent)")
    }
  }
}

@Test func aSpanIsItsLargestUnit() {
  // The region of the Mac chooses between "20 sec" and "20 secs".
  #expect(spanWords(20_000, width: .abbreviated).hasPrefix("20 sec"))
  #expect(spanWords(200_000, width: .abbreviated).hasPrefix("3 min"))
  #expect(spanWords(3_700_000, width: .abbreviated).hasPrefix("1 h"))
  #expect(spanWords(0, width: .wide) == "1 second")
}

/// Two calls can run at a time, and the later one can end first.
@Test func theLineShowsACallThatRuns() {
  func result(_ id: String) -> EventBody {
    .toolResult(ToolResult(callId: id, output: "", isError: false))
  }
  let (a, b) = (call("a", "Bash", "make test"), call("b"))
  #expect(talk((0, a), (1, b)).actions.first?.current?.id == "b")
  #expect(talk((0, a), (1, b), (2, result("b"))).actions.first?.current?.id == "a")
  let all = talk((0, a), (1, b), (2, result("b")), (3, result("a")))
  #expect(all.actions.first?.current?.id == "b", "until the next row")
}

/// The calls from before a pause are not what the agent does after it.
@Test func aPauseClosesTheCalls() {
  #expect(talk((0, call("a"))).gathers)
  #expect(!talk((0, call("a")), (1, .paused(Paused(command: UUID())))).gathers)
}
