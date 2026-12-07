import SwiftUI

/// The icon of the tray, with the count of the sessions that wait for the
/// person. It exists from the start of the app, so it opens the window when
/// the store asks for it.
struct TrayLabel: View {
  let store: SessionStore
  @Environment(\.openWindow) private var openWindow

  var body: some View {
    Group {
      if store.waitingCount > 0 {
        Text("\(Image(systemName: "sparkles")) \(store.waitingCount)")
      } else {
        Image(systemName: "sparkles")
      }
    }
    // `initial` takes a request made before the label appeared.
    .onChange(of: store.wantsWindow, initial: true) { _, wants in
      guard wants else { return }
      store.wantsWindow = false
      openWindow(id: "main")
      NSApp.activate()
    }
  }
}
