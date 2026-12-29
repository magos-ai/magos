import MagosProtocol

/// What the control at the end of the field of a task's page does.
enum FieldAction: Equatable {
  case send, pause, goOn, answer

  /// Nil when the task has no control: it finishes, or its agent has ended and
  /// no step asks, works or is paused. With no link nothing can go out, so the
  /// page keeps the two that wait for a text or a pick.
  static func of(_ task: TaskSummary, typed: Bool, finishing: Bool, linked: Bool) -> FieldAction? {
    if finishing { return nil }
    if !task.openQuestions.isEmpty { return .answer }
    // Nobody reads a message to an agent that ended.
    let message: FieldAction? = hasEnded(task.agent.status) ? nil : .send
    if !linked || (typed && message != nil) { return message }
    if task.state == .paused, task.canContinue { return .goOn }
    if task.state == .status(.working), task.canPause { return .pause }
    return message
  }
}
