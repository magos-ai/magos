import Combine
import Foundation
import MagosProtocol

/// The state of the sessions that the window, the tray, the badge and the
/// notifications read: the overview of the last welcome, and each entry after
/// it folded in.
@MainActor
final class SessionStore: ObservableObject {
  @Published private(set) var overview = Overview(sessions: [])
  /// False until the first welcome: an empty overview before it says nothing.
  @Published private(set) var loaded = false
  /// The line about the connection: under the spinner before the first
  /// welcome, in the bar over the content while there is no link, and in the
  /// runners popover.
  @Published var connection = "Connecting to the core…"
  /// True from a welcome to the end of its connection.
  @Published var linked = false
  /// The Servos that are connected to the core now.
  @Published private(set) var online: Set<UUID> = []
  @Published var selected: UUID?
  /// The selected session, while the overview holds it.
  var selectedSession: Session? {
    overview.sessions.first { $0.id == selected }
  }
  /// True when code that is no view asks for the window: the tray label opens
  /// it and sets this back to false.
  @Published var wantsWindow = false
  /// Each one runs after each welcome and each entry.
  var changed: [(Overview) -> Void] = []
  /// Each entry that ends a session `done`, as it comes: the agent's
  /// character nudges for it. A subject, not a value: the entries of one read
  /// of the link fold in one turn, and a view sees only the last value of a
  /// turn. A welcome sends none, so a session that ended while the app had
  /// no link plays nothing.
  let finished = PassthroughSubject<LogEntry, Never>()

  /// The number of the last entry in the overview.
  private var last = 0

  func replace(_ overview: Overview, stored: Int, servos: [UUID]) {
    self.overview = overview
    last = stored
    online = Set(servos)
    loaded = true
    tell()
  }

  /// Folds an entry. It gives false, and folds nothing, when the number of the
  /// entry is not the one after the last: the fold of an entry is not
  /// idempotent, and a gap would lose a change.
  func take(_ entry: LogEntry) -> Bool {
    guard entry.seq == last + 1 else { return false }
    overview = fold(overview, entry)
    last = entry.seq
    if case .ended(let body) = entry.body, body.outcome == .done {
      finished.send(entry)
    }
    if let servo = entry.servo {
      switch entry.body {
      case .servoConnected: online.insert(servo)
      case .servoLost: online.remove(servo)
      default: break
      }
    }
    tell()
    return true
  }

  private func tell() {
    for hook in changed {
      hook(overview)
    }
  }

  /// Switches to a place that the person picks, on the rail or in the View
  /// menu (`WorkspaceStore.choose`), and clears a selection of another
  /// place.
  func choose(_ place: Place, in workspaces: WorkspaceStore) {
    if workspaces.choose(place, selected: selectedSession) {
      selected = nil
    }
  }

  /// Selects a session, or none, and asks for the window.
  func show(_ session: UUID?) {
    selected = session
    wantsWindow = true
  }

  /// Every session, the newest first.
  var newestFirst: [Session] {
    overview.sessions.sorted { $0.startedAt > $1.startedAt }
  }

  /// The sessions that run, the newest first.
  var running: [Session] {
    newestFirst.filter { !hasEnded($0.status) }
  }

  /// The count of the sessions that wait for the person.
  var waitingCount: Int {
    overview.sessions.count { $0.status == .waiting }
  }

  /// The count of the open questions of the sessions that wait.
  var openQuestionCount: Int {
    countOpenQuestions(overview.sessions)
  }
}

func hasEnded(_ status: Status) -> Bool {
  [.done, .failed, .cancelled, .lost].contains(status)
}

/// The count of the open questions of the sessions that wait.
func countOpenQuestions(_ sessions: [Session]) -> Int {
  sessions.filter { $0.status == .waiting }.reduce(0) { $0 + $1.questions.count }
}
