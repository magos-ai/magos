import AppKit
import Markdown
import MarkdownView
import SwiftUI

/// One text of an agent, drawn from its Markdown. The renderer gets only the
/// cleaned document: the reader parses an empty text, as the library has no
/// other way to make a result, and the document takes its place.
struct MarkdownBody: View {
  let text: String
  @AppStorage(TextSize.key) private var size = TextSize.normal

  init(_ text: String) {
    self.text = text
  }

  var body: some View {
    let document = cleaned(text)
    MarkdownReader("") { empty in
      MarkdownText(replacing(empty, with: document))
    }
    // In the accent color, code would look as a link.
    .tint(.primary, for: .inlineCodeBlock)
    .tint(.secondary, for: .blockQuote)
    .markdownFontGroup(TalkFonts(factor: TextSize.factor(of: size)))
  }

  private func replacing(
    _ result: MarkdownParseResult, with document: Markdown.Document
  ) -> MarkdownParseResult {
    var result = result
    result.document = document
    return result
  }
}

/// The fonts of a text of an agent, at the text size of the content.
private struct TalkFonts: MarkdownFontGroup {
  let factor: Double

  private func font(_ style: NSFont.TextStyle) -> NSFont {
    let font = NSFont.preferredFont(forTextStyle: style)
    return font.withSize(font.pointSize * factor)
  }

  var body: any CustomCTFontConvertible { font(.body) }
  var h1: any CustomCTFontConvertible { font(.title2) }
  var h2: any CustomCTFontConvertible { font(.title3) }
  var h3: any CustomCTFontConvertible { font(.headline) }
  var h4: any CustomCTFontConvertible { font(.headline) }
  var h5: any CustomCTFontConvertible { font(.headline) }
  var h6: any CustomCTFontConvertible { font(.headline) }
  var blockQuote: any CustomCTFontConvertible { font(.body) }
  var tableHeader: any CustomCTFontConvertible { font(.headline) }
  var tableBody: any CustomCTFontConvertible { font(.body) }
  var codeBlock: any CustomCTFontConvertible {
    NSFont.monospacedSystemFont(ofSize: font(.subheadline).pointSize, weight: .regular)
  }
}
