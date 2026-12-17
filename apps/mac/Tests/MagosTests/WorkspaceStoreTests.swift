import Foundation
import MagosProtocol
import Testing

@testable import Magos

private func workspace(_ name: String, id: UUID = UUID()) -> Workspace {
  Workspace(id: id, name: name, color: nil, glyph: nil, grants: [], projects: [], agent: nil)
}

private func session(
  _ workspace: UUID?, status: Status = .done, questions: Int = 0, startedAt: Int = 0,
  agent: UUID? = nil
) -> Session {
  let question = Question(
    id: UUID(), header: "", text: "Merge it?", form: .text(FreeText()), secret: false,
    attachments: [], callId: nil)
  return Session(
    id: UUID(), servo: UUID(), harness: "claude", status: status, connected: true,
    questions: Array(repeating: question, count: questions), lastStep: nil,
    title: "Fix the login bug", model: nil, startedAt: startedAt, endedAt: nil,
    workspace: workspace, agent: agent)
}

private func project(_ name: String, agents: [Agent]?, id: UUID = UUID()) -> Project {
  Project(id: id, name: name, grants: [], agents: agents)
}

@MainActor
final class WorkspaceStoreTests {
  private let core = FakeCore()
  private let store: WorkspaceStore

  init() {
    store = WorkspaceStore { [core] in await core.send($0, $1) }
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
    #expect(store.selectRequest == add.id)
    // The core makes the main agent with the id of the add (ADR 0009).
    #expect(
      store.workspaces.first?.agent
        == Agent(id: WorkspaceStore.personal, name: "Personal", main: true, color: nil, detail: nil)
    )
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

  /// A cancel with the id of another add keeps the select of "Personal".
  @Test func cancelOfAnotherAddKeepsTheSelect() async {
    store.replace([])
    store.cancelSelect(UUID())
    core.answer(.done)
    await store.adding?.value
    #expect(store.selectRequest == WorkspaceStore.personal)
  }

  /// An add answered `alreadyDone` appends its workspace once, and selects
  /// it; a list that already holds its id gets it no second time.
  @Test func doneOrAlreadyDoneAppendsOnce() async {
    let work = store.add(name: "Work", color: "blue", glyph: "briefcase", select: true)
    core.answer(.alreadyDone)
    await store.adding?.value
    #expect(store.workspaces.map(\.id) == [work])
    #expect(store.selectRequest == work)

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
    #expect(store.selectRequest == nil)
  }

  /// Cancel in the sheet keeps the add going, but it no longer selects.
  @Test func cancelKeepsTheAddButNotTheSelect() async {
    let personal = workspace("Personal")
    store.replace([personal])
    let id = store.add(name: "Work", color: "blue", glyph: "briefcase", select: true)
    store.cancelSelect(id)
    core.answer(.done)
    await store.adding?.value
    #expect(store.workspaces.map(\.id) == [personal.id, id])
    #expect(store.selectRequest == nil)
  }

  @Test func trimmedName() async {
    store.add(name: "  Work  ", color: "blue", glyph: "briefcase", select: false)
    core.answer(.done)
    await store.adding?.value
    #expect(store.workspaces.map(\.name) == ["Work"])
    #expect(store.workspaces.first?.agent?.name == "Work")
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

  /// A core from before #119 sends no main agents: the app takes them from
  /// the places, with their ids and names, also for `agents: []`.
  @Test func anOlderWelcomeGetsMainAgentsFromItsPlaces() {
    let shop = project("Shop", agents: nil)
    let site = project("Website", agents: [])
    var work = workspace("Work")
    work.projects = [shop, site]
    #expect(work.mainAgent == Agent(id: work.id, name: "Work", main: true, color: nil, detail: nil))
    #expect(
      shop.allAgents == [Agent(id: shop.id, name: "Shop", main: true, color: nil, detail: nil)])
    #expect(
      site.allAgents == [Agent(id: site.id, name: "Website", main: true, color: nil, detail: nil)])
  }

  /// The main agent of a project comes first, whatever the order of the
  /// welcome.
  @Test func theMainAgentOfAProjectComesFirst() {
    let main = Agent(id: UUID(), name: "Shop", main: true, color: nil, detail: nil)
    let dev = Agent(id: UUID(), name: "Development", main: false, color: nil, detail: nil)
    #expect(project("Shop", agents: [dev, main]).allAgents == [main, dev])
  }

  @Test func theSessionsOfAnAgentComeNewestFirst() {
    let work = workspace("Work")
    store.replace([work])
    let old = session(work.id, startedAt: 1)
    let new = session(work.id, startedAt: 2)
    let o = Overview(sessions: [old, new])
    #expect(
      store.sessions(of: work.mainAgent.id, in: work, overview: o).map(\.id) == [new.id, old.id])
  }

  /// One waiting session of an agent lights that agent, its project's tile,
  /// and nothing else.
  @Test func oneWaitingSessionLightsOnlyItsAgent() {
    let shopMain = Agent(id: UUID(), name: "Shop", main: true, color: nil, detail: nil)
    let dev = Agent(id: UUID(), name: "Development", main: false, color: nil, detail: nil)
    let shop = project("Shop", agents: [shopMain, dev], id: shopMain.id)
    var work = workspace("Work")
    work.projects = [shop]
    store.replace([work])
    let waiting = session(work.id, status: .waiting, questions: 1, agent: dev.id)
    let o = Overview(sessions: [waiting])
    let devs = store.sessions(of: dev.id, in: work, overview: o)
    #expect(countOpenQuestions(devs) == 1)
    #expect(AgentStatus.of(devs, linked: true, runnersOnline: 1).state == .waiting)
    let mains = store.sessions(of: shopMain.id, in: work, overview: o)
    #expect(mains.isEmpty)
    #expect(AgentStatus.of(mains, linked: true, runnersOnline: 1).state == .idle)
    #expect(countOpenQuestions(store.sessions(of: work.mainAgent.id, in: work, overview: o)) == 0)
    #expect(countOpenQuestions(store.sessions(of: shop, in: work, overview: o)) == 1)
    #expect(
      store.location(of: waiting)
        == SessionLocation(place: .workspace(work.id), item: .project(shop.id), agent: dev.id))
  }

  /// A session with no agent, an unknown one, or one of another workspace's
  /// project counts for the main agent of its own workspace.
  @Test func aSessionWithNoOrAnUnknownAgentGoesToTheMainAgent() {
    let theirs = Agent(id: UUID(), name: "Support", main: false, color: nil, detail: nil)
    var other = workspace("Home")
    other.projects = [project("Garden", agents: [theirs])]
    var work = workspace("Work")
    work.projects = [project("Shop", agents: nil)]
    store.replace([work, other])
    let o = Overview(sessions: [
      session(work.id, agent: nil), session(work.id, agent: UUID()),
      session(work.id, agent: theirs.id),
    ])
    #expect(store.sessions(of: work.mainAgent.id, in: work, overview: o).count == 3)
    #expect(store.sessions(of: theirs.id, in: other, overview: o).isEmpty)
    #expect(store.sessions(of: other.mainAgent.id, in: other, overview: o).isEmpty)
  }

  @Test func aSessionOfNoWorkspaceIsOther() {
    store.replace([workspace("Work")])
    #expect(
      store.location(of: session(nil)) == SessionLocation(place: .other, item: nil, agent: nil))
    #expect(
      store.location(of: session(UUID())) == SessionLocation(place: .other, item: nil, agent: nil))
  }

  /// Slot 0 is the main agent; the agents of the projects follow in the
  /// order of the welcome. A project with no agents takes one slot, as the
  /// main agent that the core will send for it.
  @Test func slotsFollowTheWelcomeOrder() {
    let a1 = Agent(id: UUID(), name: "Shop", main: true, color: nil, detail: nil)
    let a2 = Agent(id: UUID(), name: "Development", main: false, color: nil, detail: nil)
    let p1 = project("Shop", agents: [a1, a2], id: a1.id)
    let p2 = project("Website", agents: nil)
    var work = workspace("Work")
    work.projects = [p1, p2]
    #expect(work.slot(of: work.mainAgent.id) == 0)
    #expect(work.slot(of: a1.id) == 1)
    #expect(work.slot(of: a2.id) == 2)
    #expect(work.slot(of: p2.id) == 3)
    #expect(work.slot(of: UUID()) == nil)
  }
}
