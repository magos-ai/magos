import Foundation
import Markdown

/// The document of a text of an agent, with nothing in it that acts by itself:
/// HTML is code, a picture is its words, and a link that is no web address is
/// its text. The text can hold what a stranger wrote, and the renderer runs
/// HTML in a web view and loads pictures (ADR 0021).
func cleaned(_ text: String) -> Document {
  var cleaner = MarkdownCleaner()
  return cleaner.visit(Document(parsing: text)) as? Document ?? Document()
}

/// True for an address that the browser opens.
func isWeb(_ url: URL?) -> Bool {
  ["http", "https"].contains(url?.scheme?.lowercased())
}

private struct MarkdownCleaner: MarkupRewriter {
  func visitHTMLBlock(_ html: HTMLBlock) -> (any Markup)? {
    CodeBlock(language: "html", html.rawHTML)
  }

  func visitInlineHTML(_ html: InlineHTML) -> (any Markup)? {
    InlineCode(html.rawHTML)
  }

  func visitImage(_ image: Image) -> (any Markup)? {
    image.plainText.isEmpty ? nil : Text(image.plainText)
  }

  /// The renderer draws only the text of a link with no destination.
  mutating func visitLink(_ link: Link) -> (any Markup)? {
    guard var link = defaultVisit(link) as? Link else { return nil }
    if !isWeb(link.destination.flatMap(URL.init(string:))) {
      link.destination = nil
    }
    return link
  }
}
