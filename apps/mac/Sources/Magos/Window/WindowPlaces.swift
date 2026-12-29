import Foundation
import MagosProtocol
import Observation
import SwiftUI

/// Where a window stands: the open workspace, the rail item of each
/// workspace, the open tab of each project, and the page stack of each
/// agent. The app holds the one of its window; #108 gives each window its
/// own. The open workspace and the rail items are state of this Mac, kept in
/// `UserDefaults`; the tabs and the stacks last while the app runs.
@MainActor @Observable
final class WindowPlaces {
  /// The stack key of "Other", which has no agent.
  static let otherKey = UUID()
  private static let currentKey = "currentWorkspace"
  private static let itemsKey = "railItems"

  /// The place that the person or a request opened last. `shown` gives the
  /// one to show.
  private(set) var current: Place? {
    didSet {
      if case .workspace(let id) = current {
        defaults.set(id.uuidString, forKey: Self.currentKey)
      }
    }
  }
  /// The pages over each agent's chat, by the agent's id.
  var stacks: [UUID: [Page]] = [:]
  /// The page stack of one agent, for a binding: a key path cannot take the
  /// `default:` of a dictionary.
  subscript(path agent: UUID) -> [Page] {
    get { stacks[agent] ?? [] }
    set { stacks[agent] = newValue }
  }
  /// The text in the field of each chat and each task page, by the id of its
  /// agent or its task. It lasts while the app runs.
  private var drafts: [UUID: String] = [:]
  subscript(draft id: UUID) -> String {
    get { drafts[id] ?? "" }
    set { drafts[id] = newValue.isEmpty ? nil : newValue }
  }
  /// The rail item of each workspace, by the workspace's id.
  private var items: [UUID: RailItem]
  /// The open tab of each project: the agent's id, by the project's id.
  private var tabs: [UUID: UUID] = [:]

  private let workspaces: WorkspaceStore
  private let sessions: SessionStore
  private let defaults: UserDefaults

  init(workspaces: WorkspaceStore, sessions: SessionStore, defaults: UserDefaults = .standard) {
    self.workspaces = workspaces
    self.sessions = sessions
    self.defaults = defaults
    current = defaults.string(forKey: Self.currentKey).flatMap(UUID.init).map(Place.workspace)
    let kept = defaults.dictionary(forKey: Self.itemsKey) as? [String: String] ?? [:]
    items = kept.reduce(into: [:]) { items, pair in
      if let workspace = UUID(uuidString: pair.key) {
        items[workspace] = UUID(uuidString: pair.value).map(RailItem.project) ?? .main
      }
    }
  }

  /// The current place while it exists, else the first one.
  var shown: Place? {
    let places = workspaces.places(in: sessions.overview)
    if let current, places.contains(current) {
      return current
    }
    return places.first
  }

  /// The workspace that the window shows; nil at "Other" and before the
  /// first place.
  var shownWorkspace: Workspace? {
    guard case .workspace(let id) = shown else { return nil }
    return workspaces.workspaces.first { $0.id == id }
  }

  /// The project that the window shows, if its rail item is one.
  var shownProject: Project? {
    guard let workspace = shownWorkspace, case .project(let id) = item(in: workspace) else {
      return nil
    }
    return workspace.projects.first { $0.id == id }
  }

  /// The key of the page stack that the window shows: the open agent's id,
  /// or `otherKey` at "Other".
  var shownKey: UUID? {
    if let workspace = shownWorkspace {
      return openAgent(in: workspace).id
    }
    return shown == .other ? Self.otherKey : nil
  }

  /// The rail item of a workspace: the kept one while its project exists,
  /// else the main agent.
  func item(in workspace: Workspace) -> RailItem {
    if case .project(let id) = items[workspace.id],
      workspace.projects.contains(where: { $0.id == id })
    {
      return .project(id)
    }
    return .main
  }

  /// The open tab of a project: the kept agent while it exists, else the
  /// main agent of the project.
  func agent(in project: Project) -> Agent {
    let agents = project.allAgents
    return agents.first { $0.id == tabs[project.id] } ?? agents[0]
  }

  /// The agent that the centre of a workspace shows.
  func openAgent(in workspace: Workspace) -> Agent {
    guard case .project(let id) = item(in: workspace),
      let project = workspace.projects.first(where: { $0.id == id })
    else {
      return workspace.mainAgent
    }
    return agent(in: project)
  }

  /// Opens a place that the person picks. As each choice of the person, it
  /// beats an add that waits to select its workspace.
  func choose(_ place: Place) {
    workspaces.cancelSelect()
    current = place
  }

  /// Opens a rail item of a workspace. A click on the open one goes back to
  /// its agent's chat.
  func choose(_ item: RailItem, in workspace: Workspace) {
    workspaces.cancelSelect()
    if self.item(in: workspace) == item {
      stacks[openAgent(in: workspace).id] = []
    }
    keep(item, in: workspace.id)
  }

  /// Opens a tab of a project. A click on the open one goes back to its
  /// agent's chat.
  func choose(_ agent: Agent, in project: Project) {
    workspaces.cancelSelect()
    if self.agent(in: project) == agent {
      stacks[agent.id] = []
    }
    tabs[project.id] = agent.id
  }

  /// Opens the settings page of the main agent of a workspace.
  func openSettings(of workspace: Workspace) {
    choose(.main, in: workspace)
    stacks[workspace.mainAgent.id] = [.settings]
  }

  func back(for agent: UUID) {
    if stacks[agent]?.isEmpty == false {
      stacks[agent]?.removeLast()
    }
  }

  /// Takes a request of the tray or a notification, once the overview holds
  /// its session: it opens the session's place, rail item, tab and the page
  /// of its task. Else it takes the select of an add: its workspace, or its
  /// project's workspace and tile.
  func follow() {
    if let session = sessions.requestedSession {
      sessions.request = nil
      workspaces.cancelSelect()
      let location = workspaces.location(of: session)
      current = location.place
      guard case .workspace(let id) = location.place, let item = location.item,
        let agent = location.agent
      else {
        stacks[Self.otherKey] = [.task(session.taskID)]
        return
      }
      keep(item, in: id)
      if case .project(let project) = item {
        tabs[project] = agent
      }
      stacks[agent] = [.task(session.taskID)]
    } else if let id = workspaces.selectRequest {
      workspaces.selectRequest = nil
      // The id is of a workspace, or of a project, which opens in its own.
      guard
        let workspace = workspaces.workspaces.first(where: {
          $0.projects.contains { $0.id == id }
        })
      else {
        current = .workspace(id)
        return
      }
      current = .workspace(workspace.id)
      keep(.project(id), in: workspace.id)
    }
  }

  private func keep(_ item: RailItem, in workspace: UUID) {
    items[workspace] = item
    let kept = items.reduce(into: [String: String]()) { kept, pair in
      guard case .project(let id) = pair.value else {
        kept[pair.key.uuidString] = "main"
        return
      }
      kept[pair.key.uuidString] = id.uuidString
    }
    defaults.set(kept, forKey: Self.itemsKey)
  }
}

/// A page over an agent's chat.
enum Page: Hashable {
  /// It holds the id of the task.
  case task(UUID)
  /// A step of the task whose page is under it. It holds the id of the session.
  case step(UUID)
  /// The list page: all tasks that the agent holds.
  case list
  /// The settings of a main agent: the connections of its workspace or its
  /// project.
  case settings
}

extension FocusedValues {
  /// The places of the key window, for the commands of the menu bar.
  @Entry var windowPlaces: WindowPlaces?
}
