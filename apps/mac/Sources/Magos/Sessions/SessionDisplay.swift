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

/// The state words of a task for a line of their own: after the name of the last
/// step that works, as "Review · working", else with a capital first letter.
func stateTitle(_ task: TaskSummary) -> String {
  let words = task.replied ? "replied" : stateWords(task.state)
  if task.state == .status(.working), let step = task.steps.last(where: \.works)?.step {
    return "\(step) · \(words)"
  }
  return capitalized(words)
}

/// The words with a capital first letter.
func capitalized(_ words: String) -> String {
  words.prefix(1).uppercased() + words.dropFirst()
}

/// What a task does now or how it went, in the words after its state: the
/// question that waits for the person, else the last action of the step that
/// works; for a closed one, the steps that its agent started, and the time from
/// its start to its end.
func detailWords(_ task: TaskSummary) -> String? {
  if let end = task.endedAt {
    let time = spanWords(end - task.agent.startedAt, width: .wide)
    let started = task.steps.count - 1
    return (started > 0 ? "\(started) step\(started == 1 ? "" : "s") · " : "") + "took \(time)"
  }
  switch task.state {
  case .status(.waiting):
    return task.steps.first { $0.waits && !$0.questions.isEmpty }?.questions[0].text
  case .status(.working): return task.steps.last(where: \.works)?.lastStep
  default: return nil
  }
}

/// A span of milliseconds in its largest unit only, as "3 min" or
/// "3 minutes", and at least one second.
func spanWords(_ ms: Int, width: Duration.UnitsFormatStyle.UnitWidth) -> String {
  Duration.milliseconds(max(1000, ms)).formatted(
    .units(
      allowed: [.days, .hours, .minutes, .seconds], width: width, maximumUnitCount: 1,
      fractionalPart: .hide(rounded: .down)
    ).locale(.app()))
}

/// The day when a closed task ended; its year stands in the header of its
/// month. For an open one, "since" and the day when it started, with the year
/// when that is not the year of `now`.
func dateWords(_ task: TaskSummary, now: Date = .now) -> String {
  let day = Date.FormatStyle.dateTime.day().month(.abbreviated).locale(.app())
  if let end = task.endedAt { return Date(ms: end).formatted(day) }
  let start = Date(ms: task.steps[0].startedAt)
  let thisYear = Calendar.current.isDate(start, equalTo: now, toGranularity: .year)
  return "since \(start.formatted(thisYear ? day : day.year()))"
}

extension Locale {
  /// The language of the app, English, with the region of the Mac: the words of
  /// a date match the words around it, and its order is the one of the region.
  static func app(on mac: Locale = .current) -> Locale {
    Locale(languageCode: .english, languageRegion: mac.region)
  }
}

extension Date {
  /// A time of the protocol, in milliseconds since the Unix epoch.
  init(ms: Int) { self.init(timeIntervalSince1970: Double(ms) / 1000) }
}
