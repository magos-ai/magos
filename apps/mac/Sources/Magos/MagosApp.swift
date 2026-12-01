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
    }
  }
}

/// The state of the agents that the window shows. The registration runs once
/// for the app, in a task: it waits for an old agent to stop, and the window
/// does not wait for it.
@MainActor
final class Agents: ObservableObject {
  @Published var state = Helper.State()

  init() {
    Task { state = await Helper.start() }
  }
}
