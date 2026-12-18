import SwiftUI

/// The `Settings` scene, Magos › Settings… (⌘,): one pane, Appearance.
struct AppSettings: View {
  @AppStorage(AppAppearance.key) private var appearance = AppAppearance.auto
  @AppStorage(AgentIcons.key) private var icons = AgentIcons.characters

  var body: some View {
    TabView {
      Tab("Appearance", systemImage: "circle.lefthalf.filled") {
        Form {
          Picker("Appearance:", selection: $appearance) {
            Text("Auto").tag(AppAppearance.auto)
            Text("Light").tag(AppAppearance.light)
            Text("Dark").tag(AppAppearance.dark)
          }
          .pickerStyle(.radioGroup)
          .horizontalRadioGroupLayout()
          Picker("Agent icons:", selection: $icons) {
            Text("Characters").tag(AgentIcons.characters)
            Text("Initials").tag(AgentIcons.initials)
          }
          .pickerStyle(.radioGroup)
        }
        .padding(20)
        .frame(width: 440)
      }
    }
    .onChange(of: appearance) { NSApp.appearance = appearance.appearance }
  }
}

/// The appearance of every window of the app and of its tray's menu: Auto
/// follows macOS. The app sets it at its launch, before the first window.
enum AppAppearance: String {
  case auto, light, dark

  static let key = "appearance"

  var appearance: NSAppearance? {
    switch self {
    case .auto: nil
    case .light: NSAppearance(named: .aqua)
    case .dark: NSAppearance(named: .darkAqua)
    }
  }

  /// The stored choice; no value, or one that is no case, is Auto.
  static func stored(in defaults: UserDefaults = .standard) -> AppAppearance {
    (defaults.object(forKey: key) as? String).flatMap(AppAppearance.init) ?? .auto
  }
}
