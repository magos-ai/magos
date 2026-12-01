import ServiceManagement
import SwiftUI

/// The Mac app of Magos. At its start it registers the helper
/// (`Helper.swift`), and its window shows the state of the two agents.
@main
struct MagosApp: App {
  private let helper = Helper.start()

  var body: some Scene {
    WindowGroup {
      VStack(alignment: .leading, spacing: 8) {
        Text("Magos")
          .font(.title)
        ForEach(helper.lines, id: \.self) { line in
          Text(line)
        }
        if helper.needsApproval {
          Button("Open Login Items") {
            SMAppService.openSystemSettingsLoginItems()
          }
        }
      }
      .padding()
    }
  }
}
