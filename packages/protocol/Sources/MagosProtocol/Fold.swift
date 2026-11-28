/// Applies one entry of the log to an overview and returns the result.
/// The Go function Fold has the same rules, in the same order; the case
/// files in packages/protocol/cases prove it.
public func fold(_ overview: Overview, _ entry: LogEntry) -> Overview {
  var overview = overview

  switch entry.body {
  case .dispatched(let body):
    if let id = entry.session {
      overview.sessions.append(
        Session(
          id: id, servo: body.servo, harness: body.harness, status: .starting,
          connected: true, questions: [], lastStep: nil))
    }

  case .servoLost:
    if let servo = entry.servo {
      for i in overview.sessions.indices where overview.sessions[i].servo == servo {
        overview.sessions[i].connected = false
      }
    }

  case .servoConnected:
    // Connected tells whether the Servo of the session is connected now, for
    // each session of that Servo, also one that has ended.
    if let servo = entry.servo {
      for i in overview.sessions.indices where overview.sessions[i].servo == servo {
        overview.sessions[i].connected = true
      }
    }

  default:
    if let id = entry.session, let i = overview.sessions.firstIndex(where: { $0.id == id }) {
      foldSession(&overview.sessions[i], entry.body)
    }
  }
  return overview
}

/// Applies the body of an entry to one session.
private func foldSession(_ session: inout Session, _ body: EventBody) {
  switch body {
  case .started:
    session.status = .working
  case .text(let body):
    session.lastStep = body.text
  case .toolCall(let body):
    session.lastStep = body.arg.isEmpty ? body.name : "\(body.name) \(body.arg)"
  case .question(let body):
    session.questions.append(body)
    session.status = .waiting
  case .answered(let body):
    session.questions.removeAll { $0.id == body.question }
    if session.questions.isEmpty {
      session.status = .working
    }
  case .turnEnded:
    session.status = .waiting
  case .sent:
    if session.questions.isEmpty {
      session.status = .working
    }
  case .ended(let body):
    switch body.outcome {
    case .done: session.status = .done
    case .failed: session.status = .failed
    case .cancelled: session.status = .cancelled
    }
  case .sessionLost:
    session.status = .lost
  default:
    break
  }
}
