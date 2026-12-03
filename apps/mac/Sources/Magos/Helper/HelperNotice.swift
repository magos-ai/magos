import ServiceManagement
import SwiftUI

/// The lines about the helper, and "Open Login Items" while macOS waits for
/// the approval of an agent.
struct HelperNotice: View {
  let state: Helper.State

  var body: some View {
    ForEach(state.lines, id: \.self) { line in
      Text(line)
    }
    if state.needsApproval {
      Button("Open Login Items") {
        SMAppService.openSystemSettingsLoginItems()
      }
    }
  }
}
