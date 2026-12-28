import Foundation
import MagosProtocol
import Testing

@testable import Magos

private func workspace(_ name: String, id: UUID = UUID()) -> Workspace {
  Workspace(
    id: id, name: name, color: nil, glyph: nil, grants: [], projects: [], agent: nil,
    extensions: nil)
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
  Project(id: id, name: name, grants: [], agents: agents, extensions: nil)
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
    let sessions = SessionStore()
    sessions.replace(overview, stored: 0, servos: [])
    #expect(store.openQuestions(at: .workspace(personal.id), in: sessions) == 3)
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

  // MARK: The add of a project

  /// The add of a project sends its workspace, its trimmed name and the look
  /// of its main agent. On `done` the project joins its workspace with its
  /// main agent in that look, and the window is asked to open it.
  @Test func addProjectSendsItsWorkspaceNameAndLook() async {
    let work = workspace("Work")
    store.replace([work])
    let id = store.addProject(
      name: "  Shop ", look: PairKeys(detail: "curl", color: "teal"), in: work.id)
    core.answer(.done)
    await store.adding?.value
    #expect(
      core.sent.last
        == .addProject(
          AddProject(id: id, workspace: work.id, name: "Shop", color: "teal", detail: "curl")))
    let main = Agent(id: id, name: "Shop", main: true, color: "teal", detail: "curl")
    #expect(store.workspaces[0].projects == [project("Shop", agents: [main], id: id)])
    #expect(store.selectRequest == id)
  }

  /// With no theme, the add sends no look.
  @Test func anAddWithNoLookSendsNoKeys() async {
    let work = workspace("Work")
    store.replace([work])
    store.addProject(name: "Shop", look: nil, in: work.id)
    core.answer(.done)
    await store.adding?.value
    guard case .addProject(let add) = core.sent.last else {
      Issue.record("no addProject was sent")
      return
    }
    #expect(add.color == nil)
    #expect(add.detail == nil)
  }

  /// `alreadyDone` appends the project once: a welcome that holds it
  /// already gets it no second time, and with none it joins its workspace
  /// in its look.
  @Test func aProjectAnsweredAlreadyDoneAppendsOnce() async {
    let work = workspace("Work")
    store.replace([work])
    let look = PairKeys(detail: "curl", color: "teal")
    let id = store.addProject(name: "Shop", look: look, in: work.id)
    var held = work
    held.projects = [project("Shop", agents: nil, id: id)]
    store.replace([held])
    core.answer(.alreadyDone)
    await store.adding?.value
    #expect(store.workspaces[0].projects.map(\.id) == [id])
    #expect(store.selectRequest == id)

    store.replace([work])
    let again = store.addProject(name: "Site", look: look, in: work.id)
    core.answer(.alreadyDone)
    await store.adding?.value
    let main = Agent(id: again, name: "Site", main: true, color: "teal", detail: "curl")
    #expect(store.workspaces[0].projects == [project("Site", agents: [main], id: again)])
  }

  @Test func aRefusedProjectKeepsItsReason() async {
    let work = workspace("Work")
    store.replace([work])
    let id = store.addProject(name: "Shop", look: nil, in: work.id)
    core.answer(.refused, reason: "the name is empty")
    await store.adding?.value
    #expect(store.refusals[id] == "the name is empty")
    #expect(store.workspaces[0].projects.isEmpty)
    #expect(store.selectRequest == nil)
  }

  /// Cancel in the sheet keeps the add going, but it no longer opens the
  /// project.
  @Test func aCancelKeepsTheProjectButNotTheOpen() async {
    let work = workspace("Work")
    store.replace([work])
    let id = store.addProject(name: "Shop", look: nil, in: work.id)
    store.cancelSelect(id)
    core.answer(.done)
    await store.adding?.value
    #expect(store.workspaces[0].projects.map(\.id) == [id])
    #expect(store.selectRequest == nil)
  }

  /// The project goes to the workspace of its entry, whatever the window
  /// shows when it is made.
  @Test func theProjectGoesToTheWorkspaceOfTheEntry() async {
    let work = workspace("Work")
    let home = workspace("Home")
    store.replace([work, home])
    store.open(.project(home.id))
    guard case .project(let target) = store.sheet else {
      Issue.record("no project sheet is open")
      return
    }
    let id = store.addProject(name: "Garden", look: nil, in: target)
    core.answer(.done)
    await store.adding?.value
    #expect(store.workspaces[0].projects.isEmpty)
    #expect(store.workspaces[1].projects.map(\.id) == [id])
  }

  /// One sheet at a time: an entry does nothing while a sheet is open.
  @Test func aSecondSheetWaitsForTheFirst() {
    let work = workspace("Work")
    store.open(.project(work.id))
    store.open(.workspace)
    #expect(store.sheet == .project(work.id))
    store.sheet = nil
    store.open(.workspace)
    #expect(store.sheet == .workspace)
  }

  // MARK: The pair of an agent

  /// A workspace whose one project has a main agent with the keys given.
  private func oneProject(keeping color: String?, _ detail: String?) -> (Workspace, Agent) {
    let agent = Agent(id: UUID(), name: "Shop", main: true, color: color, detail: detail)
    var work = workspace("Work")
    work.projects = [project("Shop", agents: [agent], id: agent.id)]
    return (work, agent)
  }

  @Test func aKeptPairWinsOverTheSlot() throws {
    let manifest = try #require(CharacterTheme.manifest)
    let (work, agent) = oneProject(keeping: "teal", "curl")
    let kept = manifest.pair(PairKeys(detail: "curl", color: "teal"))
    #expect(kept != nil)
    #expect(kept != manifest.pair(1))
    #expect(work.pair(of: agent.id) == kept)
  }

  /// A key that the theme does not have gives the pair of the slot.
  @Test func aKeyTheThemeLacksGivesTheSlotPair() throws {
    let manifest = try #require(CharacterTheme.manifest)
    let (work, agent) = oneProject(keeping: "beige", "curl")
    #expect(work.pair(of: agent.id) == manifest.pair(1))
  }

  /// Only the main agent of a workspace wears the crown.
  @Test func aKeptCrownGivesTheSlotPair() throws {
    let manifest = try #require(CharacterTheme.manifest)
    let (work, agent) = oneProject(keeping: "teal", "crown")
    #expect(work.pair(of: agent.id) == manifest.pair(1))
  }

  @Test func theMainAgentStaysTheCrown() throws {
    let manifest = try #require(CharacterTheme.manifest)
    var (work, _) = oneProject(keeping: "teal", "curl")
    work.color = "indigo"
    work.agent = Agent(id: work.id, name: "Work", main: true, color: "teal", detail: "curl")
    #expect(work.pair(of: work.id) == manifest.mainPair(color: "indigo"))
  }

  /// The sheet starts on the first pair from the slot after the last agent
  /// on that no agent of the workspace wears.
  @Test func theFreePairSkipsAWornPair() throws {
    let manifest = try #require(CharacterTheme.manifest)
    let worn = try #require(manifest.keys(2))
    let (work, _) = oneProject(keeping: worn.color, worn.detail)
    #expect(work.freeKeys(manifest) == manifest.keys(3))
  }

  /// With every pair but the crown's worn, the sheet starts on the pair of
  /// the next slot.
  @Test func withEveryPairWornTheFreePairIsTheNextSlot() throws {
    let manifest = try #require(CharacterTheme.manifest)
    var work = workspace("Work")
    for shape in manifest.shapes {
      for colour in manifest.palette {
        let agent = Agent(id: UUID(), name: "P", main: true, color: colour.key, detail: shape)
        work.projects.append(project("P", agents: [agent], id: agent.id))
      }
    }
    let pairs = manifest.shapes.count * manifest.palette.count
    #expect(work.projects.count == pairs)
    #expect(work.freeKeys(manifest) == manifest.keys(pairs + 1))
  }

  /// A grant goes in lower case and trimmed, and joins its workspace at its
  /// result; the welcome after it keeps it.
  @Test func addGrantAppendsOnDone() async {
    let work = workspace("Work")
    store.replace([work])
    let id = store.addGrant(
      to: .workspace(work.id), connector: "git", resource: " Acme/Shop ", hint: "  the shop ")
    #expect(store.waiting.contains(id))
    core.answer(.done)
    await store.adding?.value
    guard case .addGrant(let add) = core.sent.last else {
      Issue.record("no addGrant was sent")
      return
    }
    #expect(add.workspace == work.id)
    #expect(add.project == nil)
    #expect(add.resource == "acme/shop")
    let grant = Grant(id: id, connector: "git", resource: "acme/shop", hint: "the shop")
    #expect(store.workspaces.first?.grants == [grant])
    #expect(!store.waiting.contains(id))
    var stored = work
    stored.grants = [grant]
    store.replace([stored])
    #expect(store.workspaces.first?.grants == [grant])
  }

  /// A refused grant keeps its reason and joins nothing.
  @Test func addGrantRefusalStays() async {
    let work = workspace("Work")
    store.replace([work])
    let id = store.addGrant(to: .workspace(work.id), connector: "git", resource: "a b", hint: "")
    core.answer(.refused, reason: "the resource is not a path: it holds a space")
    await store.adding?.value
    #expect(store.refusals[id] == "the resource is not a path: it holds a space")
    #expect(store.workspaces.first?.grants == [])
  }

  /// A grant that the core made before a restart is answered alreadyDone at
  /// the resend: it joins its project once.
  @Test func addGrantAlreadyDoneAfterResend() async {
    let shop = project("Shop", agents: nil)
    var work = workspace("Work")
    work.projects = [shop]
    store.replace([work])
    let id = store.addGrant(
      to: .project(shop.id), connector: "git", resource: "acme/shop", hint: "")
    core.answer(.alreadyDone)
    await store.adding?.value
    #expect(store.workspaces.first?.projects.first?.grants.map(\.id) == [id])
    guard case .addGrant(let add) = core.sent.last else {
      Issue.record("no addGrant was sent")
      return
    }
    #expect(add.project == shop.id)
    #expect(add.workspace == nil)
  }

  /// The same repository on a workspace and on its project: the remove of
  /// the project's grant leaves the workspace's.
  @Test func removeGrantDropsRow() async {
    let mine = Grant(id: UUID(), connector: "git", resource: "acme/shop", hint: "")
    let above = Grant(id: UUID(), connector: "git", resource: "acme/shop", hint: "")
    var shop = project("Shop", agents: nil)
    shop.grants = [mine]
    var work = workspace("Work")
    work.grants = [above]
    work.projects = [shop]
    store.replace([work])
    store.removeGrant(mine.id, from: .project(shop.id))
    #expect(store.removing.contains(mine.id))
    core.answer(.done)
    await store.adding?.value
    #expect(!store.removing.contains(mine.id))
    #expect(store.workspaces.first?.projects.first?.grants == [])
    #expect(store.workspaces.first?.grants == [above])
  }

  /// A refused remove keeps the row, with its reason.
  @Test func removeGrantRefusalKeepsRow() async {
    let grant = Grant(id: UUID(), connector: "git", resource: "acme", hint: "")
    var work = workspace("Work")
    work.grants = [grant]
    store.replace([work])
    store.removeGrant(grant.id, from: .workspace(work.id))
    core.answer(.unavailable, reason: "the core went away")
    await store.adding?.value
    #expect(store.workspaces.first?.grants == [grant])
    #expect(store.refusals[grant.id] == "the core went away")
    store.removeGrant(grant.id, from: .workspace(work.id))
    #expect(store.refusals[grant.id] == nil, "a new remove drops the old reason")
    core.answer(.done)
    await store.adding?.value
    #expect(store.workspaces.first?.grants == [])
  }

  /// A new hint goes trimmed, and the grant takes it at its result.
  @Test func changeGrantSetsHint() async {
    let grant = Grant(id: UUID(), connector: "git", resource: "acme", hint: "old")
    var work = workspace("Work")
    work.grants = [grant]
    store.replace([work])
    let id = store.changeGrant(grant.id, of: .workspace(work.id), hint: "  the company ")
    #expect(store.waiting.contains(id))
    core.answer(.done)
    await store.adding?.value
    guard case .changeGrant(let change) = core.sent.last else {
      Issue.record("no changeGrant was sent")
      return
    }
    #expect(change == ChangeGrant(id: id, grant: grant.id, hint: "the company"))
    #expect(store.workspaces.first?.grants.first?.hint == "the company")
    #expect(!store.waiting.contains(id))
  }

  /// A refused change keeps the old hint, and gives its reason.
  @Test func changeGrantRefusalKeepsHint() async {
    let grant = Grant(id: UUID(), connector: "git", resource: "acme", hint: "old")
    var work = workspace("Work")
    work.grants = [grant]
    store.replace([work])
    let id = store.changeGrant(grant.id, of: .workspace(work.id), hint: "new")
    core.answer(.refused, reason: "the grant is removed")
    await store.adding?.value
    #expect(store.workspaces.first?.grants == [grant])
    #expect(store.refusals[id] == "the grant is removed")
  }

  /// A welcome with no grant of the open Edit sheet closes it; one that
  /// still holds the grant keeps it open.
  @Test func editSheetClosesWhenItsGrantGoes() {
    let grant = Grant(id: UUID(), connector: "git", resource: "acme", hint: "")
    var work = workspace("Work")
    work.grants = [grant]
    store.replace([work])
    store.sheet = .edit(.workspace(work.id), grant.id)
    store.replace([work])
    #expect(store.sheet == .edit(.workspace(work.id), grant.id))
    work.grants = []
    store.replace([work])
    #expect(store.sheet == nil)
  }
}

/// The lists of the connectors' resources, from a fake fetch.
@MainActor
struct ResourceListLoadTests {
  private let git = Connector(
    id: "git", title: "Git", resource: nil, example: nil, help: nil, many: "all repositories",
    one: "one repository", list: true, web: nil, webCommit: nil, webTag: nil)
  private let plain = Connector(
    id: "plain", title: "Plain", resource: nil, example: nil, help: nil, many: nil, one: nil,
    list: nil, web: nil, webCommit: nil, webTag: nil)

  private func store(_ answers: [(Outcome, String?, String)]) -> (WorkspaceStore, () -> [Fetch]) {
    var left = answers
    var asked: [Fetch] = []
    let store = WorkspaceStore(
      send: { CommandResult(id: $1, outcome: .done, reason: nil, session: nil) },
      fetch: { fetch in
        asked.append(fetch)
        let (outcome, reason, data) = left.removeFirst()
        return (
          CommandResult(id: fetch.id, outcome: outcome, reason: reason, session: nil),
          Data(data.utf8)
        )
      })
    store.replace([workspace("Work")], connectors: [git, plain])
    return (store, { asked })
  }

  /// Only a connector with a list is asked; its lines go in lower case,
  /// trimmed, once each.
  @Test func loadResources() async {
    let (store, asked) = store([(.done, nil, "Acme/Shop\nacme/shop\n\n  ivan-k/x \n")])
    await store.loadResources()
    #expect(asked().map(\.connector) == ["git"])
    #expect(store.resources["git"] == ResourceList(paths: ["acme/shop", "ivan-k/x"]))
    #expect(store.resources["plain"] == nil)
  }

  /// A failed list keeps the paths of the last one, and gives its reason.
  @Test func loadResourcesFailureKeepsPaths() async {
    let reason = "To get started, please run:  tool auth login"
    let (store, _) = store([(.done, nil, "acme/shop\n"), (.unavailable, reason, "")])
    await store.loadResources()
    await store.loadResources()
    #expect(
      store.resources["git"] == ResourceList(paths: ["acme/shop"], loading: false, failure: reason))
  }

  /// A load while the list is on its way asks for no second list.
  @Test func loadResourcesOnceAtATime() async {
    var asked = 0
    var release: CheckedContinuation<Void, Never>?
    let store = WorkspaceStore(
      send: { CommandResult(id: $1, outcome: .done, reason: nil, session: nil) },
      fetch: { fetch in
        asked += 1
        if asked == 1 {
          await withCheckedContinuation { release = $0 }
        }
        return (
          CommandResult(id: fetch.id, outcome: .done, reason: nil, session: nil),
          Data("acme/shop\n".utf8)
        )
      })
    store.replace([workspace("Work")], connectors: [git])
    let first = Task { await store.loadResources() }
    while release == nil {
      await Task.yield()
    }
    await store.loadResources()
    #expect(asked == 1)
    release?.resume()
    await first.value
    #expect(store.resources["git"] == ResourceList(paths: ["acme/shop"]))
  }

  /// A Servo connects while the refusal of a list from before is on its way.
  @Test func loadResourcesAgainAfterALateRefusal() async {
    var asked = 0
    var release: CheckedContinuation<Void, Never>?
    let store = WorkspaceStore(
      send: { CommandResult(id: $1, outcome: .done, reason: nil, session: nil) },
      fetch: { fetch in
        asked += 1
        guard asked == 1 else {
          return (CommandResult(id: fetch.id, outcome: .done), Data("acme/shop\n".utf8))
        }
        await withCheckedContinuation { release = $0 }
        return (CommandResult(id: fetch.id, outcome: .unavailable), Data())
      })
    store.replace([workspace("Work")], connectors: [git])
    let first = Task { await store.loadResources() }
    while release == nil {
      await Task.yield()
    }
    await store.loadResources()
    release?.resume()
    await first.value
    #expect(asked == 2)
    #expect(store.resources["git"] == ResourceList(paths: ["acme/shop"]))
  }

  /// An account with no repository gives an empty list and no failure.
  @Test func loadResourcesEmpty() async {
    let (store, _) = store([(.done, nil, "")])
    await store.loadResources()
    #expect(store.resources["git"] == ResourceList())
  }
}
