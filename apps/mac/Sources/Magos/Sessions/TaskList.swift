import Foundation
import MagosProtocol

/// The tasks of an agent as its panel shows them.
struct TaskList: Equatable {
  /// First those that wait for the person, then the failed ones, those that
  /// work and the paused ones, and in each group the newest first.
  let open: [TaskSummary]
  /// The tasks that ended in the days of the setting, the last one that ended
  /// first.
  let finished: [TaskSummary]
  /// The tasks that ended before that, in the same order.
  let older: [TaskSummary]

  /// `tasks` come newest first. With `keepDays` 0, no task is older.
  init(_ tasks: [TaskSummary], keepDays: Int, now: Date) {
    let open = tasks.filter(\.isOpen)
    self.open = (0...3).flatMap { rank in open.filter { Self.rank($0.state) == rank } }
    let ended = tasks.filter { !$0.isOpen }
      .sorted { ($0.endedAt ?? 0) > ($1.endedAt ?? 0) }
    let from = Int(now.timeIntervalSince1970 * 1000) - keepDays * 86_400_000
    let kept = ended.prefix { keepDays == 0 || ($0.endedAt ?? 0) >= from }
    finished = Array(kept)
    older = Array(ended.dropFirst(kept.count))
  }

  /// The open tasks and then the finished ones, or with `closed` only those,
  /// whose name on the row has `text`, in any case and with or without
  /// accents. A blank text finds all.
  func named(_ text: String, closed: Bool) -> [TaskSummary] {
    let tasks = closed ? finished : open + finished
    let text = text.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !text.isEmpty else { return tasks }
    return tasks.filter { displayTitle($0.steps[0]).localizedStandardContains(text) }
  }

  private static func rank(_ state: TaskState) -> Int {
    switch state {
    case .status(.waiting): 0
    case .status(.failed), .status(.lost): 1
    case .status: 2
    case .paused: 3
    }
  }
}
