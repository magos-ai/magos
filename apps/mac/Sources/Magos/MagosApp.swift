import SwiftUI

/// The Mac app of Magos. At its start it registers the helper
/// (`Helper.swift`) and connects to the core (`CoreLink.swift`). Its window
/// shows the open workspace: its main agent and projects on the rail, the
/// agents of a project as tabs, and an agent's tasks in the inspector; the
/// tray shows the open tasks. The window opens at a start by hand, and
/// not at login (`AppDelegate.swift`).
@main
struct MagosApp: App {
  @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate

  var body: some Scene {
    Window("Magos", id: "main") {
      MainView(
        workspaces: delegate.workspaces, store: delegate.store, agents: delegate.agents,
        places: delegate.places
      )
      // Each sheet of the library reads the answers of the checks.
      .environment(delegate.checks)
    }
    // The title of the open workspace or project stands in the toolbar.
    .windowToolbarStyle(.unified)
    // Icon only keeps the toolbar 52 high: with text it is 66.
    .windowToolbarLabelStyle(fixed: .iconOnly)
    .defaultLaunchBehavior(.suppressed)
    // A restored window would open at login too.
    .restorationBehavior(.disabled)
    .commands {
      WorkspaceCommands(
        workspaces: delegate.workspaces, store: delegate.store, appPlaces: delegate.places)
      InspectorCommands()
      TextSizeCommands()
    }
    Settings {
      AppSettings(store: delegate.store, send: delegate.link.send)
    }
    MenuBarExtra {
      TrayMenu(store: delegate.store)
    } label: {
      TrayLabel(store: delegate.store)
    }
  }
}

/// File › New Workspace…, and the Go menu: back, the main agent and the
/// projects of the open workspace, and the workspaces.
private struct WorkspaceCommands: Commands {
  let workspaces: WorkspaceStore
  let store: SessionStore
  /// The places that the app holds: New Project… works with the window
  /// closed too, as from the tray. #108 gives each window its own.
  let appPlaces: WindowPlaces
  @FocusedValue(\.windowPlaces) private var places

  var body: some Commands {
    CommandGroup(after: .newItem) {
      Button("New Workspace…") {
        workspaces.open(.workspace)
        store.wantsWindow = true
      }
      .keyboardShortcut("n", modifiers: [.command, .shift])
      // As the switcher: with no link to the core, no add.
      .disabled(!store.linked)
      // In the workspace that the window shows, or showed last; "Other" has
      // none.
      Button("New Project…") {
        if let id = appPlaces.shownWorkspace?.id {
          workspaces.open(.project(id))
          store.wantsWindow = true
        }
      }
      .keyboardShortcut("n")
      .disabled(!store.linked || appPlaces.shownWorkspace == nil)
    }
    CommandMenu("Go") {
      let key = places?.shownKey
      Button("Back") {
        if let key { places?.back(for: key) }
      }
      .keyboardShortcut("[", modifiers: .command)
      .disabled(key.flatMap { places?.stacks[$0]?.isEmpty == false } != true)
      let workspace = places?.shownWorkspace
      Button("Main Agent") {
        if let workspace { places?.choose(.main, in: workspace) }
      }
      .keyboardShortcut("1", modifiers: .command)
      .disabled(workspace == nil)
      if let workspace {
        ForEach(Array(workspace.projects.enumerated()), id: \.element.id) { index, project in
          Button(project.name) {
            places?.choose(.project(project.id), in: workspace)
          }
          .keyboardShortcut(
            index < 8 ? KeyboardShortcut(KeyEquivalent(Character("\(index + 2)"))) : nil)
        }
      }
      Divider()
      Menu("Workspace") {
        ForEach(Array(workspaces.workspaces.enumerated()), id: \.element.id) { index, workspace in
          item(workspace.name, place: .workspace(workspace.id))
            .keyboardShortcut(
              index < 9
                ? KeyboardShortcut(
                  KeyEquivalent(Character("\(index + 1)")), modifiers: [.control, .command])
                : nil)
        }
        if workspaces.places(in: store.overview).contains(.other) {
          item("Other", place: .other)
        }
      }
      .disabled(places == nil)
    }
  }

  /// A place of the Workspace menu, with a check on the open one.
  private func item(_ title: String, place: Place) -> some View {
    Toggle(
      title,
      isOn: Binding(get: { places?.shown == place }, set: { _ in places?.choose(place) }))
  }
}
