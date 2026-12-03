import Foundation
import MagosProtocol

/// The workspaces of the last welcome, the current one, and the adds of new
/// ones. The current workspace is state of this Mac, kept in `UserDefaults`.
@MainActor
final class WorkspaceStore: ObservableObject {
  private static let currentKey = "currentWorkspace"

  @Published private(set) var workspaces: [Workspace] = []
  /// False until the first welcome: an empty list before it says nothing.
  @Published private(set) var loaded = false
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
  private var waiting: Set<UUID> = []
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

  /// Takes the list of a welcome. With no workspace and no add that waits,
  /// it adds "Personal" and selects it.
  func replace(_ list: [Workspace]) {
    workspaces = list
    loaded = true
    if list.isEmpty && waiting.isEmpty {
      add(name: "Personal", color: "green", glyph: "sparkle", select: true)
    }
  }

  /// Sends the add of a workspace, and gives its id. On its result the
  /// workspace is appended, and selected when `select` is true and no
  /// `cancelSelect` came; the next welcome gives its stored form.
  @discardableResult
  func add(name: String, color: String, glyph: String, select: Bool) -> UUID {
    let workspace = Workspace(
      id: UUID(), name: name.trimmingCharacters(in: .whitespacesAndNewlines), color: color,
      glyph: glyph, grants: [], projects: [])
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

  /// The add of the sheet goes on, but no longer selects its workspace.
  func cancelSelect() {
    selecting = nil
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
  }

  /// Switches to the place of a session that the tray or a notification
  /// opens.
  func follow(_ session: Session) {
    current = place(of: session)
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
