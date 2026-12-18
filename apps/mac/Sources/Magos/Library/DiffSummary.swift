import Foundation

/// The files and the lines of a diff of git, and the counts of its added
/// and removed lines. A diff cut in the middle of a line keeps that part.
struct DiffSummary {
  struct Line: Equatable {
    enum Kind { case file, hunk, context, added, removed, note }
    let kind: Kind
    let text: String
  }

  private(set) var files: [String] = []
  private(set) var added = 0
  private(set) var removed = 0
  private(set) var lines: [Line] = []

  init(_ diff: String) {
    // Before the first hunk of a file, a line is its header: index, ---,
    // +++, a mode, or the note of a binary file.
    var header = false
    for line in diff.split(separator: "\n", omittingEmptySubsequences: false) where !line.isEmpty {
      if line.hasPrefix("diff --git ") {
        let file = line.range(of: " b/", options: .backwards).map { String(line[$0.upperBound...]) }
        files.append(file ?? String(line))
        lines.append(Line(kind: .file, text: files.last!))
        header = true
      } else if line.hasPrefix("@@") {
        lines.append(Line(kind: .hunk, text: String(line)))
        header = false
      } else if header {
        if line.hasPrefix("Binary files ") {
          lines.append(Line(kind: .note, text: String(line)))
        }
      } else if line.hasPrefix("+") {
        added += 1
        lines.append(Line(kind: .added, text: String(line.dropFirst())))
      } else if line.hasPrefix("-") {
        removed += 1
        lines.append(Line(kind: .removed, text: String(line.dropFirst())))
      } else if !line.hasPrefix("\\") {
        lines.append(Line(kind: .context, text: String(line.dropFirst())))
      }
    }
  }

  /// The files of the diff from the folder of an item, as the list of
  /// files of an answer names them: the diff names them from the root.
  func files(in folder: String?) -> [String] {
    guard let folder, !folder.isEmpty else { return files }
    let prefix = folder.hasSuffix("/") ? folder : folder + "/"
    return files.map { $0.hasPrefix(prefix) ? String($0.dropFirst(prefix.count)) : $0 }
  }
}

/// "4 files · 7 lines added · 2 removed".
func summaryText(_ diff: DiffSummary) -> String {
  let files = diff.files.count == 1 ? "1 file" : "\(diff.files.count) files"
  let lines = diff.added == 1 ? "1 line" : "\(diff.added) lines"
  return "\(files) · \(lines) added · \(diff.removed) removed"
}
