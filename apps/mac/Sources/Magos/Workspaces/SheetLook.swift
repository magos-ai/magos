import AppKit
import SwiftUI

/// The look of the title of a sheet.
extension View {
  func sheetTitle() -> some View {
    font(.system(size: 15, weight: .semibold)).lineLimit(1)
  }
}

/// A text field of a sheet, on a rounded fill. Its prompt is a text of its
/// own: the prompt of a plain field moves 2 pt to the left for a moment
/// when the field takes the focus.
struct SheetField: View {
  let prompt: String
  @Binding var text: String

  init(_ prompt: String, text: Binding<String>) {
    self.prompt = prompt
    _text = text
  }

  var body: some View {
    TextField(prompt, text: $text, prompt: Text(""))
      .textFieldStyle(.plain)
      .overlay(alignment: .leading) {
        if text.isEmpty {
          Text(prompt)
            .foregroundStyle(Color(nsColor: .placeholderTextColor))
            .lineLimit(1)
            .allowsHitTesting(false)
            .accessibilityHidden(true)
        }
      }
      .padding(.horizontal, 8)
      .frame(height: 30)
      .background(.quaternary, in: RoundedRectangle(cornerRadius: 7, style: .continuous))
  }
}
