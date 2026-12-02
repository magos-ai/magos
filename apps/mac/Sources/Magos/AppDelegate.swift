import AppKit

/// Owns the objects of the app, and starts them once: first the agents
/// (`Helper.swift`), then the connection to the core, so that the app never
/// talks to the core of an older copy that launchd still runs.
@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
  let agents = Agents()
  let store = SessionStore()
  private(set) lazy var link = CoreLink(store: store)

  func applicationDidFinishLaunching(_ notification: Notification) {
    Task {
      agents.state = await Helper.start()
      link.start()
    }
  }
}

/// The state of the agents that the window shows.
@MainActor
final class Agents: ObservableObject {
  @Published var state = Helper.State()
}
