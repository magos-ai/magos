import SwiftUI

/// The Mac app of Magos. At its start it registers the helper
/// (`Helper.swift`) and connects to the core (`CoreLink.swift`). Its window
/// lists every session, and the tray the sessions that run. The window opens
/// at a start by hand, and not at login (`AppDelegate.swift`).
@main
struct MagosApp: App {
  @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate

  var body: some Scene {
    Window("Magos", id: "main") {
      MainView(agents: delegate.agents, store: delegate.store)
    }
    .defaultLaunchBehavior(.suppressed)
    // A restored window would open at login too.
    .restorationBehavior(.disabled)
    MenuBarExtra {
      TrayMenu(store: delegate.store)
    } label: {
      TrayLabel(store: delegate.store)
    }
  }
}
