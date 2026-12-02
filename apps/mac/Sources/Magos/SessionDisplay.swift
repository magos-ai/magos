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

func hasEnded(_ status: Status) -> Bool {
  [.done, .failed, .cancelled, .lost].contains(status)
}
