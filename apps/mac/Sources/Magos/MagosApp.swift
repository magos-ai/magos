import ServiceManagement
import SwiftUI

/// The Mac app of Magos. At its start it registers the helper
/// (`Helper.swift`) and connects to the core (`CoreLink.swift`); its window
/// shows the state of the two agents and of the sessions.
@main
struct MagosApp: App {
  @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate

  var body: some Scene {
    WindowGroup {
      MainView(agents: delegate.agents, store: delegate.store)
    }
  }
}

struct MainView: View {
  @ObservedObject var agents: Agents
  @ObservedObject var store: SessionStore

  var body: some View {
    VStack(alignment: .leading, spacing: 8) {
      Text("Magos")
        .font(.title)
      ForEach(agents.state.lines, id: \.self) { line in
        Text(line)
      }
      if agents.state.needsApproval {
        Button("Open Login Items") {
          SMAppService.openSystemSettingsLoginItems()
        }
      }
      Text(store.connection)
      Text("\(store.overview.sessions.count) sessions, \(store.waitingCount) waiting for you")
    }
    .padding()
  }
}
