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
    // Before the first hunk of a file, a line is its header: index, ---
    // and +++ go, and a mode, a rename and the note of a binary file stay.
    // A line of a file with CRLF ends in "\r\n", one Character.
    var header = false
    for line in diff.split(
      omittingEmptySubsequences: false, whereSeparator: { $0 == "\n" || $0 == "\r\n" })
    where !line.isEmpty {
      if line.hasPrefix("diff --git ") {
        files.append(headerName(line.dropFirst("diff --git ".count)))
        lines.append(Line(kind: .file, text: files.last!))
        header = true
      } else if line.hasPrefix("@@") {
        lines.append(Line(kind: .hunk, text: String(line)))
        header = false
      } else if header {
        if line.hasPrefix("rename to "), let file = lines.lastIndex(where: { $0.kind == .file }) {
          let name = gitPath(line.dropFirst("rename to ".count))
          files[files.count - 1] = name
          lines[file] = Line(kind: .file, text: name)
        }
        if !["index ", "--- ", "+++ "].contains(where: line.hasPrefix) {
          lines.append(Line(kind: .note, text: String(line)))
        }
      } else {
        // By the first scalar: a combining mark after + joins it into one
        // Character.
        let text = String(line.unicodeScalars.dropFirst())
        switch line.unicodeScalars.first {
        case "+":
          added += 1
          lines.append(Line(kind: .added, text: text))
        case "-":
          removed += 1
          lines.append(Line(kind: .removed, text: text))
        case "\\": break  // "\\ No newline at end of file"
        default: lines.append(Line(kind: .context, text: text))
        }
      }
    }
  }

  /// The files of the diff from the folder of an item, as the list of
  /// files of an answer names them: the diff names them from the root.
  func files(in folder: String?) -> [String] {
    guard let folder, !folder.isEmpty else { return files }
    // By scalars: a name that starts with a combining mark joins it to the
    // / of the folder in one Character.
    let prefix = (folder.hasSuffix("/") ? folder : folder + "/").unicodeScalars
    return files.map {
      $0.unicodeScalars.starts(with: prefix)
        ? String($0.unicodeScalars.dropFirst(prefix.count)) : $0
    }
  }
}

/// "4 files · 7 lines added · 2 removed".
func summaryText(_ diff: DiffSummary) -> String {
  let files = diff.files.count == 1 ? "1 file" : "\(diff.files.count) files"
  let lines = diff.added == 1 ? "1 line" : "\(diff.added) lines"
  return "\(files) · \(lines) added · \(diff.removed) removed"
}

/// The name of the file of a header "diff --git a/name b/name": the b name,
/// which git quotes when it has other letters or special characters. A name
/// with " b/" in it shows twice, as a/name b/name; the name of a rename
/// comes again in its line "rename to".
private func headerName(_ rest: Substring) -> String {
  // b/ goes by its scalars: a name that starts with a combining mark joins
  // it to the / in one Character.
  if let (_, after) = quoted(rest), after.hasPrefix(" ") {
    return String(gitPath(after.dropFirst()).unicodeScalars.dropFirst(2))
  }
  let half = (rest.count - 5) / 2
  if half > 0, rest == "a/\(rest.dropFirst(2).prefix(half)) b/\(rest.dropFirst(2).prefix(half))" {
    return String(rest.dropFirst(2).prefix(half))
  }
  guard let b = rest.range(of: " b/", options: .backwards) ?? rest.range(of: " \"b/") else {
    return String(rest)
  }
  return String(gitPath(rest[rest.index(after: b.lowerBound)...]).unicodeScalars.dropFirst(2))
}

/// A path of git as a person reads it: a quoted one decoded, any other as
/// it is.
private func gitPath(_ text: Substring) -> String {
  quoted(text)?.0 ?? String(text)
}

/// A name that git quotes, "…" with the escapes of C and bytes in octal,
/// decoded, and the text after it; nil for a text that is not one.
private func quoted(_ text: Substring) -> (String, Substring)? {
  let utf8 = text.utf8
  guard utf8.first == UInt8(ascii: "\"") else { return nil }
  let escapes: [UInt8: UInt8] = [
    UInt8(ascii: "a"): 7, UInt8(ascii: "b"): 8, UInt8(ascii: "t"): 9, UInt8(ascii: "n"): 10,
    UInt8(ascii: "v"): 11, UInt8(ascii: "f"): 12, UInt8(ascii: "r"): 13,
  ]
  var bytes: [UInt8] = []
  var i = utf8.index(after: utf8.startIndex)
  while i < utf8.endIndex {
    var byte = utf8[i]
    if byte == UInt8(ascii: "\"") {
      return (String(decoding: bytes, as: UTF8.self), text[utf8.index(after: i)...])
    }
    if byte == UInt8(ascii: "\\") {
      i = utf8.index(after: i)
      guard i < utf8.endIndex else { return nil }
      byte = utf8[i]
      if (UInt8(ascii: "0")...UInt8(ascii: "3")).contains(byte) {
        // Three digits in octal: one byte.
        var value = 0
        for _ in 0..<3 {
          guard i < utf8.endIndex, (UInt8(ascii: "0")...UInt8(ascii: "7")).contains(utf8[i]) else {
            return nil
          }
          value = value * 8 + Int(utf8[i] - UInt8(ascii: "0"))
          i = utf8.index(after: i)
        }
        bytes.append(UInt8(value))
        continue
      }
      byte = escapes[byte] ?? byte
    }
    bytes.append(byte)
    i = utf8.index(after: i)
  }
  return nil
}
