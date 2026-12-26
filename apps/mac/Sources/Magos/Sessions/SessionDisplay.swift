import Foundation
import MagosProtocol

/// The title of a session, or its harness when the prompt had no text.
func displayTitle(_ session: Session) -> String {
  session.title.allSatisfy(\.isWhitespace) ? session.harness : session.title
}

/// The words that the window and the tray give a status.
func stateWords(_ status: Status) -> String {
  switch status {
  case .starting, .working: "working"
  case .waiting: "waiting for you"
  case .done: "done"
  case .failed: "failed"
  case .cancelled: "cancelled"
  case .lost: "lost"
  }
}

func stateWords(_ state: TaskState) -> String {
  switch state {
  case .paused: "paused"
  case .status(let status): stateWords(status)
  }
}

/// The state words of a task for a line of their own: after the name of its
/// last step, as "Review · failed", else with a capital first letter.
func stateTitle(_ task: TaskSummary) -> String {
  let words = stateWords(task.state)
  if let step = task.steps.last?.step {
    return "\(step) · \(words)"
  }
  return words.prefix(1).uppercased() + words.dropFirst()
}

/// The day when a closed task ended, or "started" and the day when an open
/// one started.
func dateWords(_ task: TaskSummary) -> String {
  let day = { (ms: Int) in
    Date(timeIntervalSince1970: Double(ms) / 1000).formatted(date: .abbreviated, time: .omitted)
  }
  return task.endedAt.map(day) ?? "started \(day(task.steps[0].startedAt))"
}
