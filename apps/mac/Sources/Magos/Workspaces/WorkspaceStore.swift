import Foundation
import MagosProtocol
import Observation

/// The workspaces of the last welcome and the adds of new ones, the grants of
/// a workspace or a project and the lists of the connectors' resources, and
/// the lookups of the sessions of a workspace, an agent or a project.
@MainActor @Observable
final class WorkspaceStore {
  /// The id of the first-run "Personal", the same in each copy of the app:
  /// when two apps add it on one empty core, the core makes it once and
  /// answers the second add `alreadyDone` (ADR 0009).
  static let personal = UUID(uuidString: "B3E9754C-587A-4215-BCB2-009203716C31")!

  private(set) var workspaces: [Workspace] = []
  /// The connectors of the last welcome: a core from before #37 sends none.
  private(set) var connectors: [Connector] = []
  /// The list of the resources of each connector that gives one, by its id.
  private(set) var resources: [String: ResourceList] = [:]
  /// The grants whose remove waits for its result.
  private(set) var removing: Set<UUID> = []
  /// The workspace or the project that an add made and opens, once: the
  /// window takes it and sets it back to nil.
  var selectRequest: UUID?
  /// The reason of each refused add, by its id, and of each refused remove,
  /// by the id of its grant.
  private(set) var refusals: [UUID: String] = [:]
  /// The open sheet. One value, so that two sheets are never asked at once.
  var sheet: Sheet?
  /// The task of the last add or remove: a test awaits it.
  private(set) var adding: Task<Void, Never>?

  private let send: @MainActor (Message, UUID) async -> CommandResult
  private let fetch: @MainActor (Fetch) async -> (CommandResult, Data)
  /// The ids of the adds that wait for their result.
  private(set) var waiting: Set<UUID> = []
  /// The add that selects its workspace when it is made.
  private var selecting: UUID?

  init(
    send: @escaping @MainActor (Message, UUID) async -> CommandResult,
    fetch: @escaping @MainActor (Fetch) async -> (CommandResult, Data) = {
      (CommandResult(id: $0.id, outcome: .unavailable, reason: nil, session: nil), Data())
    }
  ) {
    self.send = send
    self.fetch = fetch
  }

  /// Takes the lists of a welcome. An Edit sheet whose grant is gone
  /// closes.
  func replace(_ list: [Workspace], connectors: [Connector] = []) {
    workspaces = list
    self.connectors = connectors
    if case .edit(let owner, let grant) = sheet,
      !grants(of: owner).contains(where: { $0.id == grant })
    {
      sheet = nil
    }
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
      agent: Agent(id: id, name: cut, main: true, color: nil, detail: nil), extensions: nil)
    waiting.insert(workspace.id)
    if select {
      selecting = workspace.id
    }
    let message = Message.addWorkspace(
      AddWorkspace(id: workspace.id, name: workspace.name, color: color, glyph: glyph))
    adding = Task {
      finish(await send(message, workspace.id), id: workspace.id, kind: "workspace") {
        if !workspaces.contains(where: { $0.id == workspace.id }) {
          workspaces.append(workspace)
        }
      }
    }
    return workspace.id
  }

  /// Opens a sheet, unless one is open.
  func open(_ sheet: Sheet) {
    if self.sheet == nil {
      self.sheet = sheet
    }
  }

  /// Sends the add of a project in a workspace, with the look of its main
  /// agent, and gives its id. On its result the project joins its workspace
  /// and opens, unless a `cancelSelect` came; the next welcome gives its
  /// stored form.
  @discardableResult
  func addProject(name: String, look: PairKeys?, in workspace: UUID) -> UUID {
    let id = UUID()
    let cut = name.trimmingCharacters(in: .whitespacesAndNewlines)
    // The core makes the main agent of a project with the id of its add
    // (ADR 0009).
    let main = Agent(id: id, name: cut, main: true, color: look?.color, detail: look?.detail)
    let project = Project(id: id, name: cut, grants: [], agents: [main], extensions: nil)
    waiting.insert(id)
    selecting = id
    let message = Message.addProject(
      AddProject(id: id, workspace: workspace, name: cut, color: look?.color, detail: look?.detail))
    adding = Task {
      finish(await send(message, id), id: id, kind: "project") {
        guard !workspaces.contains(where: { $0.projects.contains { $0.id == id } }),
          let at = workspaces.firstIndex(where: { $0.id == workspace })
        else { return }
        workspaces[at].projects.append(project)
      }
    }
    return id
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

  /// Ends the add `id` of a workspace or a project: on success `append`
  /// takes its place into the list, and a select that waits opens it.
  private func finish(_ result: CommandResult, id: UUID, kind: String, append: () -> Void) {
    waiting.remove(id)
    switch result.outcome {
    case .done, .alreadyDone:
      append()
      if selecting == id {
        selectRequest = id
      }
    default:
      refusals[id] = result.reason ?? "The core did not make the \(kind)."
    }
    if selecting == id {
      selecting = nil
    }
    addPersonalIfNone()
  }

  /// Sends the grant of a resource of a connector to a workspace or a
  /// project, with the resource trimmed and in lower case, and gives its id.
  /// On its result the grant joins its owner; the next welcome gives its
  /// stored form.
  @discardableResult
  func addGrant(to owner: GrantOwner, connector: String, resource: String, hint: String) -> UUID {
    let id = UUID()
    let grant = Grant(
      id: id, connector: connector,
      resource: resource.trimmingCharacters(in: .whitespacesAndNewlines).lowercased(),
      hint: hint.trimmingCharacters(in: .whitespacesAndNewlines))
    var add = AddGrant(
      id: id, workspace: nil, project: nil, connector: connector, resource: grant.resource,
      hint: grant.hint)
    switch owner {
    case .workspace(let workspace): add.workspace = workspace
    case .project(let project): add.project = project
    }
    waiting.insert(id)
    adding = Task {
      finish(await send(.addGrant(add), id), id: id, kind: "grant") {
        change(grantsOf: owner) { grants in
          if !grants.contains(where: { $0.id == id }) {
            grants.append(grant)
          }
        }
      }
    }
    return id
  }

  /// Sends the remove of a grant of a workspace or a project. On its result
  /// the grant leaves its owner; a refusal keeps it, with the reason.
  func removeGrant(_ grant: UUID, from owner: GrantOwner) {
    removing.insert(grant)
    refusals[grant] = nil
    let id = UUID()
    adding = Task {
      let result = await send(.removeGrant(RemoveGrant(id: id, grant: grant)), id)
      removing.remove(grant)
      switch result.outcome {
      case .done, .alreadyDone:
        change(grantsOf: owner) { $0.removeAll { $0.id == grant } }
      default:
        refusals[grant] = result.reason ?? "The core did not remove the grant."
      }
    }
  }

  /// Sends a new hint of a grant, trimmed, and gives the id of the command.
  /// On its result the grant takes the hint; a refusal keeps the old one.
  @discardableResult
  func changeGrant(_ grant: UUID, of owner: GrantOwner, hint: String) -> UUID {
    let id = UUID()
    let hint = hint.trimmingCharacters(in: .whitespacesAndNewlines)
    waiting.insert(id)
    adding = Task {
      let message = Message.changeGrant(ChangeGrant(id: id, grant: grant, hint: hint))
      finish(await send(message, id), id: id, kind: "change") {
        change(grantsOf: owner) { grants in
          if let index = grants.firstIndex(where: { $0.id == grant }) {
            grants[index].hint = hint
          }
        }
      }
    }
    return id
  }

  /// The grants of a workspace or a project, or none when the list does not
  /// hold it.
  func grants(of owner: GrantOwner) -> [Grant] {
    switch owner {
    case .workspace(let id):
      return workspaces.first { $0.id == id }?.grants ?? []
    case .project(let id):
      return workspaces.lazy.flatMap(\.projects).first { $0.id == id }?.grants ?? []
    }
  }

  private func change(grantsOf owner: GrantOwner, _ change: (inout [Grant]) -> Void) {
    for w in workspaces.indices {
      switch owner {
      case .workspace(let id) where workspaces[w].id == id:
        change(&workspaces[w].grants)
        return
      case .project(let id):
        if let p = workspaces[w].projects.firstIndex(where: { $0.id == id }) {
          change(&workspaces[w].projects[p].grants)
          return
        }
      default:
        continue
      }
    }
  }

  /// Asks a Servo for the list of each connector that gives one, unless
  /// that list is on its way. While it comes, the list keeps its last paths;
  /// a failure keeps them too, with its reason.
  func loadResources() async {
    for connector in connectors
    where connector.list == true && resources[connector.id]?.loading != true {
      let id = connector.id
      resources[id, default: ResourceList()].loading = true
      let (result, data) = await fetch(
        Fetch(id: UUID(), file: nil, session: nil, connector: id, command: nil))
      var list = resources[id] ?? ResourceList()
      list.loading = false
      if result.outcome == .done {
        list.paths = ResourceList.paths(in: data)
        list.failure = nil
      } else {
        list.failure = result.reason ?? "the list did not come"
      }
      resources[id] = list
    }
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

  /// The look of an agent of this workspace: the main agent wears the crown
  /// in the workspace's colour, the others their keys.
  @MainActor func pair(of agent: UUID) -> CharacterPair? {
    guard let manifest = CharacterTheme.manifest else { return nil }
    if agent == mainAgent.id {
      return manifest.mainPair(color: color)
    }
    return projects.flatMap(\.allAgents).first { $0.id == agent }
      .flatMap { keys(of: $0, manifest) }.flatMap(manifest.pair)
  }

  /// The keys of an agent of a project: the kept ones when it has both, the
  /// theme has both and the detail is not the crown, which another client
  /// could send; else the keys of its slot.
  func keys(of agent: Agent, _ manifest: ThemeManifest) -> PairKeys? {
    if let detail = agent.detail, let color = agent.color, manifest.shapes.contains(detail),
      manifest.palette.contains(where: { $0.key == color })
    {
      return PairKeys(detail: detail, color: color)
    }
    return slot(of: agent.id).flatMap(manifest.keys)
  }

  /// The keys that the sheet of a new project starts on: from the slot after
  /// the last agent on, the first whose pair no agent of the workspace
  /// wears; with each pair worn, the next slot's.
  func freeKeys(_ manifest: ThemeManifest) -> PairKeys? {
    let agents = projects.flatMap(\.allAgents)
    let worn = Set(agents.compactMap { keys(of: $0, manifest) })
    let next = agents.count + 1
    let pairs = manifest.shapes.count * manifest.palette.count
    return (next..<next + pairs).lazy.compactMap(manifest.keys).first { !worn.contains($0) }
      ?? manifest.keys(next)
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

extension WorkspaceStore {
  /// A sheet of the window: the one of a new workspace, the one of a new
  /// project in the workspace of this id, the one of a new grant, or the
  /// one of a change of the grant of this id.
  enum Sheet: Hashable, Identifiable {
    case workspace
    case project(UUID)
    case connect(GrantOwner)
    case edit(GrantOwner, UUID)

    var id: Self { self }
  }
}

/// What a grant belongs to: a workspace or a project.
enum GrantOwner: Hashable {
  case workspace(UUID)
  case project(UUID)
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
