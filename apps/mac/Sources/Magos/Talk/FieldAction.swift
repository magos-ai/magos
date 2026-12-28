import MagosProtocol

/// What the control at the end of the field of a task's page does.
enum FieldAction: Equatable {
  case send, pause, goOn, answer

  /// Nil when the task has no field: its first session, whose talk the page
  /// shows, has ended, or the task finishes. With no link nothing can go out,
  /// so the page keeps the two that wait for a text or a pick.
  static func of(_ task: TaskSummary, typed: Bool, finishing: Bool, linked: Bool) -> FieldAction? {
    let session = task.steps[0]
    if finishing || hasEnded(session.status) { return nil }
    if !session.questions.isEmpty { return .answer }
    if typed || !linked { return .send }
    if task.state == .paused, task.canContinue { return .goOn }
    if task.state == .status(.working), task.canPause { return .pause }
    return .send
  }
}
