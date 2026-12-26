import Foundation
import MagosProtocol
import Testing

@testable import Magos

private func workspace(_ name: String, projects: [Project] = []) -> Workspace {
  Workspace(
    id: UUID(), name: name, color: nil, glyph: nil, grants: [], projects: projects, agent: nil,
    extensions: nil)
}

private func project(_ name: String, agents: [Agent]? = nil, id: UUID = UUID()) -> Project {
  Project(id: id, name: name, grants: [], agents: agents, extensions: nil)
}

private func session(_ workspace: UUID?, agent: UUID? = nil) -> Session {
  Session(
    id: UUID(), servo: UUID(), harness: "claude", status: .done, connected: true, questions: [],
    lastStep: nil, title: "Fix the login bug", model: nil, startedAt: 0, endedAt: nil,
    workspace: workspace, agent: agent)
}

@MainActor
final class WindowPlacesTests {
  private let defaults = MemoryDefaults()
  private let core = FakeCore()
  private let workspaces: WorkspaceStore
  private let sessions = SessionStore()
  private let places: WindowPlaces

  private let shopMain = Agent(id: UUID(), name: "Shop", main: true, color: nil, detail: nil)
  private let dev = Agent(id: UUID(), name: "Development", main: false, color: nil, detail: nil)
  private let shop: Project
  private let work: Workspace
  private let home = workspace("Home")

  init() {
    workspaces = WorkspaceStore { [core] in await core.send($0, $1) }
    places = WindowPlaces(workspaces: workspaces, sessions: sessions, defaults: defaults)
    shop = project("Shop", agents: [shopMain, dev], id: shopMain.id)
    work = workspace("Work", projects: [shop])
  }

  private func show(_ list: [Session]) {
    sessions.replace(Overview(sessions: list), stored: 0, servos: [])
  }

  /// The open workspace and the last rail item of each workspace are kept
  /// on this Mac.
  @Test func theOpenWorkspaceAndItsLastPlaceSurviveANewInstance() {
    workspaces.replace([work, home])
    places.choose(.workspace(work.id))
    places.choose(.project(shop.id), in: work)
    let again = WindowPlaces(workspaces: workspaces, sessions: sessions, defaults: defaults)
    #expect(again.current == .workspace(work.id))
    #expect(again.item(in: work) == .project(shop.id))
    #expect(again.item(in: home) == .main)
  }

  /// A kept project that is gone opens the main agent; a kept tab whose
  /// agent is gone opens the main agent of the project.
  @Test func aMissingProjectOrAgentFallsBackToTheMainAgent() {
    workspaces.replace([work])
    places.choose(.project(shop.id), in: work)
    places.choose(dev, in: shop)
    #expect(places.agent(in: shop) == dev)
    #expect(places.openAgent(in: work) == dev)
    let fewer = project("Shop", agents: [shopMain], id: shop.id)
    #expect(places.agent(in: fewer) == shopMain)
    var empty = work
    empty.projects = []
    #expect(places.item(in: empty) == .main)
    #expect(places.openAgent(in: empty) == empty.mainAgent)
  }

  /// The tray or a notification opens the workspace, the project, the tab
  /// and the page of the task, and the request is used once.
  @Test func aRequestOpensTheWorkspaceProjectTabAndTaskPage() {
    workspaces.replace([home, work])
    let mine = session(work.id, agent: dev.id)
    show([mine])
    sessions.show(mine.id)
    places.follow()
    #expect(places.current == .workspace(work.id))
    #expect(places.item(in: work) == .project(shop.id))
    #expect(places.agent(in: shop) == dev)
    #expect(places.stacks[dev.id] == [.task(mine.id)])
    #expect(sessions.request == nil)
  }

  /// A notification of a later step opens the page of its task.
  @Test func aRequestOfAStepOpensItsTask() {
    workspaces.replace([work])
    let first = session(work.id, agent: dev.id)
    var second = session(work.id, agent: dev.id)
    second.task = first.id
    show([first, second])
    sessions.show(second.id)
    places.follow()
    #expect(places.stacks[dev.id] == [.task(first.id)])
  }

  @Test func aRequestOfASessionOfNoWorkspaceOpensOther() {
    workspaces.replace([work])
    let none = session(nil)
    show([none])
    sessions.show(none.id)
    places.follow()
    #expect(places.current == .other)
    #expect(places.shownKey == WindowPlaces.otherKey)
    #expect(places.stacks[WindowPlaces.otherKey] == [.task(none.id)])
  }

  /// At a cold start the tray can ask for a session before the first
  /// welcome: the request waits for the overview that holds it.
  @Test func aRequestBeforeTheWelcomeWaitsForIt() {
    workspaces.replace([home, work])
    let mine = session(work.id)
    sessions.show(mine.id)
    places.follow()
    #expect(places.current == nil)
    #expect(sessions.request == mine.id)
    show([mine])
    places.follow()
    #expect(places.current == .workspace(work.id))
    #expect(places.stacks[work.mainAgent.id] == [.task(mine.id)])
  }

  @Test func backPopsTheStackOfAnAgent() {
    let a = UUID()
    let b = UUID()
    places.stacks[dev.id] = [.task(a), .task(b)]
    places.back(for: dev.id)
    #expect(places.stacks[dev.id] == [.task(a)])
    places.back(for: dev.id)
    places.back(for: dev.id)
    #expect(places.stacks[dev.id] == [])
  }

  /// A task opened from the list page goes back to it, and a second click
  /// on the tab goes to the chat.
  @Test func backFromATaskOfTheListPageShowsTheList() {
    workspaces.replace([work])
    places.choose(.workspace(work.id))
    places.choose(.project(shop.id), in: work)
    places[path: shopMain.id] = [.list, .task(UUID())]
    places.back(for: shopMain.id)
    #expect(places[path: shopMain.id] == [.list])
    places.choose(shopMain, in: shop)
    #expect(places[path: shopMain.id] == [])
  }

  /// A second click on the open tile or tab goes back to the agent's chat.
  @Test func aSecondChoiceOfTheOpenTabOrTileEmptiesItsStack() {
    workspaces.replace([work])
    places.choose(.workspace(work.id))
    places.stacks[work.mainAgent.id] = [.task(UUID())]
    places.choose(.main, in: work)
    #expect(places.stacks[work.mainAgent.id] == [])
    places.choose(.project(shop.id), in: work)
    places.choose(dev, in: shop)
    places.stacks[dev.id] = [.task(UUID())]
    places.choose(dev, in: shop)
    #expect(places.stacks[dev.id] == [])
  }

  /// A choice of another tile or tab keeps the page of the one it leaves.
  @Test func aChoiceOfAnotherTileOrTabKeepsTheStacks() {
    workspaces.replace([work])
    let page = [Page.task(UUID())]
    places.stacks[work.mainAgent.id] = page
    places.choose(.project(shop.id), in: work)
    #expect(places.stacks[work.mainAgent.id] == page)
    places.stacks[dev.id] = page
    places.choose(shopMain, in: shop)
    places.choose(dev, in: shop)
    #expect(places.stacks[dev.id] == page)
  }

  /// A tile or a tab that the person picks beats an add that waits to
  /// select, as a place does.
  @Test func aTileOrTabBeatsAnAddThatWaitsToSelect() async {
    workspaces.replace([work, home])
    places.choose(.workspace(work.id))
    workspaces.add(name: "New", color: "blue", glyph: "book", select: true)
    places.choose(.project(shop.id), in: work)
    core.answer(.done)
    await workspaces.adding?.value
    places.follow()
    #expect(places.current == .workspace(work.id))
    workspaces.add(name: "Two", color: "blue", glyph: "book", select: true)
    places.choose(dev, in: shop)
    core.answer(.done)
    await workspaces.adding?.value
    places.follow()
    #expect(places.current == .workspace(work.id))
  }

  /// A choice drops the select that an add left for a closed window.
  @Test func aChoiceDropsASelectThatWaitsForTheWindow() async {
    workspaces.replace([work, home])
    workspaces.add(name: "New", color: "blue", glyph: "book", select: true)
    core.answer(.done)
    await workspaces.adding?.value
    places.choose(.workspace(home.id))
    places.follow()
    #expect(places.current == .workspace(home.id))
  }

  /// A place that the person picks beats an add that waits to select.
  @Test func aChoiceBeatsAnAddThatWaitsToSelect() async {
    workspaces.replace([work, home])
    workspaces.add(name: "New", color: "blue", glyph: "book", select: true)
    places.choose(.workspace(home.id))
    core.answer(.done)
    await workspaces.adding?.value
    places.follow()
    #expect(places.current == .workspace(home.id))
    #expect(workspaces.selectRequest == nil)
  }

  /// A session opened from outside while "Personal" waits keeps its place:
  /// the result of the add no longer selects "Personal".
  @Test func aRequestBeatsTheFirstRunSelect() async {
    workspaces.replace([])
    let none = session(nil)
    show([none])
    sessions.show(none.id)
    places.follow()
    core.answer(.done)
    await workspaces.adding?.value
    places.follow()
    #expect(workspaces.workspaces.map(\.id) == [WorkspaceStore.personal])
    #expect(places.current == .other)
  }

  @Test func theSelectOfAnAddOpensItsWorkspace() async {
    workspaces.replace([home])
    let id = workspaces.add(name: "Work", color: "blue", glyph: "briefcase", select: true)
    core.answer(.done)
    await workspaces.adding?.value
    places.follow()
    #expect(places.current == .workspace(id))
    #expect(workspaces.selectRequest == nil)
  }

  /// The select of a project's add opens its workspace and its tile.
  @Test func theSelectOfAProjectAddOpensItsWorkspaceAndTile() async throws {
    workspaces.replace([home, work])
    let id = workspaces.addProject(name: "Shop", look: nil, in: work.id)
    core.answer(.done)
    await workspaces.adding?.value
    places.follow()
    #expect(places.current == .workspace(work.id))
    let made = try #require(workspaces.workspaces.first { $0.id == work.id })
    #expect(places.item(in: made) == .project(id))
    #expect(workspaces.selectRequest == nil)
  }

  /// A kept workspace that the list no longer holds shows the first place.
  @Test func shownFallsBackToTheFirstPlace() {
    workspaces.replace([home, work])
    places.choose(.workspace(work.id))
    #expect(places.shown == .workspace(work.id))
    let again = WindowPlaces(workspaces: workspaces, sessions: sessions, defaults: defaults)
    workspaces.replace([home])
    #expect(again.shown == .workspace(home.id))
  }

  /// The settings page is a page of the agent's stack: Back leaves it, and
  /// "Change in <workspace>" of a project opens the settings of the
  /// workspace's main agent.
  @Test func settingsPageStack() {
    workspaces.replace([work, home])
    places.choose(.workspace(work.id))
    places.choose(.project(shop.id), in: work)
    places[path: shopMain.id] = [.settings]
    #expect(places[path: places.shownKey ?? UUID()] == [.settings])
    places.back(for: shopMain.id)
    #expect(places[path: shopMain.id] == [])

    places[path: shopMain.id] = [.settings]
    places.openSettings(of: work)
    #expect(places.item(in: work) == .main)
    #expect(places.shownKey == work.mainAgent.id)
    #expect(places[path: work.mainAgent.id] == [.settings])
  }
}
