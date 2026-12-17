import Foundation
import MagosProtocol
import Observation

/// The workspaces of the last welcome and the adds of new ones, and the
/// lookups of the sessions of a workspace, an agent or a project.
@MainActor @Observable
final class WorkspaceStore {
  /// The id of the first-run "Personal", the same in each copy of the app:
  /// when two apps add it on one empty core, the core makes it once and
  /// answers the second add `alreadyDone` (ADR 0009).
  static let personal = UUID(uuidString: "B3E9754C-587A-4215-BCB2-009203716C31")!

  private(set) var workspaces: [Workspace] = []
  /// The workspace that an add made and selects, once: the window takes it
  /// and sets it back to nil.
  var selectRequest: UUID?
  /// The reason of each refused add, by its id.
  private(set) var refusals: [UUID: String] = [:]
  /// True while the sheet of a new workspace is open.
  var composing = false
  /// The task of the last add: a test awaits it.
  private(set) var adding: Task<Void, Never>?

  private let send: @MainActor (Message, UUID) async -> CommandResult
  /// The ids of the adds that wait for their result.
  private(set) var waiting: Set<UUID> = []
  /// The add that selects its workspace when it is made.
  private var selecting: UUID?

  init(send: @escaping @MainActor (Message, UUID) async -> CommandResult) {
    self.send = send
  }

  /// Takes the list of a welcome.
  func replace(_ list: [Workspace]) {
    workspaces = list
    addPersonalIfNone()
  }

  /// With no workspace and no add that waits, adds "Personal" and selects
  /// it: at a welcome, and when an add ends. A refused "Personal" is not
  /// sent again, as the core would refuse it again.
  private func addPersonalIfNone() {
    if workspaces.isEmpty && waiting.isEmpty && refusals[Self.personal] == nil {
      add(id: Self.personal, name: "Personal", color: "green", glyph: "sparkle", select: true)
    }
  }

  /// Sends the add of a workspace, and gives its id. On its result the
  /// workspace is appended, and selected when `select` is true and no
  /// `cancelSelect` came; the next welcome gives its stored form.
  @discardableResult
  func add(id: UUID = UUID(), name: String, color: String, glyph: String, select: Bool) -> UUID {
    let cut = name.trimmingCharacters(in: .whitespacesAndNewlines)
    // The core makes the main agent of a workspace with the id of its add
    // (ADR 0009).
    let workspace = Workspace(
      id: id, name: cut, color: color, glyph: glyph, grants: [], projects: [],
      agent: Agent(id: id, name: cut, main: true, color: nil, detail: nil))
    waiting.insert(workspace.id)
    if select {
      selecting = workspace.id
    }
    let message = Message.addWorkspace(
      AddWorkspace(id: workspace.id, name: workspace.name, color: color, glyph: glyph))
    adding = Task {
      finish(await send(message, workspace.id), workspace)
    }
    return workspace.id
  }

  /// The add of the sheet goes on, but no longer selects its workspace. An
  /// id of another add changes nothing. With no id, as at a choice of the
  /// person, no add selects, and a select that waits for the window goes.
  func cancelSelect(_ id: UUID? = nil) {
    if id == nil || selecting == id {
      selecting = nil
    }
    if id == nil {
      selectRequest = nil
    }
  }

  private func finish(_ result: CommandResult, _ workspace: Workspace) {
    waiting.remove(workspace.id)
    switch result.outcome {
    case .done, .alreadyDone:
      if !workspaces.contains(where: { $0.id == workspace.id }) {
        workspaces.append(workspace)
      }
      if selecting == workspace.id {
        selectRequest = workspace.id
      }
    default:
      refusals[workspace.id] = result.reason ?? "The core did not make the workspace."
    }
    if selecting == workspace.id {
      selecting = nil
    }
    addPersonalIfNone()
  }

  /// The workspace of a session, or "Other" when it has none or one that the
  /// list does not hold.
  func place(of session: Session) -> Place {
    guard let id = session.workspace, workspaces.contains(where: { $0.id == id }) else {
      return .other
    }
    return .workspace(id)
  }

  /// Each workspace, then "Other" while a session belongs to it.
  func places(in overview: Overview) -> [Place] {
    let list = workspaces.map { Place.workspace($0.id) }
    return overview.sessions.contains { place(of: $0) == .other } ? list + [.other] : list
  }

  /// The sessions of a place, the newest first.
  func sessions(at place: Place, in overview: Overview) -> [Session] {
    overview.sessions.filter { self.place(of: $0) == place }.sorted { $0.startedAt > $1.startedAt }
  }

  func openQuestions(at place: Place, in overview: Overview) -> Int {
    countOpenQuestions(sessions(at: place, in: overview))
  }

  /// The place, the rail item and the agent of a session. A session whose
  /// agent is none of its workspace's projects belongs to the main agent of
  /// that workspace.
  func location(of session: Session) -> SessionLocation {
    guard let id = session.workspace, let workspace = workspaces.first(where: { $0.id == id })
    else {
      return SessionLocation(place: .other, item: nil, agent: nil)
    }
    if let agent = session.agent,
      let project = workspace.projects.first(where: { $0.allAgents.contains { $0.id == agent } })
    {
      return SessionLocation(place: .workspace(id), item: .project(project.id), agent: agent)
    }
    return SessionLocation(place: .workspace(id), item: .main, agent: workspace.mainAgent.id)
  }

  /// The sessions of an agent of a workspace, the newest first.
  func sessions(of agent: UUID, in workspace: Workspace, overview: Overview) -> [Session] {
    newestFirst(
      overview.sessions.filter {
        $0.workspace == workspace.id && location(of: $0).agent == agent
      })
  }

  /// The sessions of all agents of a project, the newest first.
  func sessions(of project: Project, in workspace: Workspace, overview: Overview) -> [Session] {
    newestFirst(
      overview.sessions.filter {
        $0.workspace == workspace.id && location(of: $0).item == .project(project.id)
      })
  }

  private func newestFirst(_ sessions: [Session]) -> [Session] {
    sessions.sorted { $0.startedAt > $1.startedAt }
  }
}

extension Workspace {
  /// The main agent. A core from before #119 sends none: then it has the id
  /// and the name of the workspace, as the core makes it.
  var mainAgent: Agent {
    agent ?? Agent(id: id, name: name, main: true, color: nil, detail: nil)
  }

  /// The slot of an agent's look: 0 for the main agent, then the agents of
  /// the projects in the order of the welcome; nil for an agent of no
  /// project of this workspace.
  func slot(of agent: UUID) -> Int? {
    if agent == mainAgent.id {
      return 0
    }
    return projects.flatMap(\.allAgents).firstIndex { $0.id == agent }.map { $0 + 1 }
  }

  /// The look of an agent of this workspace: the main agent wears the
  /// workspace's colour, the others the pair of their slot.
  @MainActor func pair(of agent: UUID) -> CharacterPair? {
    guard let manifest = CharacterTheme.manifest else { return nil }
    if agent == mainAgent.id {
      return manifest.mainPair(color: color)
    }
    return slot(of: agent).flatMap { manifest.pair($0) }
  }
}

extension Project {
  /// The agents, the main one first. A core from before #119 sends none:
  /// then the main agent has the id and the name of the project.
  var allAgents: [Agent] {
    guard let agents, !agents.isEmpty else {
      return [Agent(id: id, name: name, main: true, color: nil, detail: nil)]
    }
    return agents.filter(\.main) + agents.filter { !$0.main }
  }
}

/// A place of the rail: a workspace, or "Other", which holds the sessions of
/// no workspace that the list holds.
enum Place: Hashable {
  case workspace(UUID)
  case other
}

/// An item of the rail under the switcher: the main agent of the workspace,
/// or a project.
enum RailItem: Hashable {
  case main
  case project(UUID)
}

/// Where a session belongs: its place, and in a workspace its rail item and
/// its agent.
struct SessionLocation: Equatable {
  let place: Place
  let item: RailItem?
  let agent: UUID?
}
