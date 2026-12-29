import Foundation
import MagosProtocol

/// A question with no options.
func sampleQuestion() -> Question {
  Question(
    id: UUID(), header: "", text: "Which name?", form: .text(FreeText()), secret: false,
    attachments: [])
}

/// A task of one session.
func sampleTask(
  _ status: Status, questions: [Question] = [], paused: Bool = false
) -> TaskSummary {
  let id = UUID()
  let session = Session(
    id: id, servo: UUID(), harness: "claude", status: status, connected: true,
    questions: questions, title: "#23", startedAt: 0, task: id, paused: paused, taskPaused: paused)
  return taskSummaries([session])[0]
}

/// The session of a step that the agent of `task` started.
func sampleStep(
  of task: TaskSummary, _ status: Status, questions: [Question] = [], paused: Bool = false
) -> Session {
  Session(
    id: UUID(), servo: UUID(), harness: "codex", status: status, connected: true,
    questions: questions, title: "Read the change", startedAt: 1, task: task.id, step: "Review",
    paused: paused)
}

extension TaskSummary {
  func with(_ step: Session) -> TaskSummary { taskSummaries(steps + [step])[0] }
}
