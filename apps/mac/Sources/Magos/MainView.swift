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
