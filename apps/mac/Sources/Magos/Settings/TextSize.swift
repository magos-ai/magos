import AppKit
import SwiftUI

/// The size of the text of the content, as in Messages and Mail: the size of
/// body text in pt, one of five steps; 26 is 200% of 13. On macOS 27
/// `dynamicTypeSize` does not change the size of text, so the size is the
/// app's own. It is kept local to the Mac (#77).
enum TextSize {
  static let key = "textSize"
  static let steps: [Double] = [13, 15, 18, 22, 26]
  static let normal = steps[0]

  /// The factor over 13 of a stored size; a size that is no step is 13.
  static func factor(of size: Double) -> Double {
    (steps.contains(size) ? size : normal) / normal
  }

  /// The font of `style` at its size of macOS times the text size over 13.
  static func font(_ style: NSFont.TextStyle, at size: Double) -> NSFont {
    let base = NSFont.preferredFont(forTextStyle: style)
    return base.withSize(base.pointSize * factor(of: size))
  }

  /// The step `offset` steps away from `size`, nil past an end. A size that
  /// is no step counts as 13.
  static func step(from size: Double, by offset: Int) -> Double? {
    let index = (steps.firstIndex(of: size) ?? 0) + offset
    return steps.indices.contains(index) ? steps[index] : nil
  }

  /// Whether a key press is ⌘=, which makes the text bigger too. Caps Lock
  /// and the keypad's "=" add flags of their own.
  static func isBiggerKey(_ event: NSEvent) -> Bool {
    event.modifierFlags.intersection([.command, .option, .control, .shift]) == .command
      && event.charactersIgnoringModifiers == "="
  }
}

extension View {
  /// The one modifier of the text of the content: the font of `style`, at
  /// its size of macOS times the text size over 13, with its weight, and
  /// fixed-width for code. A chrome view, a control or a picture does not
  /// use it.
  func contentFont(
    _ style: NSFont.TextStyle = .body, weight: Font.Weight? = nil, monospaced: Bool = false
  ) -> some View {
    modifier(ContentFont(style: style, weight: weight, monospaced: monospaced))
  }
}

private struct ContentFont: ViewModifier {
  let style: NSFont.TextStyle
  let weight: Font.Weight?
  let monospaced: Bool
  @AppStorage(TextSize.key) private var size = TextSize.normal

  func body(content: Content) -> some View {
    let sized = Font(TextSize.font(style, at: size) as CTFont)
    let font = monospaced ? sized.monospaced() : sized
    content.font(weight.map(font.weight) ?? font)
  }
}

extension NSColor {
  /// The grey of a secondary line of the content, as the line under the
  /// title of a row, a hint or a note: #646464 in Light and #9e9e9e in
  /// Dark, darker than `secondaryLabelColor` (#149). With Increase
  /// Contrast on, it is `secondaryLabelColor`, which macOS makes stronger.
  static var contentSecondary: NSColor {
    NSColor(name: nil) { appearance in
      let grey: CGFloat
      switch appearance.bestMatch(from: [
        .aqua, .darkAqua, .accessibilityHighContrastAqua, .accessibilityHighContrastDarkAqua,
      ]) {
      case .accessibilityHighContrastAqua?, .accessibilityHighContrastDarkAqua?:
        return .secondaryLabelColor
      case .darkAqua?: grey = 0x9e
      default: grey = 0x64
      }
      return NSColor(srgbRed: grey / 255, green: grey / 255, blue: grey / 255, alpha: 1)
    }
  }
}

extension ShapeStyle where Self == Color {
  static var contentSecondary: Color { Color(nsColor: .contentSecondary) }
}

/// View › Make Text Bigger (⌘+), Make Text Smaller (⌘−) and Make Text Normal
/// Size (⌘0), the words of Messages. A command that cannot run is dimmed.
struct TextSizeCommands: Commands {
  @AppStorage(TextSize.key) private var size = TextSize.normal

  var body: some Commands {
    CommandGroup(after: .toolbar) {
      let bigger = TextSize.step(from: size, by: 1)
      let smaller = TextSize.step(from: size, by: -1)
      Divider()
      // AppKit matches "+" only with Shift on a US keyboard: AppDelegate
      // takes ⌘= too.
      Button("Make Text Bigger") { if let bigger { size = bigger } }
        .keyboardShortcut("+")
        .disabled(bigger == nil)
      Button("Make Text Smaller") { if let smaller { size = smaller } }
        .keyboardShortcut("-")
        .disabled(smaller == nil)
      Button("Make Text Normal Size") { size = TextSize.normal }
        .keyboardShortcut("0")
        .disabled(size == TextSize.normal)
    }
  }
}
