import SwiftUI

/// The look of the parts of a sheet: its title, and a text field on a
/// rounded fill.
extension View {
  func sheetTitle() -> some View {
    font(.system(size: 15, weight: .semibold)).lineLimit(1)
  }

  func sheetField() -> some View {
    textFieldStyle(.plain)
      .padding(.horizontal, 8)
      .frame(height: 30)
      .background(.quaternary, in: RoundedRectangle(cornerRadius: 7, style: .continuous))
  }
}
