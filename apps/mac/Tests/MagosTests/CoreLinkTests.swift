import Foundation
import MagosProtocol
import Testing

@testable import Magos

/// A welcome with a list missing comes from an older core: the app reads it
/// as no list, never as an empty one.
@Test func aWelcomeWithAMissingListIsOlder() {
  let overview = Overview(sessions: [])
  let list = [
    Workspace(id: UUID(), name: "Personal", color: nil, glyph: nil, grants: [], projects: [])
  ]
  let servos = [UUID()]
  func welcome(_ overview: Overview?, _ workspaces: [Workspace]?, _ servos: [UUID]?) -> Welcome {
    Welcome(
      version: 1, core: UUID(), stored: 0, reset: false, overview: overview, workspaces: workspaces,
      servos: servos)
  }
  #expect(CoreLink.lists(of: welcome(nil, list, servos)) == nil)
  #expect(CoreLink.lists(of: welcome(overview, nil, servos)) == nil)
  #expect(CoreLink.lists(of: welcome(overview, list, nil)) == nil)
  let full = CoreLink.lists(of: welcome(overview, list, servos))
  #expect(full?.0 == overview)
  #expect(full?.1 == list)
  #expect(full?.2 == servos)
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
