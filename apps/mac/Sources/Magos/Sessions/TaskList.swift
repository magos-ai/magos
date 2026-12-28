import Foundation
import MagosProtocol

/// The tasks of an agent as its panel and its list page show them.
struct TaskList: Equatable {
  /// First those that wait for the person, then the failed ones, those that
  /// work or ask for nothing, and the paused ones, and in each group the
  /// newest first.
  let open: [TaskSummary]
  /// The tasks that ended in the days of the setting, the last one that ended
  /// first.
  let finished: [TaskSummary]

  /// `tasks` come newest first. With `keepDays` 0, each task that ended is in
  /// `finished`. `quiet` has the tasks that wait and ask for nothing.
  init(_ tasks: [TaskSummary], keepDays: Int, now: Date, quiet: Set<UUID> = []) {
    let open = tasks.filter(\.isOpen)
    self.open = (0...3).flatMap { rank in open.filter { Self.rank($0, quiet) == rank } }
    let ended = tasks.filter { !$0.isOpen }
      .sorted { ($0.endedAt ?? 0) > ($1.endedAt ?? 0) }
    let from = Int(now.timeIntervalSince1970 * 1000) - keepDays * 86_400_000
    finished = Array(ended.prefix { keepDays == 0 || ($0.endedAt ?? 0) >= from })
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

  /// The tasks that `named` finds, in groups for the list page: the open ones,
  /// then the closed ones by the month of their end.
  func sections(_ text: String, closed: Bool) -> [TaskSection] {
    var sections: [TaskSection] = []
    for task in named(text, closed: closed) {
      let title =
        task.endedAt.map {
          Date(ms: $0).formatted(.dateTime.month(.wide).year().locale(.app()))
        } ?? "Open"
      if sections.last?.title == title {
        sections[sections.count - 1].tasks.append(task)
      } else {
        sections.append(TaskSection(title: title, tasks: [task]))
      }
    }
    return sections
  }

  private static func rank(_ task: TaskSummary, _ quiet: Set<UUID>) -> Int {
    switch task.state {
    case .status(.waiting): quiet.contains(task.id) ? 2 : 0
    case .status(.failed), .status(.lost): 1
    case .status: 2
    case .paused: 3
    }
  }
}

/// A group of tasks under one header of the list page.
struct TaskSection: Identifiable, Equatable {
  let title: String
  var tasks: [TaskSummary]
  var id: String { title }
}
