import Foundation
import MagosProtocol

/// The talk of one session, folded from the entries of its task: what was said
/// in it, and what its harness did between. The talk of an agent has a row for
/// each step that it started.
struct Talk: Equatable {
  /// `id` is the number of the first entry of the row.
  struct Row: Identifiable, Equatable {
    let id: Int
    var body: Body
  }

  enum Body: Equatable {
    case mine(String)
    case text(String)
    case actions(Actions)
    case choice(question: String, answer: String)
    case failure(String)
    case link(title: String, url: URL?)
    case file(String)
    /// A step that the agent started.
    case step(UUID)
  }

  /// The calls of tools between two other rows, from the time of the first
  /// one to the time of the last entry before the next row.
  struct Actions: Equatable {
    var calls: [Call]
    let from: Int
    var to: Int

    /// What the agent does now: the last call that runs, or the last one.
    var current: Call? { calls.last { !$0.ended } ?? calls.last }
  }

  struct Call: Equatable {
    let id: String
    let line: String
    var ended = false
    var failed = false
  }

  let session: UUID
  private(set) var rows: [Row] = []
  /// The number of the last entry, also of one that made no row.
  private(set) var last = 0
  /// Whether the next call joins the last row. Then that row shows what the
  /// agent does while it works.
  private(set) var gathers = false
  /// The time of the last message or answer to the session.
  private(set) var asked: Int?
  /// When the last turn ended; nil while one runs.
  private(set) var rested: Int?
  private var open: [UUID: Question] = [:]

  init(session: UUID) {
    self.session = session
  }

  /// Adds one entry. An entry that is here already changes nothing.
  mutating func add(_ entry: LogEntry) {
    guard entry.seq > last else { return }
    last = entry.seq
    guard entry.session == session else {
      if let step = entry.session, startsStep(entry, of: session) { add(.step(step)) }
      return
    }
    if gathers { changeActions(at: rows.count - 1) { $0.to = entry.at } }

    switch entry.body {
    case .dispatched(let body):
      add(.mine(body.prompt))
      (asked, rested) = (entry.at, nil)
    case .sent(let body):
      (asked, rested) = (entry.at, nil)
      // The row of the step says that it replied.
      if body.step == nil { add(.mine(body.text)) }
    case .text(let body): add(.text(body.text))
    case .toolCall(let body):
      let call = Call(id: body.callId, line: line(of: body))
      if gathers {
        changeActions(at: rows.count - 1) { $0.calls.append(call) }
      } else {
        add(.actions(Actions(calls: [call], from: entry.at, to: entry.at)))
        gathers = true
      }
    case .toolResult(let body): end(body.callId, failed: body.isError)
    case .link(let body):
      let url = URL(string: body.url)
      add(.link(title: body.title, url: isWeb(url) ? url : nil))
    case .file(let body): add(.file(body.name))
    case .question(let body):
      open[body.id] = body
      gathers = false
    case .answered(let body):
      (asked, rested) = (entry.at, nil)
      guard let question = open.removeValue(forKey: body.question) else { return }
      add(.choice(question: question.text, answer: words(of: body, to: question)))
    case .ended(let body):
      gathers = false
      guard body.outcome == .failed else { return }
      add(.failure(body.text.allSatisfy(\.isWhitespace) ? "The session failed." : body.text))
    case .sessionLost: add(.failure("The session was lost."))
    case .turnEnded:
      gathers = false
      rested = entry.at
    case .paused, .taskPaused: gathers = false
    default: break
    }
  }

  private mutating func add(_ body: Body) {
    rows.append(Row(id: last, body: body))
    gathers = false
  }

  private mutating func changeActions(at index: Int, _ change: (inout Actions) -> Void) {
    guard case .actions(var actions) = rows[index].body else { return }
    change(&actions)
    rows[index].body = .actions(actions)
  }

  /// The result of a call can come after the row of the call has closed.
  private mutating func end(_ id: String, failed: Bool) {
    for index in rows.indices.reversed() {
      guard case .actions(let actions) = rows[index].body,
        let call = actions.calls.lastIndex(where: { $0.id == id })
      else { continue }
      changeActions(at: index) {
        $0.calls[call].ended = true
        $0.calls[call].failed = failed
      }
      return
    }
  }
}

/// True for the entry that starts a step of the task `task`.
func startsStep(_ entry: LogEntry, of task: UUID) -> Bool {
  if case .dispatched(let body) = entry.body {
    body.task == task && entry.session != task
  } else {
    false
  }
}

/// The name of a tool and the first line of its argument, which can be a
/// script of any length.
private func line(of call: ToolCall) -> String {
  let arg = call.arg.split(whereSeparator: \.isNewline).lazy
    .map { $0.trimmingCharacters(in: .whitespaces) }.first { !$0.isEmpty }
  return String([call.name, arg].compactMap(\.self).joined(separator: " ").prefix(200))
}

/// The labels of the picked options, and the person's own words under them.
private func words(of answer: Answered, to question: Question) -> String {
  guard !question.secret else { return "Answered" }
  var parts: [String] = []
  if case .choice(let choice) = question.form {
    parts = answer.options.filter(choice.options.indices.contains).map { choice.options[$0].label }
  }
  if let text = answer.text, !text.isEmpty { parts.append(text) }
  return parts.isEmpty ? "Answered" : parts.joined(separator: "\n")
}

/// True for an address that the browser opens.
func isWeb(_ url: URL?) -> Bool {
  ["http", "https"].contains(url?.scheme?.lowercased())
}
