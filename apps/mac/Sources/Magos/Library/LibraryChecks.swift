import Foundation
import MagosProtocol
import Observation

/// The checks of new versions of the skills and plugins, and the reads of a
/// link, through the inspections of a Servo. It keeps the last answer of
/// each item while the app runs, so a page opened again shows its offers at
/// once, and the sheet of an update opens on that answer.
@MainActor @Observable
final class LibraryChecks {
  /// The last answer of the check of each item, by the id of the item.
  private(set) var answers: [UUID: Inspected] = [:]
  /// The items whose check runs.
  private(set) var checking: Set<UUID> = []
  /// The error of the last check of an item, when it failed.
  private(set) var failures: [UUID: String] = [:]
  /// The task of the last call of check: a test awaits it.
  private(set) var running: Task<Void, Never>?

  private let inspect: @MainActor (Inspect) async -> (CommandResult, Inspected?)

  init(inspect: @escaping @MainActor (Inspect) async -> (CommandResult, Inspected?)) {
    self.inspect = inspect
  }

  /// Asks for the last release of each item, from its pinned commit, so
  /// that the answer has the diff and whether it comes after. An item whose
  /// check runs gets no second one: its answer comes for this call too.
  func check(_ items: [Extension]) {
    let fresh = items.filter { !checking.contains($0.id) }
    checking.formUnion(fresh.map(\.id))
    running = Task {
      await withTaskGroup { group in
        for item in fresh {
          group.addTask { await self.check(item) }
        }
      }
    }
  }

  /// Reads a link at a ref, the last release for nil, with the diff from a
  /// commit when from is set. The core picks the Servo. A refused or an
  /// unavailable read comes back as an answer with its reason in error.
  func read(source: String, path: String?, ref: String?, from: String?) async -> Inspected {
    let id = UUID()
    let (result, answer) = await inspect(
      Inspect(id: id, source: source, path: path, ref: ref, from: from, servo: nil))
    if result.outcome == .done, let answer {
      return answer
    }
    return Inspected(
      id: id, commit: nil, kind: nil, name: nil, description: nil, version: nil, skills: nil,
      commands: nil, agents: nil, hooks: nil, servers: nil, lsp: nil, other: nil, files: nil,
      filesCut: nil, diff: nil, diffCut: nil,
      error: answer?.error ?? result.reason ?? "The Servo gave no answer.", ref: nil, ahead: nil)
  }

  /// Reads the pinned commit of an item for Show Contents. A Servo names no
  /// ref for a full commit id, so the answer keeps the ref of the item.
  func contents(of item: Extension) async -> Inspected {
    var answer = await read(source: item.source, path: item.path, ref: item.commit, from: nil)
    answer.ref = answer.ref ?? item.ref
    return answer
  }

  private func check(_ item: Extension) async {
    let answer = await read(source: item.source, path: item.path, ref: nil, from: item.commit)
    checking.remove(item.id)
    if let error = answer.error {
      failures[item.id] = error
    } else {
      answers[item.id] = answer
      failures[item.id] = nil
    }
  }
}

/// The lines under a group of items: each failed check, in the order of
/// the items, or with no Servo online one line in their place, as a failure
/// may be old. None for a group with no item.
func checkLines(_ items: [Extension], failures: [UUID: String], online: Bool) -> [String] {
  guard !items.isEmpty else { return [] }
  guard online else { return ["Could not look for new versions: no Servo is connected."] }
  return items.compactMap { item in
    failures[item.id].map { "Could not look for a new version of \(item.name): \($0)." }
  }
}
