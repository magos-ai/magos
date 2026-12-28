import Foundation
import MagosProtocol

/// Which replies the person has seen. For each task whose page showed a reply,
/// the defaults keep a mark: the number of the last entry of the log at that
/// time. A turn that ended after it is a new reply.
struct SeenReplies {
  private static let key = "seenReplies"

  private let defaults: UserDefaults
  private(set) var marks: [UUID: Int]
  /// The last reply of a task after its mark, while the app runs.
  private var replies: [UUID: Int] = [:]

  init(defaults: UserDefaults) {
    self.defaults = defaults
    let stored = defaults.object(forKey: Self.key) as? [String: Int] ?? [:]
    marks = stored.reduce(into: [:]) { marks, item in
      if let id = UUID(uuidString: item.key) { marks[id] = item.value }
    }
  }

  mutating func see(_ task: UUID, at seq: Int) {
    marks[task] = seq
    store()
  }

  mutating func reply(_ task: UUID, at seq: Int) {
    replies[task] = max(seq, replies[task] ?? 0)
  }

  /// Drops each other task.
  mutating func keep(only tasks: Set<UUID>) {
    replies = replies.filter { tasks.contains($0.key) }
    guard marks.contains(where: { !tasks.contains($0.key) }) else { return }
    marks = marks.filter { tasks.contains($0.key) }
    store()
  }

  /// True for a task with a mark and no reply after it.
  func holds(_ task: UUID) -> Bool {
    marks[task].map { $0 >= replies[task] ?? 0 } ?? false
  }

  private func store() {
    defaults.set(
      Dictionary(uniqueKeysWithValues: marks.map { ($0.key.uuidString, $0.value) }),
      forKey: Self.key)
  }
}

extension TaskSummary {
  /// True when the agent ended its turn with no question: it waits for a
  /// message, or for the person to finish the task.
  var replied: Bool {
    state == .status(.waiting) && !steps.contains { $0.waits && !$0.questions.isEmpty }
  }
}
