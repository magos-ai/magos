import MagosProtocol

/// What the field of a task's page does with its text.
enum FieldAction: Equatable {
  case send, answer

  /// Nil when the task has no field: its first session, whose talk the page
  /// shows, has ended.
  static func of(_ task: TaskSummary) -> FieldAction? {
    let session = task.steps[0]
    if hasEnded(session.status) { return nil }
    return session.questions.isEmpty ? .send : .answer
  }
}
