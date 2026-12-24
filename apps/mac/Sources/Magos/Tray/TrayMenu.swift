import SwiftUI

/// The menu of the tray: the open tasks, and the window.
struct TrayMenu: View {
  let store: SessionStore

  var body: some View {
    // The list is the last that the core sent: the line says whether the
    // core still updates it.
    Text(store.connection)
    Divider()
    if store.loaded && store.openTasks.isEmpty {
      Text("No open tasks.")
    }
    ForEach(store.openTasks) { task in
      Button("\(displayTitle(task.steps[0])) — \(stateWords(task.state))") {
        store.show(task.id)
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
