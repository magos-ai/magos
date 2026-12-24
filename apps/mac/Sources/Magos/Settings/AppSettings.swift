import MagosProtocol
import SwiftUI

/// The `Settings` scene, Magos › Settings… (⌘,): the panes Appearance and
/// Tasks.
struct AppSettings: View {
  let store: SessionStore
  /// Sends a command to the core.
  let send: @MainActor (Message, UUID) async -> CommandResult
  @AppStorage(AppAppearance.key) private var appearance = AppAppearance.auto
  @AppStorage(TextSize.key) private var textSize = TextSize.normal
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
          LabeledContent("Text size:") {
            HStack {
              Slider(
                value: Binding(
                  get: { Double(TextSize.steps.firstIndex(of: textSize) ?? 0) },
                  set: { textSize = TextSize.steps[Int($0.rounded())] }),
                in: 0...Double(TextSize.steps.count - 1), step: 1
              ) {
                Text("Text size")
              } minimumValueLabel: {
                Text("A").font(.system(size: 10))
              } maximumValueLabel: {
                Text("A").font(.system(size: 16))
              }
              .labelsHidden()
              // Shown off the default only; its place stays, so the slider
              // keeps its width.
              let normal = textSize == TextSize.normal
              Button("Reset") { textSize = TextSize.normal }
                .opacity(normal ? 0 : 1)
                .disabled(normal)
                .accessibilityHidden(normal)
            }
          }
          Picker("Agent icons:", selection: $icons) {
            Text("Characters").tag(AgentIcons.characters)
            Text("Initials").tag(AgentIcons.initials)
          }
          .pickerStyle(.radioGroup)
        }
        .padding(20)
        .frame(width: 440)
      }
      Tab("Tasks", systemImage: "checklist") {
        TasksPane(store: store, send: send)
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
