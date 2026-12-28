import Foundation
import MagosProtocol
import Observation

/// The workspaces of the last welcome and the adds of new ones, the grants
/// and the skills and plugins of a workspace or a project, and the lists of
/// the connectors' resources.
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
  /// The lists that a load asked for while they were on their way.
  @ObservationIgnored private var reload: Set<String> = []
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

  /// Takes the lists of a welcome. A sheet of a grant or an item that is
  /// gone closes.
  func replace(_ list: [Workspace], connectors: [Connector] = []) {
    workspaces = list
    self.connectors = connectors
    switch sheet {
    case .edit(let owner, let grant) where !grants(of: owner).contains(where: { $0.id == grant }):
      sheet = nil
    case .contents(let owner, let item)
    where !extensions(of: owner).contains(where: { $0.id == item }),
      .update(let owner, let item) where !extensions(of: owner).contains(where: { $0.id == item }):
      sheet = nil
    default:
      break  // No sheet, or one whose grant or item is still there.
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
        change(owner, \.grants, \.grants) { grants in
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
        change(owner, \.grants, \.grants) { $0.removeAll { $0.id == grant } }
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
        change(owner, \.grants, \.grants) { grants in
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
    field(owner, \.grants, \.grants) ?? []
  }

  /// The field of the workspace or the project of owner, by its key path in
  /// each, or nil when the list does not hold it.
  private func field<T>(
    _ owner: GrantOwner, _ workspace: KeyPath<Workspace, T>, _ project: KeyPath<Project, T>
  ) -> T? {
    switch owner {
    case .workspace(let id):
      return workspaces.first { $0.id == id }?[keyPath: workspace]
    case .project(let id):
      return workspaces.lazy.flatMap(\.projects).first { $0.id == id }?[keyPath: project]
    }
  }

  /// Changes the field of the workspace or the project of owner, by its key
  /// path in each.
  private func change<T>(
    _ owner: GrantOwner, _ workspace: WritableKeyPath<Workspace, T>,
    _ project: WritableKeyPath<Project, T>, _ change: (inout T) -> Void
  ) {
    for w in workspaces.indices {
      switch owner {
      case .workspace(let id) where workspaces[w].id == id:
        change(&workspaces[w][keyPath: workspace])
        return
      case .project(let id):
        if let p = workspaces[w].projects.firstIndex(where: { $0.id == id }) {
          change(&workspaces[w].projects[p][keyPath: project])
          return
        }
      default:
        continue
      }
    }
  }

  /// The name of a workspace or a project, or "" when the list does not
  /// hold it.
  func name(of owner: GrantOwner) -> String {
    field(owner, \.name, \.name) ?? ""
  }

  /// The skills and plugins of a workspace or a project, by name, or none
  /// when the list does not hold it. The core lists them in the order of
  /// their adds, and an update is an add: by name, a row never jumps.
  func extensions(of owner: GrantOwner) -> [Extension] {
    let items = field(owner, \.extensions, \.extensions) ?? nil
    return (items ?? []).sorted { $0.name.localizedStandardCompare($1.name) == .orderedAscending }
  }

  /// Sends the add of the skill or the plugin that an inspection read, with
  /// its commit, ref, kind and name, and gives its id. On its result it takes
  /// the place of the item of the same source and folder, or joins its
  /// owner: an update is such an add.
  @discardableResult
  func addExtension(to owner: GrantOwner, source: String, path: String?, answer: Inspected)
    -> UUID
  {
    let id = UUID()
    let item = Extension(
      id: id, source: source, path: path, commit: answer.commit ?? "", name: answer.name ?? "",
      ref: answer.ref, kind: answer.kind)
    var add = AddExtension(
      id: id, workspace: nil, project: nil, source: source, path: path, commit: item.commit,
      name: item.name, ref: item.ref, kind: item.kind)
    switch owner {
    case .workspace(let workspace): add.workspace = workspace
    case .project(let project): add.project = project
    }
    waiting.insert(id)
    adding = Task {
      finish(await send(.addExtension(add), id), id: id, kind: "skill or plugin") {
        change(owner, \.extensions, \.extensions) { items in
          items =
            (items ?? []).filter { $0.source != source || ($0.path ?? "") != (path ?? "") }
            + [item]
        }
      }
    }
    return id
  }

  /// Sends the remove of a skill or a plugin. On its result it leaves its
  /// owner; a refusal keeps it, with the reason.
  func removeExtension(_ item: UUID, from owner: GrantOwner) {
    removing.insert(item)
    refusals[item] = nil
    let id = UUID()
    adding = Task {
      let result = await send(.removeExtension(RemoveExtension(id: id, extension: item)), id)
      removing.remove(item)
      switch result.outcome {
      case .done, .alreadyDone:
        change(owner, \.extensions, \.extensions) { $0?.removeAll { $0.id == item } }
      default:
        refusals[item] = result.reason ?? "The core did not remove the skill or plugin."
      }
    }
  }

  /// Asks a Servo for the list of each connector that gives one, unless
  /// that list is on its way. While it comes, the list keeps its last paths;
  /// a failure keeps them too, with its reason. A load that found a list on
  /// its way asks again when that one fails: a Servo can have connected since.
  func loadResources() async {
    for connector in connectors where connector.list == true {
      let id = connector.id
      if resources[id]?.loading == true {
        reload.insert(id)
        continue
      }
      resources[id, default: ResourceList()].loading = true
      var list: ResourceList
      repeat {
        reload.remove(id)
        let (result, data) = await fetch(
          Fetch(id: UUID(), file: nil, session: nil, connector: id, command: nil))
        list = resources[id] ?? ResourceList()
        list.loading = false
        if result.outcome == .done {
          list.paths = ResourceList.paths(in: data)
          list.failure = nil
        } else {
          list.failure = result.reason ?? "the list did not come"
        }
      } while list.failure != nil && reload.contains(id)
      resources[id] = list
    }
  }
}

extension WorkspaceStore {
  /// A sheet of the window: the one of a new workspace, the one of a new
  /// project in the workspace of this id, the one of a new grant, the one
  /// of a change of the grant of this id, the one of a new skill or plugin,
  /// or the contents or the update of the item of this id.
  enum Sheet: Hashable, Identifiable {
    case workspace
    case project(UUID)
    case connect(GrantOwner)
    case edit(GrantOwner, UUID)
    case add(GrantOwner)
    case contents(GrantOwner, UUID)
    case update(GrantOwner, UUID)

    var id: Self { self }
  }
}

/// What a grant belongs to: a workspace or a project.
enum GrantOwner: Hashable {
  case workspace(UUID)
  case project(UUID)
}
