import SwiftUI

/// The `Settings` scene, Magos › Settings… (⌘,): one pane, General.
struct AppSettings: View {
  @AppStorage(AgentIcons.key) private var icons = AgentIcons.characters

  var body: some View {
    TabView {
      Tab("General", systemImage: "gearshape") {
        Form {
          Picker("Agent icons:", selection: $icons) {
            Text("Characters").tag(AgentIcons.characters)
            Text("Initials").tag(AgentIcons.initials)
          }
          .pickerStyle(.radioGroup)
        }
        .padding(20)
        .frame(width: 360)
      }
    }
  }
}
