import Foundation

/// A task: the sessions that share one id of a task, each one a step. The core
/// keeps no list of tasks, so each app makes it from the sessions.
public struct TaskSummary: Identifiable, Equatable, Sendable {
  /// The id of the first session.
  public let id: UUID
  /// The steps in the order of their start, at least one. The first gives the
  /// title, the place and the repository of the task.
  public let steps: [Session]

  /// The state of the task, by the first rule that holds. A paused step says
  /// nothing while another one runs, as when a message woke that one.
  public var state: TaskState {
    if isPaused, steps.allSatisfy({ hasEnded($0.status) || $0.paused == true }) {
      return .paused
    }
    let last = steps[steps.count - 1]
    if steps.contains(where: { $0.waits && !$0.questions.isEmpty }) {
      return .status(.waiting)
    }
    if steps.contains(where: \.works) {
      return .status(.working)
    }
    if last.status == .failed || last.status == .lost {
      return .status(last.status)
    }
    return .status(steps.contains(where: \.waits) ? .waiting : last.status)
  }

  /// True while a step has not ended or the task is paused.
  public var isOpen: Bool {
    isPaused || steps.contains { !hasEnded($0.status) }
  }

  /// When the last of the steps ended, in Unix ms; nil while the task is open.
  public var endedAt: Int? {
    isOpen ? nil : steps.compactMap(\.endedAt).max()
  }

  /// True when the core can pause the task. A session of an older build names
  /// no task, and the core refuses its pause.
  public var canPause: Bool { isOpen && state != .paused && steps[0].task != nil }

  /// True when a paused task can go on. A message can wake a step of it: then
  /// the task can also be paused again.
  public var canContinue: Bool { isPaused && steps[0].task != nil }

  private var isPaused: Bool { steps[0].taskPaused == true }
}

/// The state of a task: paused by the person, or the status that its steps
/// give.
public enum TaskState: Equatable, Sendable {
  case paused
  case status(Status)
}

/// The tasks of the sessions, the newest first.
public func taskSummaries(_ sessions: [Session]) -> [TaskSummary] {
  Dictionary(grouping: sessions, by: \.taskID)
    .map { id, steps in
      // The clock of the core can go back between two steps: the first one is
      // the one with the id of the task.
      TaskSummary(
        id: id,
        steps: steps.sorted {
          ($0.id == id ? 0 : 1, $0.startedAt) < ($1.id == id ? 0 : 1, $1.startedAt)
        })
    }
    .sorted { $0.steps[0].startedAt > $1.steps[0].startedAt }
}

public func hasEnded(_ status: Status) -> Bool {
  [.done, .failed, .cancelled, .lost].contains(status)
}

extension Session {
  /// The id of the task of the session. A session of an older build names
  /// none, and is a task of one step.
  public var taskID: UUID { task ?? id }

  /// True while the session waits for the person. A paused one does not.
  public var waits: Bool { status == .waiting && paused != true }

  /// True while the harness of the session runs a turn or starts.
  public var works: Bool { (status == .working || status == .starting) && paused != true }
}
