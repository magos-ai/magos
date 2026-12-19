import Foundation
import MagosProtocol
import Testing

@testable import Magos

private let sha = String(repeating: "a", count: 40)
private let next = String(repeating: "b", count: 40)

/// A core that records each inspection and answers it when the test says
/// so. An answer before the inspection comes waits for it.
@MainActor
private final class FakeInspector {
  private(set) var sent: [Inspect] = []
  private var calls: [(Inspect, CheckedContinuation<(CommandResult, Inspected?), Never>)] = []
  private var answers: [(Outcome, String?, (UUID) -> Inspected?)] = []

  func inspect(_ m: Inspect) async -> (CommandResult, Inspected?) {
    sent.append(m)
    if !answers.isEmpty {
      return Self.reply(m, answers.removeFirst())
    }
    return await withCheckedContinuation { calls.append((m, $0)) }
  }

  /// Answers the oldest inspection that waits, or the next one to come.
  func answer(
    _ outcome: Outcome, reason: String? = nil,
    _ answer: @escaping (UUID) -> Inspected? = { _ in nil }
  ) {
    guard !calls.isEmpty else {
      answers.append((outcome, reason, answer))
      return
    }
    let (m, continuation) = calls.removeFirst()
    continuation.resume(returning: Self.reply(m, (outcome, reason, answer)))
  }

  private static func reply(_ m: Inspect, _ a: (Outcome, String?, (UUID) -> Inspected?))
    -> (CommandResult, Inspected?)
  {
    (CommandResult(id: m.id, outcome: a.0, reason: a.1, session: nil), a.2(m.id))
  }
}

@MainActor
final class LibraryChecksTests {
  private let core = FakeInspector()
  private let checks: LibraryChecks
  private let item = Extension.item(
    source: "https://h.example/acme/craft.git", path: "skills/x", commit: sha)

  init() {
    checks = LibraryChecks { [core] in await core.inspect($0) }
  }

  /// A check asks for the last release, from the pinned commit, of no
  /// Servo, and keeps its answer by the id of the item.
  @Test func aCheckSendsFromAndNoRef() async {
    core.answer(.done) { .answer(id: $0, commit: next, diff: "d", ahead: true) }
    checks.check([item])
    #expect(checks.checking.contains(item.id))
    await checks.running?.value
    #expect(
      core.sent.map { [$0.source, $0.path, $0.ref, $0.from] } == [
        [item.source, "skills/x", nil, sha]
      ])
    #expect(core.sent.first?.servo == nil)
    #expect(checks.answers[item.id]?.commit == next)
    #expect(!checks.checking.contains(item.id))
  }

  /// A failed check keeps the last answer, and its error; a check that
  /// works again drops the error.
  @Test func aFailedCheckKeepsTheLastAnswerAndItsError() async {
    core.answer(.done) { .answer(id: $0, commit: next) }
    checks.check([item])
    await checks.running?.value
    core.answer(.done) { .answer(id: $0, error: "the source has no ref HEAD") }
    checks.check([item])
    await checks.running?.value
    #expect(checks.answers[item.id]?.commit == next)
    #expect(checks.failures[item.id] == "the source has no ref HEAD")
    core.answer(.done) { .answer(id: $0, commit: next) }
    checks.check([item])
    await checks.running?.value
    #expect(checks.failures[item.id] == nil)
  }

  /// The page opened again while its checks run: an item whose check runs
  /// gets no second one.
  @Test func aSecondCheckOfAnItemThatRunsSendsNothing() async {
    checks.check([item])
    let first = checks.running
    checks.check([item])
    // The second answer waits for an inspection that the check must not
    // send: a second one takes it, and the count fails in place of a hang.
    core.answer(.done) { .answer(id: $0, commit: next) }
    core.answer(.done) { .answer(id: $0, commit: next) }
    await first?.value
    await checks.running?.value
    #expect(core.sent.count == 1)
  }

  /// A refused or an unavailable read comes back as an answer with the
  /// reason in its error.
  @Test func aRefusedReadGivesItsReasonAsTheError() async {
    core.answer(.unavailable, reason: "no Servo is connected")
    let answer = await checks.read(source: item.source, path: nil, ref: "v1", from: nil)
    #expect(answer.error == "no Servo is connected")
    #expect(core.sent.first?.ref == "v1")
    core.answer(.unavailable, reason: "the Servo failed") { .answer(id: $0, error: "no such ref") }
    #expect(
      await checks.read(source: item.source, path: nil, ref: "v9", from: nil).error == "no such ref"
    )
    core.answer(.done) { .answer(id: $0, commit: next) }
    #expect(await checks.read(source: item.source, path: nil, ref: nil, from: nil).commit == next)
  }

  /// The contents read the pinned commit, and keep the release of the item:
  /// a Servo names no ref for a full commit id.
  @Test func theContentsKeepTheReleaseOfTheItem() async {
    let pinned = Extension.item(source: item.source, path: "skills/x", commit: sha, ref: "v2.14.0")
    core.answer(.done) { .answer(id: $0, commit: sha) }
    #expect(await checks.contents(of: pinned).ref == "v2.14.0")
    #expect(core.sent.first?.ref == sha)
    #expect(core.sent.first?.from == nil)
    #expect(core.sent.first?.path == "skills/x")
  }
}

/// The lines under a group: each failed check by the order of the items,
/// or, with no Servo online, one line and none of the failures, which may
/// be old. A group with no item gets none.
@Test func theLinesOfTheChecks() {
  let craft = Extension.item(commit: sha, name: "craft")
  let docs = Extension.item(commit: sha, name: "docs")
  let failures = [docs.id: "the source has no ref HEAD", craft.id: "no route to host"]
  #expect(
    checkLines([craft, docs], failures: failures, online: true) == [
      "Could not look for a new version of craft: no route to host.",
      "Could not look for a new version of docs: the source has no ref HEAD.",
    ])
  #expect(
    checkLines([craft], failures: failures, online: false) == [
      "Could not look for new versions: no Servo is connected."
    ])
  #expect(checkLines([], failures: [:], online: false).isEmpty)
}
