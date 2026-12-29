/// Applies one entry of the log to an overview and returns the result.
/// The Go method Folder.Add has the same rules, in the same order; the case
/// files in packages/protocol/cases prove it.
public func fold(_ overview: Overview, _ entry: LogEntry) -> Overview {
  var overview = overview

  switch entry.body {
  case .dispatched(let body):
    if let id = entry.session {
      overview.sessions.append(
        Session(
          id: id, servo: body.servo, harness: body.harness, status: .starting,
          connected: true, questions: [], lastStep: nil, title: firstLine(body.prompt),
          model: nil, startedAt: entry.at, endedAt: nil, workspace: body.workspace,
          agent: body.agent, project: body.project, connector: body.connector,
          repository: body.repository, task: body.task, step: body.step, paused: nil,
          taskPaused: nil))
    }

  case .servoLost, .servoConnected:
    // Connected tells whether the Servo of the session is connected now, for
    // each session of that Servo, also one that has ended.
    let connected: Bool = if case .servoConnected = entry.body { true } else { false }
    if let servo = entry.servo {
      for i in overview.sessions.indices where overview.sessions[i].servo == servo {
        overview.sessions[i].connected = connected
      }
    }

  default:
    if let id = entry.session, let i = overview.sessions.firstIndex(where: { $0.id == id }) {
      foldSession(&overview.sessions[i], entry.body, at: entry.at)
    }
  }
  return overview
}

/// Applies the body of an entry, made at `at`, to one session.
private func foldSession(_ session: inout Session, _ body: EventBody, at: Int) {
  switch body {
  case .started(let body):
    session.status = .working
    session.model = body.model
  case .text(let body):
    session.lastStep = firstLine(body.text)
  case .toolCall(let body):
    session.lastStep = firstLine(body.arg.isEmpty ? body.name : "\(body.name) \(body.arg)")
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
  case .sent(let body):
    if session.questions.isEmpty {
      session.status = .working
    }
    // A message of the person wakes a paused session, and one of a step wakes
    // nobody: the pause of the task holds.
    if body.step == nil {
      session.paused = nil
    }
  case .taskNamed(let body):
    session.title = body.name
  case .taskPaused:
    session.taskPaused = true
  case .taskContinued:
    session.taskPaused = nil
  case .paused:
    session.paused = true
  case .continued:
    session.paused = nil
  case .ended(let body):
    switch body.outcome {
    case .done: session.status = .done
    case .failed: session.status = .failed
    case .cancelled: session.status = .cancelled
    }
    // An ended session takes no answer, so its questions close. A lost
    // session keeps them: its run can resume and take the answer (#14).
    session.questions = []
    session.endedAt = at
    session.paused = nil
  case .sessionLost:
    session.status = .lost
    session.endedAt = at
  default:
    break
  }
}

/// The text with each `\n` and `\r` at its start dropped, up to its next `\n`
/// or `\r`, cut to 100 Unicode scalars, as the Go fold cuts it. In a
/// `String`, `"\r\n"` is one `Character`, so the search runs on the scalars.
func firstLine(_ text: String) -> String {
  let end: (Unicode.Scalar) -> Bool = { $0 == "\n" || $0 == "\r" }
  let line = text.unicodeScalars.drop(while: end).prefix { !end($0) }.prefix(100)
  return String(String.UnicodeScalarView(line))
}
