import Foundation
import Markdown
import Testing

@testable import Magos

/// The parts of a document that reach the network or another app by
/// themselves, or open more than a web page on a click.
private func forbidden(_ markup: any Markup) -> [String] {
  let own: [String] =
    switch markup {
    case let html as HTMLBlock: [html.rawHTML]
    case let html as InlineHTML: [html.rawHTML]
    case let image as Markdown.Image: [image.source ?? "an image"]
    case let link as Markdown.Link:
      link.destination.map { isWeb(URL(string: $0)) ? [] : [$0] } ?? []
    default: []
    }
  return own + markup.children.flatMap(forbidden)
}

/// The text that the person reads in a document.
private func words(_ markup: any Markup) -> String {
  if let text = markup as? Markdown.Text { return text.string }
  if let code = markup as? InlineCode { return code.code }
  if let code = markup as? CodeBlock { return code.code }
  return markup.children.map(words).joined()
}

/// The text of an agent can hold what a stranger chose, at any depth.
@Test(arguments: [
  "<script>fetch('https://x.example')</script>",
  "a <img src=\"https://x.example/p.png\"> b",
  "![alt](https://x.example/p.png)",
  "[a ![alt](https://x.example/p.png) b](https://ok.example)",
  "[a <img src=\"https://x.example/p.png\"> b](https://ok.example)",
  "[open](file:///etc/passwd)",
  "[open](javascript:alert(1))",
  "[open](things:///add)",
  "<things:///add>",
  "[open](docs/plan.md)",
  "[open][r]\n\n[r]: file:///etc/passwd",
])
func nothingOfAStrangerRuns(_ hostile: String) {
  #expect(forbidden(Document(parsing: hostile)) != [], "the case holds nothing to refuse")
  let line = hostile.replacingOccurrences(of: "\n", with: " ")
  let table = "| a |\n| --- |\n| \(line) |"
  for text in [hostile, "> \(hostile)", "- \(hostile)", table] {
    #expect(forbidden(cleaned(text)) == [], "\(text)")
  }
}

@Test func htmlShowsAsCode() {
  let block = cleaned("<b>x</b>\n\n<div>\ny\n</div>")
  #expect(words(block).contains("<div>\ny\n</div>"))
  #expect(block.children.contains { $0 is CodeBlock })
  let line = cleaned("a <i>b</i>").child(at: 0)
  #expect(line?.children.compactMap { ($0 as? InlineCode)?.code } == ["<i>", "</i>"])
  #expect(line.map(words) == "a <i>b</i>")
}

@Test func aPictureGivesItsWords() {
  #expect(words(cleaned("![A chart](https://x.example/p.png)")) == "A chart")
  #expect(words(cleaned("a ![](https://x.example/p.png) b")) == "a  b")
}

@Test func aRefusedLinkKeepsItsText() {
  let line = cleaned("[**open** it](file:///x)")
  #expect(words(line) == "open it")
  #expect(line.format().contains("**open**"))
}

@Test func theRestStays() {
  let text = """
    # Title

    1. one
    2. two

    | a | b |
    | --- | --- |
    | 1 | `x` |

    ```swift
    let a = 1
    ```

    [a](https://ok.example) and [b](HTTP://ok.example)
    """
  #expect(cleaned(text).format() == Document(parsing: text).format())
}

@Test func onlyWebAddressesAreWeb() {
  #expect(isWeb(URL(string: "https://a.example")))
  #expect(isWeb(URL(string: "HTTP://a.example")))
  #expect(!isWeb(URL(string: "file:///etc/passwd")))
  #expect(!isWeb(URL(string: "docs/plan.md")))
  #expect(!isWeb(nil))
}
