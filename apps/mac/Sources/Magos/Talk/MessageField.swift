import SwiftUI

/// The field where the person writes, with what stands at its end: Return
/// submits, and ⇧Return or ⌥Return makes a new line. It grows up to 8 lines
/// and then scrolls. `messageFrame()` draws its border.
struct MessageField<End: View>: View {
  let prompt: LocalizedStringKey
  @Binding var text: String
  var secret = false
  let submit: () -> Void
  @ViewBuilder let end: End
  @FocusState private var focused: Bool

  var body: some View {
    HStack(alignment: .bottom, spacing: 8) {
      field
        .textFieldStyle(.plain)
        .contentFont()
        .focused($focused)
        .onSubmit {
          submit()
          // A submit takes the focus away.
          focused = true
        }
        .padding(.vertical, 6)
        .padding(.leading, 16)
        .frame(minHeight: 28)
      // In the middle of the last line, also a button that is lower than ↑.
      end.frame(minHeight: 28)
    }
    .padding(.vertical, 6)
    .padding(.trailing, 7)
    .onAppear { focused = true }
  }

  @ViewBuilder private var field: some View {
    if secret {
      SecureField(prompt, text: $text)
    } else {
      TextField(prompt, text: $text, axis: .vertical)
        .lineLimit(1...8)
        // The field editor makes a new line for ⌥Return by itself.
        .onKeyPress(keys: [.return], phases: .down) { press in
          guard press.modifiers.contains(.shift),
            let editor = NSApp.currentEvent?.window?.firstResponder as? NSTextView
          else { return .ignored }
          editor.insertNewlineIgnoringFieldEditor(nil)
          return .handled
        }
    }
  }
}

extension View {
  /// The border around the field, and around a question over it.
  func messageFrame() -> some View {
    background(.background, in: .rect(cornerRadius: 16))
      .overlay { RoundedRectangle(cornerRadius: 16).strokeBorder(.primary.opacity(0.2)) }
  }

  /// The column of the chat and the talk: at most 680 pt, in the middle.
  func talkColumn() -> some View {
    frame(maxWidth: 680).frame(maxWidth: .infinity).padding(.horizontal, 32)
  }
}

/// ■ at the end of the field, as wide as ↑, so the text does not move. Esc
/// presses it wherever the focus is.
struct PauseButton: View {
  let action: () -> Void

  var body: some View {
    RoundButton(
      title: "Pause", symbol: "stop.fill", fill: AnyShapeStyle(.primary),
      ink: AnyShapeStyle(.background), action: action
    )
    .keyboardShortcut(.cancelAction)
  }
}

/// ↑ at the end of the field.
struct SendButton: View {
  let disabled: Bool
  let action: () -> Void

  var body: some View {
    RoundButton(
      title: "Send", symbol: "arrow.up",
      fill: disabled ? AnyShapeStyle(.primary.opacity(0.25)) : AnyShapeStyle(.tint), action: action
    )
    .disabled(disabled)
  }
}

struct RoundButton: View {
  let title: LocalizedStringKey
  let symbol: String
  let fill: AnyShapeStyle
  var ink = AnyShapeStyle(.white)
  let action: () -> Void

  var body: some View {
    Button(action: action) {
      Label(title, systemImage: symbol)
        .labelStyle(.iconOnly)
        .font(.system(size: 13, weight: .bold))
        .foregroundStyle(ink)
        .frame(width: 28, height: 28)
        .background(fill, in: .circle)
        .contentShape(.circle)
    }
    .buttonStyle(.plain)
    .help(title)
  }
}
