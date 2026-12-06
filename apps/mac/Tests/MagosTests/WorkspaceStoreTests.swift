import Foundation
import MagosProtocol
import Testing

@testable import Magos

/// A core that records each command and answers it when the test says so.
/// An answer before the command comes waits for it.
@MainActor
private final class FakeCore {
  private(set) var sent: [Message] = []
  private var calls: [(id: UUID, continuation: CheckedContinuation<CommandResult, Never>)] = []
  private var answers: [(Outcome, String?)] = []

  func send(_ message: Message, _ id: UUID) async -> CommandResult {
    sent.append(message)
    if !answers.isEmpty {
      let (outcome, reason) = answers.removeFirst()
      return CommandResult(id: id, outcome: outcome, reason: reason, session: nil)
    }
    return await withCheckedContinuation { calls.append((id, $0)) }
  }

  /// Answers the oldest command that waits, or the next one to come.
  func answer(_ outcome: Outcome, reason: String? = nil) {
    guard !calls.isEmpty else {
      answers.append((outcome, reason))
      return
    }
    let call = calls.removeFirst()
    call.continuation.resume(
      returning: CommandResult(id: call.id, outcome: outcome, reason: reason, session: nil))
  }
}

private func workspace(_ name: String, id: UUID = UUID()) -> Workspace {
  Workspace(id: id, name: name, color: nil, glyph: nil, grants: [], projects: [], agent: nil)
}

private func session(
  _ workspace: UUID?, status: Status = .done, questions: Int = 0, startedAt: Int = 0
) -> Session {
  let question = Question(
    id: UUID(), header: "", text: "Merge it?", form: .text(FreeText()), secret: false,
    attachments: [], callId: nil)
  return Session(
    id: UUID(), servo: UUID(), harness: "claude", status: status, connected: true,
    questions: Array(repeating: question, count: questions), lastStep: nil,
    title: "Fix the login bug", model: nil, startedAt: startedAt, endedAt: nil,
    workspace: workspace, agent: nil)
}

/// Defaults kept in memory: a test writes no file, and no other process reads
/// them. A file that `removePersistentDomain` empties stays, and cfprefsd
/// writes it again after a delete.
private final class MemoryDefaults: UserDefaults {
  private var values: [String: Any] = [:]

  override func object(forKey key: String) -> Any? {
    values[key]
  }

  override func set(_ value: Any?, forKey key: String) {
    values[key] = value
  }
}

@MainActor
final class WorkspaceStoreTests {
  private let defaults = MemoryDefaults()
  private let core = FakeCore()
  private let store: WorkspaceStore

  init() {
    store = WorkspaceStore(defaults: defaults) { [core] in await core.send($0, $1) }
  }

  /// With no workspace, the store adds "Personal" once and selects it, also
  /// when a second welcome with none comes while the add waits.
  @Test func firstRunAddsPersonalOnce() async {
    store.replace([])
    store.replace([])
    // The second answer ends a wrong second add, so that the count fails
    // and the test does not wait forever.
    core.answer(.done)
    core.answer(.done)
    await store.adding?.value
    #expect(core.sent.count == 1)
    guard case .addWorkspace(let add) = core.sent.first else {
      Issue.record("no addWorkspace was sent")
      return
    }
    // One id in each copy of the app: two apps on one empty core make one
    // "Personal", as the core answers the second add `alreadyDone` (ADR 0009).
    #expect(add.id == WorkspaceStore.personal)
    #expect(add.name == "Personal")
    #expect(add.color == "green")
    #expect(add.glyph == "sparkle")
    #expect(store.workspaces.map(\.name) == ["Personal"])
    #expect(store.current == .workspace(add.id))
    // The core makes the main agent with the id of the add (ADR 0009).
    #expect(
      store.workspaces.first?.agent
        == Agent(id: WorkspaceStore.personal, name: "Personal", main: true))
  }

  /// A first-run "Personal" that the core already has gets the same main
  /// agent: the id of the add.
  @Test func anAlreadyDoneAddKeepsItsAgent() async {
    store.replace([])
    core.answer(.alreadyDone)
    await store.adding?.value
    #expect(store.workspaces.map(\.id) == [WorkspaceStore.personal])
    #expect(
      store.workspaces.first?.agent
        == Agent(id: WorkspaceStore.personal, name: "Personal", main: true))
  }

  /// A welcome with no workspace while an add of the sheet waits adds
  /// nothing; when that add is refused, the store adds "Personal".
  @Test func aRefusedAddOnAnEmptyCoreAddsPersonal() async {
    store.add(name: "Work", color: "blue", glyph: "briefcase", select: true)
    store.replace([])
    core.answer(.refused, reason: "the name is empty")
    await store.adding?.value
    core.answer(.done)
    await store.adding?.value
    #expect(core.sent.count == 2)
    guard case .addWorkspace(let add) = core.sent.last else {
      Issue.record("no addWorkspace was sent")
      return
    }
    #expect(add.name == "Personal")
    #expect(store.workspaces.map(\.name) == ["Personal"])
  }

  /// A refused "Personal" is not sent again, at the end of the add or at a
  /// later welcome: the core would refuse it again.
  @Test func aRefusedPersonalIsNotSentAgain() async {
    store.replace([])
    core.answer(.refused, reason: "the name is empty")
    await store.adding?.value
    store.replace([])
    // An answer for a wrong second add, so that the test does not wait.
    core.answer(.done)
    await store.adding?.value
    #expect(core.sent.count == 1)
  }

  /// A session opened from outside while "Personal" waits keeps its place:
  /// the result of the add no longer selects "Personal".
  @Test func followBeatsTheFirstRunSelect() async {
    store.replace([])
    store.follow(session(nil))
    core.answer(.done)
    await store.adding?.value
    #expect(store.workspaces.map(\.id) == [WorkspaceStore.personal])
    #expect(store.current == .other)
  }

  /// A place that the person picks becomes current, beats an add that
  /// waits to select, and clears a selection of another place.
  @Test func aChoiceBeatsTheSelectAndClearsAnotherPlace() async {
    let work = workspace("Work")
    let home = workspace("Home")
    store.replace([work, home])
    store.add(name: "New", color: "blue", glyph: "book", select: true)
    let selected = session(work.id)
    #expect(store.choose(.workspace(home.id), selected: selected))
    #expect(store.current == .workspace(home.id))
    core.answer(.done)
    await store.adding?.value
    #expect(store.current == .workspace(home.id))
    #expect(!store.choose(.workspace(work.id), selected: selected))
    #expect(!store.choose(.workspace(home.id), selected: nil))
  }

  /// The rail and the View menu choose through the session store, which
  /// clears a selection of another place, and keeps one of the same place.
  @Test func aChoiceThroughTheSessionStoreClearsAnotherPlace() {
    let work = workspace("Work")
    let home = workspace("Home")
    store.replace([work, home])
    let mine = session(work.id)
    let sessions = SessionStore()
    sessions.replace(Overview(sessions: [mine]), stored: 0, servos: [])
    sessions.selected = mine.id
    sessions.choose(.workspace(work.id), in: store)
    #expect(sessions.selected == mine.id)
    sessions.choose(.workspace(home.id), in: store)
    #expect(sessions.selected == nil)
    #expect(store.current == .workspace(home.id))
  }

  /// A cancel with the id of another add keeps the select of "Personal".
  @Test func cancelOfAnotherAddKeepsTheSelect() async {
    store.replace([])
    store.cancelSelect(UUID())
    core.answer(.done)
    await store.adding?.value
    #expect(store.current == .workspace(WorkspaceStore.personal))
  }

  /// An add answered `alreadyDone` appends its workspace once, and selects
  /// it; a list that already holds its id gets it no second time.
  @Test func doneOrAlreadyDoneAppendsOnce() async {
    let work = store.add(name: "Work", color: "blue", glyph: "briefcase", select: true)
    core.answer(.alreadyDone)
    await store.adding?.value
    #expect(store.workspaces.map(\.id) == [work])
    #expect(store.current == .workspace(work))

    let home = store.add(name: "Home", color: "amber", glyph: "house", select: false)
    store.replace([workspace("Work", id: work), workspace("Home", id: home)])
    core.answer(.done)
    await store.adding?.value
    #expect(store.workspaces.map(\.id) == [work, home])
  }

  @Test func refusedKeepsTheReason() async {
    let id = store.add(name: "Work", color: "blue", glyph: "briefcase", select: true)
    core.answer(.refused, reason: "the name is empty")
    await store.adding?.value
    #expect(store.refusals[id] == "the name is empty")
    #expect(store.workspaces.isEmpty)
    #expect(store.current == nil)
  }

  /// Cancel in the sheet keeps the add going, but it no longer selects.
  @Test func cancelKeepsTheAddButNotTheSelect() async {
    let personal = workspace("Personal")
    store.replace([personal])
    store.current = .workspace(personal.id)
    let id = store.add(name: "Work", color: "blue", glyph: "briefcase", select: true)
    store.cancelSelect(id)
    core.answer(.done)
    await store.adding?.value
    #expect(store.workspaces.map(\.id) == [personal.id, id])
    #expect(store.current == .workspace(personal.id))
  }

  @Test func trimmedName() async {
    store.add(name: "  Work  ", color: "blue", glyph: "briefcase", select: false)
    core.answer(.done)
    await store.adding?.value
    #expect(store.workspaces.map(\.name) == ["Work"])
  }

  /// The current workspace is kept on this Mac; an id that the list does not
  /// hold shows the first workspace.
  @Test func currentIsKeptOnThisMac() {
    let personal = workspace("Personal")
    let work = workspace("Work")
    store.replace([personal, work])
    store.current = .workspace(work.id)

    let next = WorkspaceStore(defaults: defaults) { [core] in await core.send($0, $1) }
    next.replace([personal, work])
    #expect(next.current == .workspace(work.id))
    #expect(next.shown(in: Overview(sessions: [])) == .workspace(work.id))

    next.current = .workspace(UUID())
    #expect(next.shown(in: Overview(sessions: [])) == .workspace(personal.id))
  }

  /// "Other" holds the sessions with no workspace and those of a workspace
  /// that the list does not hold, and is a place only while one exists.
  @Test func otherHoldsUnknownAndNone() {
    let personal = workspace("Personal")
    store.replace([personal])
    let mine = session(personal.id, startedAt: 1)
    let none = session(nil, startedAt: 2)
    let unknown = session(UUID(), startedAt: 3)
    #expect(store.place(of: mine) == .workspace(personal.id))
    #expect(store.place(of: none) == .other)
    #expect(store.place(of: unknown) == .other)

    let all = Overview(sessions: [mine, none, unknown])
    #expect(store.places(in: all) == [.workspace(personal.id), .other])
    #expect(store.places(in: Overview(sessions: [mine])) == [.workspace(personal.id)])
    #expect(store.sessions(at: .other, in: all).map(\.id) == [unknown.id, none.id])
    #expect(store.sessions(at: .workspace(personal.id), in: all).map(\.id) == [mine.id])
  }

  /// A session opened from outside switches to its workspace, or to "Other".
  @Test func followSwitches() {
    let personal = workspace("Personal")
    let work = workspace("Work")
    store.replace([personal, work])
    store.current = .workspace(personal.id)
    store.follow(session(work.id))
    #expect(store.current == .workspace(work.id))
    store.follow(session(UUID()))
    #expect(store.current == .other)
  }

  /// A tile counts the open questions of the waiting sessions, as the badge.
  @Test func openQuestionsCountLikeTheBadge() {
    let personal = workspace("Personal")
    store.replace([personal])
    let overview = Overview(sessions: [
      session(personal.id, status: .waiting, questions: 2),
      session(personal.id, status: .waiting, questions: 1),
      session(personal.id, status: .working, questions: 1),
      session(nil, status: .waiting, questions: 4),
    ])
    #expect(store.openQuestions(at: .workspace(personal.id), in: overview) == 3)
  }
}
