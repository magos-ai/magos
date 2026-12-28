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
@Test func whatACommandGathersJoins() {
  let (a, b) = (UUID(), UUID())
  var parts = Gathered<Data>()
  parts.start(a)
  parts.add(Data("ab".utf8), to: a)
  parts.add(Data("x".utf8), to: b)
  parts.add(Data("c".utf8), to: a)
  #expect(parts.take(a) == Data("abc".utf8))
  #expect(parts.take(b) == Data())

  parts.start(a)
  parts.add(Data("old".utf8), to: a)
  parts.restart()
  parts.add(Data("new".utf8), to: a)
  #expect(parts.take(a) == Data("new".utf8))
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
