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

/// The state words with a capital first letter, for a line of their own.
func stateTitle(_ status: Status) -> String {
  let words = stateWords(status)
  return words.prefix(1).uppercased() + words.dropFirst()
}
