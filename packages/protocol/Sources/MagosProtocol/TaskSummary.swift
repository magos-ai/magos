import Foundation

/// A task: the sessions that share one id of a task, its agent and the steps
/// that the agent started. The core keeps no list of tasks, so each app makes it
/// from the sessions.
public struct TaskSummary: Identifiable, Equatable, Sendable {
  /// The id of the first session.
  public let id: UUID
  /// The sessions in the order of their start, the agent first.
  public let steps: [Session]

  /// The session that the person talks to. It gives the title, the place and
  /// the repository of the task.
  public var agent: Session { steps[0] }

  /// The open questions, those of the agent first.
  public var openQuestions: [Question] {
    steps.filter { !hasEnded($0.status) }.flatMap(\.questions)
  }

  /// The state of the task, by the first rule that holds: a step says something
  /// only while it works or asks. A paused one says nothing while another one
  /// runs, as when a message woke that one.
  public var state: TaskState {
    if isPaused, steps.allSatisfy({ hasEnded($0.status) || $0.paused == true }) {
      return .paused
    }
    if steps.contains(where: { $0.waits && !$0.questions.isEmpty }) {
      return .status(.waiting)
    }
    if steps.contains(where: \.works) {
      return .status(.working)
    }
    return .status(agent.status)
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
  public var canPause: Bool { isOpen && state != .paused && agent.task != nil }

  /// True when a paused task can go on. A message can wake a step of it: then
  /// the task can also be paused again.
  public var canContinue: Bool { isPaused && agent.task != nil }

  private var isPaused: Bool { agent.taskPaused == true }
}

/// The state of a task: paused by the person, or the status that its sessions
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
    .sorted { $0.agent.startedAt > $1.agent.startedAt }
}

public func hasEnded(_ status: Status) -> Bool {
  [.done, .failed, .cancelled, .lost].contains(status)
}

extension Session {
  /// The id of the task of the session. A session of an older build names
  /// none, and is a task of one step.
  public var taskID: UUID { task ?? id }

  /// True for a session that the agent of a task started.
  public var isStep: Bool { taskID != id }

  /// True while the session waits for the person. A paused one does not.
  public var waits: Bool { status == .waiting && paused != true }

  /// True while the harness of the session runs a turn or starts.
  public var works: Bool { (status == .working || status == .starting) && paused != true }
}
