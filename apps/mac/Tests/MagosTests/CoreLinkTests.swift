import Foundation
import MagosProtocol
import Testing

@testable import Magos

/// A welcome with a list missing comes from an older core: the app reads it
/// as no list, never as an empty one.
@Test func aWelcomeWithAMissingListIsOlder() {
  let overview = Overview(sessions: [])
  let list = [
    Workspace(
      id: UUID(), name: "Personal", color: nil, glyph: nil, grants: [], projects: [], agent: nil,
      extensions: nil)
  ]
  let servos = [UUID()]
  func welcome(_ overview: Overview?, _ workspaces: [Workspace]?, _ servos: [UUID]?) -> Welcome {
    Welcome(
      version: 1, core: UUID(), stored: 0, reset: false, overview: overview, workspaces: workspaces,
      servos: servos, connectors: nil)
  }
  #expect(CoreLink.lists(of: welcome(nil, list, servos)) == nil)
  #expect(CoreLink.lists(of: welcome(overview, nil, servos)) == nil)
  #expect(CoreLink.lists(of: welcome(overview, list, nil)) == nil)
  let full = CoreLink.lists(of: welcome(overview, list, servos))
  #expect(full?.0 == overview)
  #expect(full?.1 == list)
  #expect(full?.2 == servos)
}

/// A welcome of a core from before #104 has no agents: the app reads them as
/// missing, not as an error.
@Test func aWelcomeOfAnOlderCoreHasNoAgents() throws {
  let line = Data(
    #"{"t":"welcome","version":1,"core":"019ac6a0-0000-7000-8000-000000000002","stored":0,"reset":false,"overview":{"sessions":[]},"workspaces":[{"id":"019ac6a0-0000-7000-8000-000000000050","name":"Work","grants":[],"projects":[{"id":"019ac6a0-0000-7000-8000-000000000051","name":"Magos","grants":[]}]}],"servos":[]}"#
      .utf8)
  guard case .welcome(let welcome) = try JSONDecoder().decode(Message.self, from: line),
    let workspace = welcome.workspaces?.first
  else {
    Issue.record("no welcome with a workspace")
    return
  }
  #expect(workspace.agent == nil)
  #expect(workspace.projects.first?.agents == nil)
}

/// The commands wait in the order of their sends, each one until its result.
@Test func pendingCommandsWaitForTheirResult() {
  let ids = (UUID(), UUID())
  let first = Message.cancel(Cancel(id: ids.0, session: UUID()))
  let second = Message.addWorkspace(AddWorkspace(id: ids.1, name: "Work", color: nil, glyph: nil))
  var pending = PendingCommands()
  var done: [CommandResult] = []
  pending.add(first, id: ids.0) { done.append($0) }
  pending.add(second, id: ids.1) { done.append($0) }
  #expect(pending.messages == [first, second])

  let result = CommandResult(id: ids.0, outcome: .done, reason: nil, session: nil)
  pending.finish(result)
  #expect(done == [result])
  #expect(pending.messages == [second])

  pending.finish(result)
  pending.finish(CommandResult(id: UUID(), outcome: .done, reason: nil, session: nil))
  #expect(done == [result])
  #expect(pending.messages == [second])
}

/// A core with a lasting error of its store closes the connection with no
/// result, after its welcome (#79). Each such end counts, so the line with
/// the log shows; a welcome with no command that waits, or the result of
/// the last one, ends the row.
@Test func anEndWhileACommandWaitsCounts() {
  let id = UUID()
  var pending = PendingCommands()
  pending.add(.cancel(Cancel(id: id, session: UUID())), id: id) { _ in }
  for _ in 0..<3 {
    pending.welcomed()
    pending.ended(welcomed: true)
  }
  #expect(pending.failures == 3)

  pending.welcomed()
  pending.finish(CommandResult(id: id, outcome: .done, reason: nil, session: nil))
  #expect(pending.failures == 0)
  pending.ended(welcomed: true)
  #expect(pending.failures == 0)

  pending.ended(welcomed: false)
  pending.ended(welcomed: false)
  #expect(pending.failures == 2)
  pending.welcomed()
  #expect(pending.failures == 0)
}

/// The parts of a fetch join in their order; a new connection sends the
/// fetch again whole, so its parts start again.
@Test func fetchPartsJoin() {
  let (a, b) = (UUID(), UUID())
  var parts = FetchParts()
  parts.start(a)
  parts.add(Part(id: a, data: Data("ab".utf8), last: false, error: nil))
  parts.add(Part(id: b, data: Data("x".utf8), last: true, error: nil))
  parts.add(Part(id: a, data: Data("c".utf8), last: true, error: nil))
  #expect(parts.take(a) == Data("abc".utf8))
  #expect(parts.take(b) == Data())

  parts.start(a)
  parts.add(Part(id: a, data: Data("old".utf8), last: false, error: nil))
  parts.restart()
  parts.add(Part(id: a, data: Data("new".utf8), last: true, error: nil))
  #expect(parts.take(a) == Data("new".utf8))
}

/// The entries of a read gather by its id, and a new welcome sends the read
/// again whole.
@Test func entriesGoToTheReadThatWaits() {
  func entry(_ seq: Int) -> LogEntry {
    LogEntry(seq: seq, at: 0, servo: nil, session: nil, body: .turnEnded(TurnEnded()))
  }
  let (a, b) = (UUID(), UUID())
  var reads = TaskReads()
  reads.start(a)
  reads.add(TaskEntry(id: a, entry: entry(1)))
  reads.add(TaskEntry(id: b, entry: entry(9)))
  #expect(reads.take(b) == [])
  reads.restart()
  reads.add(TaskEntry(id: a, entry: entry(1)))
  reads.add(TaskEntry(id: a, entry: entry(2)))
  #expect(reads.take(a).map(\.seq) == [1, 2])
  #expect(reads.take(a) == [])
}

/// The answer of an inspection waits for its result, and goes with it once.
@Test func anInspectAnswerWaitsForItsResult() {
  var answers = InspectAnswers()
  let id = UUID()
  answers.start(id)
  answers.add(.answer(id: id))
  #expect(answers.take(id) == .answer(id: id))
  #expect(answers.take(id) == nil)
}

/// An answer that no inspection waits for is dropped.
@Test func anAnswerOfAnotherIdIsDropped() {
  var answers = InspectAnswers()
  answers.start(UUID())
  let other = UUID()
  answers.add(.answer(id: other))
  #expect(answers.take(other) == nil)
}

/// A new connection sends each inspection that waits again: its answer
/// comes again, and the old one goes.
@Test func aReconnectDropsAnAnswer() {
  var answers = InspectAnswers()
  let id = UUID()
  answers.start(id)
  answers.add(.answer(id: id, commit: "a"))
  answers.restart()
  #expect(answers.take(id) == nil)
  answers.start(id)
  answers.restart()
  answers.add(.answer(id: id, commit: "b"))
  #expect(answers.take(id)?.commit == "b")
}

/// The app connects again each second while the core is down: the log gets
/// one line for each reason in a row, and one again after a welcome.
@Test func anEndWithTheSameReasonIsLoggedOnce() {
  var ends = LinkEnds()
  let row = ["refused", "refused", "closed", "refused"].map { ends.isNew($0) }
  #expect(row == [true, false, true, true])
  ends.connected()
  let afterWelcome = ends.isNew("refused")
  #expect(afterWelcome)
}
