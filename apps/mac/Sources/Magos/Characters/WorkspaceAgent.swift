import Foundation
import MagosProtocol

/// The one agent that each workspace shows, made from its sessions.
struct WorkspaceAgent: Equatable {
  static let name = "Development"

  let state: AgentState
  let caption: String
  let line: String
  let ended: Date?

  /// The agent of a workspace. `sessions` come newest first. The first row
  /// that holds is the answer: no link, a session that waits, a session that
  /// works, no runner online, then the session that ended last: failed when
  /// it failed or was lost, else free.
  static func of(_ sessions: [Session], linked: Bool, runnersOnline: Int) -> WorkspaceAgent {
    func step(_ session: Session) -> String { session.lastStep ?? displayTitle(session) }

    if !linked {
      return WorkspaceAgent(state: .off, caption: "No link to the core", line: "", ended: nil)
    }
    let waiting = sessions.filter { $0.status == .waiting }
    if let newest = waiting.first {
      // The count of the tile and of the Dock badge.
      let count = countOpenQuestions(waiting)
      let caption =
        count == 0 ? "Your turn" : count == 1 ? "1 question" : "\(count) questions"
      let question = waiting.first { !$0.questions.isEmpty }?.questions.first
      let line = question?.text ?? step(newest)
      return WorkspaceAgent(state: .waiting, caption: caption, line: line, ended: nil)
    }
    if let working = sessions.first(where: { $0.status == .working || $0.status == .starting }) {
      return WorkspaceAgent(state: .working, caption: "Working", line: step(working), ended: nil)
    }
    if runnersOnline == 0 {
      return WorkspaceAgent(state: .off, caption: "Runner offline", line: "", ended: nil)
    }
    // With sessions in parallel, an older one can end after a newer one.
    let ended = sessions.filter { hasEnded($0.status) }
    guard let last = ended.max(by: { ($0.endedAt ?? 0) < ($1.endedAt ?? 0) }) else {
      return WorkspaceAgent(state: .idle, caption: "Free", line: "No sessions yet", ended: nil)
    }
    let failed = last.status == .failed || last.status == .lost
    return WorkspaceAgent(
      state: failed ? .failed : .idle,
      caption: last.status == .failed ? "Failed" : last.status == .lost ? "Lost" : "Free",
      line: displayTitle(last),
      ended: last.endedAt.map { Date(timeIntervalSince1970: Double($0) / 1000) })
  }
}

/// The states of a character in contract 1 of the themes (ADR 0007); the
/// raw value is the key of the theme's enum.
enum AgentState: String, CaseIterable {
  case idle, working, waiting, prOpen, merged, failed, stuck, off
}
