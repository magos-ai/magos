import Foundation
import MagosProtocol

/// The workspaces of the last welcome, the current one, and the adds of new
/// ones. The current workspace is state of this Mac, kept in `UserDefaults`.
@MainActor
final class WorkspaceStore: ObservableObject {
  private static let currentKey = "currentWorkspace"
  /// The id of the first-run "Personal", the same in each copy of the app:
  /// when two apps add it on one empty core, the core makes it once and
  /// answers the second add `alreadyDone` (ADR 0009).
  static let personal = UUID(uuidString: "B3E9754C-587A-4215-BCB2-009203716C31")!

  @Published private(set) var workspaces: [Workspace] = []
  /// The workspace of the window, as the person picked it last. `shown`
  /// gives the one to show.
  @Published var current: Place? {
    didSet {
      if case .workspace(let id) = current {
        defaults.set(id.uuidString, forKey: Self.currentKey)
      }
    }
  }
  /// The reason of each refused add, by its id.
  @Published private(set) var refusals: [UUID: String] = [:]
  /// True while the sheet of a new workspace is open.
  @Published var composing = false
  /// The task of the last add: a test awaits it.
  private(set) var adding: Task<Void, Never>?

  private let defaults: UserDefaults
  private let send: @MainActor (Message, UUID) async -> CommandResult
  /// The ids of the adds that wait for their result.
  @Published private(set) var waiting: Set<UUID> = []
  /// The add that selects its workspace when it is made.
  private var selecting: UUID?

  init(
    defaults: UserDefaults = .standard,
    send: @escaping @MainActor (Message, UUID) async -> CommandResult
  ) {
    self.defaults = defaults
    self.send = send
    current = defaults.string(forKey: Self.currentKey).flatMap(UUID.init).map(Place.workspace)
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
      agent: Agent(id: id, name: cut, main: true))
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
  /// id of another add changes nothing.
  func cancelSelect(_ id: UUID) {
    if selecting == id {
      selecting = nil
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
        current = .workspace(workspace.id)
      }
    default:
      refusals[workspace.id] = result.reason ?? "The core did not make the workspace."
    }
    if selecting == workspace.id {
      selecting = nil
    }
    addPersonalIfNone()
  }

  /// Switches to the place of a session that the tray or a notification
  /// opens. As each choice of the person, it beats an add that waits to
  /// select its workspace.
  func follow(_ session: Session) {
    selecting = nil
    current = place(of: session)
  }

  /// Switches to a place that the person picks, on the rail or in the View
  /// menu, also while the window is closed. Gives true when the selected
  /// session is in another place: `SessionStore.choose` clears the
  /// selection, or it would switch the window back when it opens.
  func choose(_ place: Place, selected: Session?) -> Bool {
    selecting = nil
    current = place
    return selected.map { self.place(of: $0) != place } ?? false
  }

  /// The workspace of a session, or "Other" when it has none or one that the
  /// list does not hold.
  func place(of session: Session) -> Place {
    guard let id = session.workspace, workspaces.contains(where: { $0.id == id }) else {
      return .other
    }
    return .workspace(id)
  }

  /// The current place while it exists, else the first one.
  func shown(in overview: Overview) -> Place? {
    let places = places(in: overview)
    if let current, places.contains(current) {
      return current
    }
    return places.first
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
}

/// A place of the rail: a workspace, or "Other", which holds the sessions of
/// no workspace that the list holds.
enum Place: Hashable {
  case workspace(UUID)
  case other
}
