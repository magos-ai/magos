import SwiftUI

/// The window: the state of the agents and of the connection, and every
/// session, the newest first.
struct MainView: View {
  @ObservedObject var agents: Agents
  @ObservedObject var store: SessionStore

  var body: some View {
    VStack(alignment: .leading, spacing: 4) {
      HelperNotice(state: agents.state)
      Text(store.connection)
      SessionList(sessions: store.newestFirst, selection: $store.selected)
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
