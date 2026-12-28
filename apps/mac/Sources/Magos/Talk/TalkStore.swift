import Foundation
import MagosProtocol
import Observation

typealias ReadEntries = @MainActor (ReadTask) async -> (CommandResult, [LogEntry])

/// The talk of the task whose page is open: the core gives its entries once,
/// and the live ones follow.
@MainActor @Observable
final class TalkStore {
  private(set) var task: UUID?
  /// Nil until the first read of the task ends.
  private(set) var talk: Talk?
  /// Why the core refused the last read.
  private(set) var refusal: String?

  /// The live entries that came while entries before them can be missing. Nil
  /// while the talk has each entry: then a live one joins it at once.
  @ObservationIgnored private var held: [LogEntry]? = []
  /// The read that runs. The end of an older one changes nothing.
  @ObservationIgnored private var reading: UUID?
  /// The link ended while the read ran.
  @ObservationIgnored private var broken = false
  /// What the person picked for the open question of each task, while the app
  /// runs.
  @ObservationIgnored var picks: [UUID: Picks] = [:]
  private let read: ReadEntries

  init(read: @escaping ReadEntries) {
    self.read = read
  }

  /// Shows the talk of a task. It gives the read, or nil when the task is open
  /// already.
  @discardableResult
  func open(_ task: UUID) -> Task<Void, Never>? {
    guard task != self.task || refusal != nil else { return nil }
    self.task = task
    talk = nil
    return start(task)
  }

  /// Takes a live entry of the open task.
  func take(_ entry: LogEntry) {
    guard let task, entry.session == task else { return }
    if held != nil {
      held?.append(entry)
    } else {
      talk?.add(entry)
    }
  }

  /// The link ended: reads what comes until the next welcome. While a read
  /// runs, that waits for its end: the link sends it again, but not when its
  /// result was here already.
  @discardableResult
  func reload() -> Task<Void, Never>? {
    guard let task else { return nil }
    if reading != nil {
      broken = true
      return nil
    }
    return start(task)
  }

  private func start(_ task: UUID) -> Task<Void, Never> {
    let read = ReadTask(id: UUID(), task: task, after: talk?.last ?? 0)
    reading = read.id
    held = []
    broken = false
    refusal = nil
    return Task {
      let (result, entries) = await self.read(read)
      guard reading == read.id else { return }
      reading = nil
      guard result.outcome == .done else {
        refusal = result.reason ?? "The core did not give the talk."
        return
      }
      // The first session of a task has the id of the task.
      var talk = talk ?? Talk(session: task)
      for entry in entries + (broken ? [] : held ?? []) { talk.add(entry) }
      self.talk = talk
      if broken {
        await start(task).value
      } else {
        held = nil
      }
    }
  }
}
