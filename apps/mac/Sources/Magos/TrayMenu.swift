import SwiftUI

/// The menu of the tray: the sessions that run, and the window.
struct TrayMenu: View {
  @ObservedObject var store: SessionStore

  var body: some View {
    // The list is the last that the core sent: the line says whether the
    // core still updates it.
    Text(store.connection)
    Divider()
    if store.loaded && store.running.isEmpty {
      Text("No session runs.")
    }
    ForEach(store.running, id: \.id) { session in
      Button("\(displayTitle(session)) — \(stateWords(session.status))") {
        store.show(session.id)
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
