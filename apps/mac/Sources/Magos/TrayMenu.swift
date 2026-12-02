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

/// The icon of the tray, with the count of the sessions that wait for the
/// person. It exists from the start of the app, so it opens the window when
/// the store asks for it.
struct TrayLabel: View {
  @ObservedObject var store: SessionStore
  @Environment(\.openWindow) private var openWindow

  var body: some View {
    Group {
      if store.waitingCount > 0 {
        Text("\(Image(systemName: "sparkles")) \(store.waitingCount)")
      } else {
        Image(systemName: "sparkles")
      }
    }
    // onReceive gives the current value at once, so a request made before
    // the label appeared is not lost. @Published sends in willSet, so a reset
    // inside the send would be overwritten: it waits for the next turn.
    .onReceive(store.$wantsWindow) { wants in
      guard wants else { return }
      DispatchQueue.main.async { store.wantsWindow = false }
      openWindow(id: "main")
      NSApp.activate()
    }
  }
}
