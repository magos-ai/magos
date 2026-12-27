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
