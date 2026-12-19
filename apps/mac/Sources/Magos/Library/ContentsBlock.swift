import AppKit
import MagosProtocol
import SwiftUI

/// What is inside a skill or a plugin, as an inspection read it: the head
/// with the version and the links of its pages, what runs on the Mac, the
/// groups, and the keys of the manifest that Magos does not read. The
/// sheets of an add, of an update and of Show Contents show it.
struct ContentsBlock: View {
  let answer: Inspected
  let source: String
  let folder: String?
  let connectors: [Connector]

  var body: some View {
    VStack(alignment: .leading, spacing: 16) {
      ContentsHead(
        answer: answer, source: GitSource(source)?.line(folder: folder) ?? source,
        pages: versionPages(of: source, in: connectors))
      let runs = runsSummary(answer)
      if !runs.isEmpty {
        RunsNote(title: "Runs on your Mac, in each session", lines: runs)
      }
      ForEach(contentsGroups(answer)) { group in
        ContentsGroupView(group: group, cut: group.title == "Files" && answer.filesCut == true)
      }
      if let other = otherLine(answer) {
        Text(other).contentFont(.subheadline).foregroundStyle(.secondary).padding(.horizontal, 10)
      }
    }
    .frame(maxWidth: .infinity, alignment: .leading)
    // A command of a hook or a server can be copied, to read it elsewhere.
    .textSelection(.enabled)
  }
}

/// The note on the orange tint of what runs on the Mac: "Runs on your Mac,
/// in each session" in the block, and "Changes in what runs" in an update.
struct RunsNote: View {
  let title: String
  let lines: [String]

  var body: some View {
    HStack(alignment: .top, spacing: 10) {
      Image(systemName: "apple.terminal").foregroundStyle(runsInk).accessibilityHidden(true)
      VStack(alignment: .leading, spacing: 2) {
        Text(title).contentFont(weight: .semibold)
        ForEach(lines, id: \.self) { Text($0).contentFont(.callout) }
      }
    }
    .padding(.vertical, 10)
    .padding(.horizontal, 12)
    .frame(maxWidth: .infinity, alignment: .leading)
    .background(.orange.opacity(0.13), in: .rect(cornerRadius: 10))
  }
}

/// The ink of the icon of what runs: dark on the light tint, the system
/// orange in the dark.
private let runsInk = Color(
  nsColor: NSColor(name: nil) {
    $0.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua
      ? .systemOrange : NSColor(srgbRed: 0.478, green: 0.255, blue: 0, alpha: 1)
  })

/// The icon, the name, the kind and the version, the description and the
/// source.
private struct ContentsHead: View {
  let answer: Inspected
  let source: String
  let pages: VersionPages?

  var body: some View {
    HStack(alignment: .top, spacing: 12) {
      Image(systemName: answer.kind == "skill" ? "doc.text" : "puzzlepiece.extension")
        .font(.system(size: 20))
        .frame(width: 40, height: 40)
        .background(.background, in: .rect(cornerRadius: 9))
        .overlay(RoundedRectangle(cornerRadius: 9).strokeBorder(.separator, lineWidth: 0.5))
        .shadow(color: .black.opacity(0.06), radius: 1, y: 1)
        .accessibilityHidden(true)
      VStack(alignment: .leading, spacing: 2) {
        Text(answer.name ?? "").contentFont(.title3, weight: .semibold)
        Text(contentsLine(answer, pages: pages)).contentFont(.callout).foregroundStyle(.secondary)
        if let description = answer.description, !description.isEmpty {
          Text(description).contentFont(.callout).padding(.top, 4)
        }
        Text(source).contentFont(.subheadline).foregroundStyle(.secondary).padding(.top, 2)
      }
    }
  }
}

/// A group with its count and its rows, folded as its kind says.
private struct ContentsGroupView: View {
  let group: ContentsGroup
  /// The Servo listed only the first files.
  let cut: Bool
  @State private var open = false

  var body: some View {
    VStack(alignment: .leading, spacing: 6) {
      HStack(alignment: .firstTextBaseline, spacing: 6) {
        Text(group.title).contentFont(weight: .semibold).accessibilityAddTraits(.isHeader)
        Text("\(group.rows.count)").contentFont(.callout).foregroundStyle(.secondary)
        Spacer()
        if let toggle {
          Button(toggle) { open.toggle() }.buttonStyle(.link).font(.callout)
        }
      }
      .padding(.horizontal, 10)
      if cut {
        Text("Magos lists only the first \(group.rows.count) files of this folder.")
          .contentFont(.subheadline).foregroundStyle(.secondary).padding(.horizontal, 10)
      }
      if case .closed = group.fold, !open {
      } else {
        box
      }
    }
  }

  /// "Show all 15" and "Show fewer", or "Show the files" and "Hide".
  private var toggle: String? {
    switch group.fold {
    case .all: nil
    case .first(let n):
      group.rows.count > n ? (open ? "Show fewer" : "Show all \(group.rows.count)") : nil
    case .closed: open ? "Hide" : "Show the \(group.title.lowercased())"
    }
  }

  private var box: some View {
    let shown: ArraySlice<ContentsRow>
    var more = 0
    switch group.fold {
    case .all: shown = group.rows[...]
    case .first(let n): shown = open ? group.rows[...] : group.rows.prefix(n)
    case .closed(let n):
      shown = group.rows.prefix(n)
      more = group.rows.count - shown.count
    }
    return VStack(spacing: 0) {
      ForEach(shown) { row in
        if row.id != shown.first?.id {
          Divider()
        }
        ContentsRowView(row: row)
      }
      if more > 0 {
        Divider()
        Text("and \(more) more").foregroundStyle(.secondary)
          .padding(.vertical, 7).padding(.horizontal, 10)
          .frame(maxWidth: .infinity, alignment: .leading)
      }
    }
    .background(.primary.opacity(0.035), in: .rect(cornerRadius: 10))
    .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(.primary.opacity(0.1), lineWidth: 0.5))
  }
}

/// A row: its name and tag, and the line under it. A command wraps, so it
/// is read whole before the "yes".
private struct ContentsRowView: View {
  let row: ContentsRow

  var body: some View {
    VStack(alignment: .leading, spacing: 2) {
      HStack(alignment: .firstTextBaseline, spacing: 8) {
        Text(row.title).contentFont(weight: row.strong ? .semibold : .regular).lineLimit(1)
        if !row.tag.isEmpty {
          Text(row.tag).contentFont(.subheadline).foregroundStyle(.secondary).lineLimit(1)
        }
      }
      if !row.detail.isEmpty {
        if row.code {
          Text(row.detail).contentFont(.subheadline, monospaced: true)
        } else {
          Text(row.detail).contentFont(.subheadline).foregroundStyle(.secondary).lineLimit(1)
        }
      }
    }
    .padding(.vertical, 7)
    .padding(.horizontal, 10)
    .frame(maxWidth: .infinity, alignment: .leading)
  }
}
