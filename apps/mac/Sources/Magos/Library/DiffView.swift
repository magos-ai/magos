import SwiftUI

/// The lines of a diff, monospaced: the head of each file in bold on grey,
/// each hunk head, the added lines on green and the removed on red, each
/// with its mark. A line wraps, so nothing of a change hides; the rows load
/// as they scroll in, as a diff may hold thousands of lines.
struct DiffView: View {
  let lines: [DiffSummary.Line]

  var body: some View {
    // The lines of an answer never change: a position is a line.
    LazyVStack(alignment: .leading, spacing: 0) {
      ForEach(lines.indices, id: \.self) { i in
        DiffLine(line: lines[i], first: i == 0)
      }
    }
    .font(.system(size: 11, design: .monospaced))
    .textSelection(.enabled)
    .clipShape(.rect(cornerRadius: 8))
    .overlay(RoundedRectangle(cornerRadius: 8).strokeBorder(.primary.opacity(0.14), lineWidth: 0.5))
  }
}

private struct DiffLine: View {
  let line: DiffSummary.Line
  let first: Bool

  var body: some View {
    let look = Self.look(line.kind)
    Text(look.mark + line.text)
      .fontWeight(line.kind == .file ? .semibold : .regular)
      .foregroundStyle(look.ink)
      .fixedSize(horizontal: false, vertical: true)
      .padding(.horizontal, 10)
      .padding(.vertical, line.kind == .file ? 5 : 1)
      .frame(maxWidth: .infinity, alignment: .leading)
      .background(look.fill)
      .overlay(alignment: .top) {
        if line.kind == .file && !first {
          Divider()
        }
      }
  }

  private static func look(_ kind: DiffSummary.Line.Kind) -> (mark: String, ink: Color, fill: Color)
  {
    switch kind {
    case .file: ("", .primary, .primary.opacity(0.05))
    case .hunk: ("", .secondary, .blue.opacity(0.07))
    case .context: (" ", .primary.opacity(0.8), .clear)
    case .added: ("+", .primary, .green.opacity(0.14))
    case .removed: ("-", .primary, .red.opacity(0.12))
    case .note: ("", .secondary, .clear)
    }
  }
}
