import SwiftUI

/// The ⋯ menu at the trailing edge of a row, with the commands of its context
/// menu.
struct RowMenu<Actions: View>: View {
  /// The name of the item of the row, for VoiceOver.
  let name: String
  @ViewBuilder let actions: Actions

  var body: some View {
    Menu {
      actions
    } label: {
      Image(systemName: "ellipsis").frame(width: 28, height: 28).contentShape(.rect)
    }
    .menuStyle(.button)
    .buttonStyle(.plain)
    .menuIndicator(.hidden)
    .fixedSize()
    .accessibilityLabel("Actions of \(name)")
  }
}
