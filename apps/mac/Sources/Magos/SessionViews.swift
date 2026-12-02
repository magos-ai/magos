import MagosProtocol
import ServiceManagement
import SwiftUI

/// The window: the state of the agents and of the connection, and every
/// session, the newest first.
struct MainView: View {
  @ObservedObject var agents: Agents
  @ObservedObject var store: SessionStore

  var body: some View {
    VStack(alignment: .leading, spacing: 4) {
      ForEach(agents.state.lines, id: \.self) { line in
        Text(line)
      }
      if agents.state.needsApproval {
        Button("Open Login Items") {
          SMAppService.openSystemSettingsLoginItems()
        }
      }
      Text(store.connection)
      List(store.newestFirst, id: \.id, selection: $store.selected) { session in
        SessionRow(session: session)
      }
      .overlay {
        if store.loaded && store.overview.sessions.isEmpty {
          Text("No sessions yet.")
            .foregroundStyle(.secondary)
        }
      }
    }
    .font(.callout)
    .padding()
    .frame(minWidth: 520, minHeight: 320)
  }
}

/// One session: its title, state, harness and model, time, and last step.
struct SessionRow: View {
  let session: Session

  var body: some View {
    VStack(alignment: .leading, spacing: 2) {
      HStack {
        Text(displayTitle(session))
          .font(.headline)
          .lineLimit(1)
        Spacer()
        Text(stateWords(session.status))
          .foregroundStyle(session.status == .waiting ? Color.orange : Color.secondary)
      }
      HStack(spacing: 8) {
        Text(
          [session.harness, session.model ?? ""].filter { !$0.isEmpty }.joined(separator: " · "))
        time
        if !session.connected && !hasEnded(session.status) {
          Label("Its computer is not connected", systemImage: "bolt.horizontal.circle")
        }
      }
      .font(.caption)
      .foregroundStyle(.secondary)
      if let step = session.lastStep {
        Text(step)
          .font(.caption)
          .foregroundStyle(.secondary)
          .lineLimit(1)
      }
    }
    .padding(.vertical, 2)
    // The separator starts at the row's edge, not at the text of the Label.
    .alignmentGuide(.listRowSeparatorLeading) { _ in 0 }
  }

  /// From the start to now while the session runs, and to its end after it
  /// ended. A resume (#14) changes the status, so endedAt counts only while
  /// the status says that the session ended.
  @ViewBuilder private var time: some View {
    let start = Date(timeIntervalSince1970: Double(session.startedAt) / 1000)
    if !hasEnded(session.status) {
      Text(timerInterval: start...Date.distantFuture, countsDown: false)
    } else if let end = session.endedAt {
      // The same form as the timer: 0:07 under an hour, 1:00:07 after.
      let length = max(0, end - session.startedAt)
      Text(
        Duration.milliseconds(length)
          .formatted(.time(pattern: length < 3_600_000 ? .minuteSecond : .hourMinuteSecond)))
    }
  }
}

/// The icon of the tray, with the count of the sessions that wait for the
/// person. It exists from the start of the app, so it opens the window when
/// the store asks for it.
struct TrayLabel: View {
  @ObservedObject var store: SessionStore
  @Environment(\.openWindow) private var openWindow

  var body: some View {
    Group {
      if store.waitingCount > 0 {
        Text("\(Image(systemName: "sparkles")) \(store.waitingCount)")
      } else {
        Image(systemName: "sparkles")
      }
    }
    // onReceive gives the current value at once, so a request made before
    // the label appeared is not lost. @Published sends in willSet, so a reset
    // inside the send would be overwritten: it waits for the next turn.
    .onReceive(store.$wantsWindow) { wants in
      guard wants else { return }
      DispatchQueue.main.async { store.wantsWindow = false }
      openWindow(id: "main")
      NSApp.activate()
    }
  }
}

/// The menu of the tray: the sessions that run, and the window.
struct TrayMenu: View {
  @ObservedObject var store: SessionStore

  var body: some View {
    // The list is the last that the core sent: the line says whether the
    // core still updates it.
    Text(store.connection)
    Divider()
    if store.loaded && store.running.isEmpty {
      Text("No session runs.")
    }
    ForEach(store.running, id: \.id) { session in
      Button("\(displayTitle(session)) — \(stateWords(session.status))") {
        store.show(session.id)
      }
    }
    Divider()
    Button("Open Magos") {
      store.wantsWindow = true
    }
    Button("Quit Magos") {
      NSApp.terminate(nil)
    }
  }
}

/// The title of a session, or its harness when the prompt had no text.
func displayTitle(_ session: Session) -> String {
  session.title.allSatisfy(\.isWhitespace) ? session.harness : session.title
}

/// The words that the window and the tray give a status.
func stateWords(_ status: Status) -> String {
  switch status {
  case .starting, .working: "working"
  case .waiting: "waiting for you"
  case .done: "done"
  case .failed: "failed"
  case .cancelled: "cancelled"
  case .lost: "lost"
  }
}

func hasEnded(_ status: Status) -> Bool {
  [.done, .failed, .cancelled, .lost].contains(status)
}
