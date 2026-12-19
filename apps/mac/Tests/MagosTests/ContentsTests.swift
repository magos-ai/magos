import Foundation
import MagosProtocol
import Testing

@testable import Magos

private let sha = "4b1d8f2" + String(repeating: "0", count: 33)

private func skill(_ name: String) -> Skill {
  Skill(name: name, description: "Use it for \(name).", tools: nil)
}

private func file(_ path: String, executable: Bool = false, link: String? = nil) -> ExtensionFile {
  ExtensionFile(path: path, size: 1400, executable: executable, link: link)
}

/// The groups, the rows and the lines of the block of the contents.
struct ContentsTests {
  /// A group comes only with entries, in the order of the canvas: what runs
  /// first, then what the agents read, then the files.
  @Test func groupsComeOnlyWithEntries() {
    var answer = Inspected.answer(
      hooks: [Hook(event: "SessionStart", type: "command", run: "bash a.sh")],
      lsp: [Server(name: "go", run: "gopls")], files: [file("a.sh")])
    answer.skills = [skill("b")]
    answer.commands = []
    answer.agents = ["reviewer"]
    #expect(
      contentsGroups(answer).map(\.title) == [
        "Hooks", "Language servers", "Skills", "Agents", "Files",
      ])
    #expect(contentsGroups(.answer()).isEmpty)
  }

  /// A hook names its event, its type and its command, in a monospaced
  /// font; a server its name and its command.
  @Test func hooksAndServersShowWhatRuns() {
    let groups = contentsGroups(
      .answer(
        hooks: [Hook(event: "PreToolUse", type: "command", run: "bash rules.sh")],
        servers: [Server(name: "docs", run: "npx docs-server")]))
    #expect(
      groups.first?.rows == [
        ContentsRow(title: "PreToolUse", tag: "command", detail: "bash rules.sh", code: true)
      ])
    #expect(groups.first?.fold == .all)
    #expect(
      groups.last?.rows == [ContentsRow(title: "docs", detail: "npx docs-server", code: true)])
  }

  /// Skills, commands and agents show four, and the rest on a click; the
  /// files are closed, and show eight.
  @Test func longGroupsFold() {
    var answer = Inspected.answer(files: (1...10).map { file("f\($0)") })
    answer.skills = (1...15).map { skill("s\($0)") }
    let groups = contentsGroups(answer)
    #expect(groups.map(\.fold) == [.first(4), .closed(8)])
    #expect(groups[0].rows[0] == ContentsRow(title: "s1", detail: "Use it for s1."))
    #expect(groups[1].rows.count == 10)
  }

  /// A file has its size, and says when it can run or is a link; its name
  /// is not bold.
  @Test func aFileSaysWhenItRunsOrLinks() {
    let rows = contentsGroups(
      .answer(files: [
        file("run.sh", executable: true), file("doc", link: "../README.md"), file("a.md"),
      ])
    ).first?.rows
    #expect(rows?[0].tag.hasSuffix(" · program") == true)
    #expect(rows?[1].tag.hasSuffix(" · link to ../README.md") == true)
    #expect(rows?[2].tag.contains("·") == false)
    #expect(rows?[2].strong == false)
  }

  /// "Plugin · 7.0.2 · the release v7.0.2, commit 4b1d8f2", or with no
  /// version of the manifest "Skill · commit 4b1d8f2 of main".
  @Test func theHeadLineNamesTheKindTheVersionAndTheRelease() {
    var answer = Inspected.answer(commit: sha, ref: "refs/tags/v7.0.2")
    answer.version = "7.0.2"
    #expect(
      String(contentsLine(answer).characters)
        == "Plugin · 7.0.2 · the release v7.0.2, commit 4b1d8f2")
    let skill = Inspected.answer(commit: sha, kind: "skill", ref: "refs/heads/main")
    #expect(String(contentsLine(skill).characters) == "Skill · commit 4b1d8f2 of main")
  }

  /// The keys of plugin.json that Magos does not read, or no line.
  @Test func theOtherLineNamesTheKeysMagosDoesNotRead() {
    var answer = Inspected.answer()
    #expect(otherLine(answer) == nil)
    answer.other = ["license"]
    #expect(otherLine(answer) == "plugin.json also has license: Magos does not read it.")
    answer.other = ["author", "license"]
    #expect(
      otherLine(answer) == "plugin.json also has author and license: Magos does not read them.")
    answer.other = ["author", "homepage", "license"]
    #expect(
      otherLine(answer)
        == "plugin.json also has author, homepage and license: Magos does not read them.")
  }
}
