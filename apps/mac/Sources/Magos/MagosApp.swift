import ServiceManagement
import SwiftUI

/// The Mac app of Magos. At its start it registers the helper
/// (`Helper.swift`), and its window shows the state of the two agents.
@main
struct MagosApp: App {
  // Not @State: on the Command Line Tools, Swift 6.4 has no plugin for the
  // macro of @State.
  @StateObject private var agents = Agents()

  var body: some Scene {
    WindowGroup {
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
      }
      .padding()
      // The person can approve or turn off an agent in Login Items while the
      // app runs: read the agents again when the app comes back.
      .onReceive(
        NotificationCenter.default.publisher(for: NSApplication.didBecomeActiveNotification)
      ) { _ in
        agents.state = Helper.start()
      }
    }
  }
}

/// The state of the agents that the window shows.
@MainActor
final class Agents: ObservableObject {
  @Published var state = Helper.start()
}
