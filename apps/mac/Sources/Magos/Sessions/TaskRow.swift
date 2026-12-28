import MagosProtocol
import SwiftUI

/// A task of the inspector: its title, and under it its state words, so a
/// long title is not cut for them. "Waiting for you" is in the accent
/// colour, which marks the person's move.
struct TaskRow: View {
  let task: TaskSummary
  /// The words of its state.
  let title: String

  var body: some View {
    VStack(alignment: .leading, spacing: 1) {
      Text(displayTitle(task.steps[0]))
        .lineLimit(1)
      Text(title)
        .font(.system(size: 11))
        .lineLimit(1)
        .foregroundStyle(
          task.state == .status(.waiting) ? AnyShapeStyle(.tint) : AnyShapeStyle(.secondary))
    }
  }
}
