import Foundation
import MagosProtocol

/// A group of the block of the contents: its title, its rows, and how
/// many of them it shows before a click.
struct ContentsGroup: Equatable, Identifiable {
  enum Fold: Equatable {
    /// Each row, always: what runs is never hidden.
    case all
    /// This many rows, and the rest on "Show all".
    case first(Int)
    /// No row until "Show the files", then this many and "and N more".
    case closed(Int)
  }

  let title: String
  let rows: [ContentsRow]
  let fold: Fold
  var id: String { title }
}

/// A row of a group: a name, a tag after it, and a line under it, in a
/// monospaced font when it is a command.
struct ContentsRow: Equatable, Identifiable {
  let title: String
  var tag = ""
  var detail = ""
  var code = false
  var strong = true
  /// The Servo lists each entry once, with all its fields.
  var id: String { [title, tag, detail].joined(separator: "\u{0}") }
}

/// The groups of an answer, each only when it has entries: the hooks and
/// the servers, which run, then the skills, the commands and the agents,
/// then the files.
func contentsGroups(_ answer: Inspected) -> [ContentsGroup] {
  let runs = { (s: Server) in ContentsRow(title: s.name, detail: s.run, code: true) }
  let names = { (n: String) in ContentsRow(title: n) }
  let groups = [
    ContentsGroup(
      title: "Hooks",
      rows: (answer.hooks ?? []).map {
        ContentsRow(title: $0.event, tag: $0.type, detail: $0.run, code: true)
      }, fold: .all),
    ContentsGroup(title: "MCP servers", rows: (answer.servers ?? []).map(runs), fold: .all),
    ContentsGroup(title: "Language servers", rows: (answer.lsp ?? []).map(runs), fold: .all),
    ContentsGroup(
      title: "Skills",
      rows: (answer.skills ?? []).map { ContentsRow(title: $0.name, detail: $0.description) },
      fold: .first(4)),
    ContentsGroup(title: "Commands", rows: (answer.commands ?? []).map(names), fold: .first(4)),
    ContentsGroup(title: "Agents", rows: (answer.agents ?? []).map(names), fold: .first(4)),
    ContentsGroup(title: "Files", rows: (answer.files ?? []).map(fileRow), fold: .closed(8)),
  ]
  return groups.filter { !$0.rows.isEmpty }
}

/// "Plugin · 7.0.2 · the release v7.0.2, commit 4b1d8f2": the kind, the
/// version of the manifest when it has one, and the release or the commit,
/// with links to their pages.
func contentsLine(_ answer: Inspected, pages: VersionPages? = nil) -> AttributedString {
  var line = AttributedString(kindLabel(answer.kind) + " · ")
  if let version = answer.version, !version.isEmpty {
    line += AttributedString(version + " · ")
  }
  return line + releaseText(ref: answer.ref, commit: answer.commit ?? "", pages: pages)
}

/// "plugin.json also has author and license: Magos does not read them.",
/// or nil when the manifest has no other key.
func otherLine(_ answer: Inspected) -> String? {
  guard let other = answer.other, let last = other.last else { return nil }
  // As the texts of the app: no comma before "and".
  let keys = other.count == 1 ? last : other.dropLast().joined(separator: ", ") + " and " + last
  return "plugin.json also has \(keys): Magos does not read " + (other.count == 1 ? "it." : "them.")
}

private func fileRow(_ file: ExtensionFile) -> ContentsRow {
  var tag = file.size.formatted(.byteCount(style: .file).locale(.app()))
  if file.executable {
    tag += " · program"
  }
  if let link = file.link {
    tag += " · link to \(link)"
  }
  return ContentsRow(title: file.path, tag: tag, strong: false)
}
