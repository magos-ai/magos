import SwiftUI

/// The Mac app of Magos. At its start it registers the helper
/// (`Helper.swift`) and connects to the core (`CoreLink.swift`). Its window
/// shows the workspaces, the agent of the current one and its sessions, and
/// the tray the sessions that run. The window opens at a start by hand, and
/// not at login (`AppDelegate.swift`).
@main
struct MagosApp: App {
  @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate

  var body: some Scene {
    Window("Magos", id: "main") {
      MainView(workspaces: delegate.workspaces, store: delegate.store, agents: delegate.agents)
    }
    // The toolbar row holds the traffic lights, and no title.
    .windowToolbarStyle(.unified(showsTitle: false))
    // The toolbar holds a custom view, not a label, so its menu offers no
    // display modes. Icon only keeps it 52 high: with text it is 66.
    .windowToolbarLabelStyle(fixed: .iconOnly)
    .defaultLaunchBehavior(.suppressed)
    // A restored window would open at login too.
    .restorationBehavior(.disabled)
    .commands {
      WorkspaceCommands(workspaces: delegate.workspaces, store: delegate.store)
    }
    Settings {
      AppSettings()
    }
    MenuBarExtra {
      TrayMenu(store: delegate.store)
    } label: {
      TrayLabel(store: delegate.store)
    }
  }
}

/// File › New Workspace…, and View › one item for each workspace.
private struct WorkspaceCommands: Commands {
  let workspaces: WorkspaceStore
  let store: SessionStore
  @FocusedValue(\.windowPlaces) private var places

  var body: some Commands {
    CommandGroup(after: .newItem) {
      Button("New Workspace…") {
        workspaces.composing = true
        store.wantsWindow = true
      }
      .keyboardShortcut("n", modifiers: [.command, .shift])
      // As "+" on the rail: with no link to the core, no add.
      .disabled(!store.linked)
    }
    CommandGroup(before: .toolbar) {
      ForEach(Array(workspaces.workspaces.enumerated()), id: \.element.id) { index, workspace in
        Button(workspace.name) {
          places?.choose(.workspace(workspace.id))
        }
        .disabled(places == nil)
        .keyboardShortcut(
          index < 9
            ? KeyboardShortcut(KeyEquivalent(Character("\(index + 1)")), modifiers: .command)
            : nil)
      }
    }
  }
}
