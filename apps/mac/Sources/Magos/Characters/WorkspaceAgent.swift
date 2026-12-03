import Foundation
import MagosProtocol

/// The one agent that each workspace shows, made from its sessions.
struct WorkspaceAgent: Equatable {
  static let name = "Development"

  let pose: FlamePose
  let caption: String
  let line: String
  let ended: Date?

  /// The agent of a workspace. `sessions` come newest first. The first row
  /// that holds is the answer: no link, a session that waits, a session that
  /// works, no runner online, then free.
  static func of(_ sessions: [Session], linked: Bool, runnersOnline: Int) -> WorkspaceAgent {
    func step(_ session: Session) -> String { session.lastStep ?? displayTitle(session) }

    if !linked {
      return WorkspaceAgent(pose: .off, caption: "No link to the core", line: "", ended: nil)
    }
    let waiting = sessions.filter { $0.status == .waiting }
    if let newest = waiting.first {
      // The count of the tile and of the Dock badge.
      let count = countOpenQuestions(waiting)
      let caption =
        count == 0 ? "Your turn" : count == 1 ? "1 question" : "\(count) questions"
      let question = waiting.first { !$0.questions.isEmpty }?.questions.first
      let line = question?.text ?? step(newest)
      return WorkspaceAgent(pose: .waiting, caption: caption, line: line, ended: nil)
    }
    if let working = sessions.first(where: { $0.status == .working || $0.status == .starting }) {
      return WorkspaceAgent(pose: .working, caption: "Working", line: step(working), ended: nil)
    }
    if runnersOnline == 0 {
      return WorkspaceAgent(pose: .off, caption: "Runner offline", line: "", ended: nil)
    }
    guard let last = sessions.first(where: { hasEnded($0.status) }) else {
      return WorkspaceAgent(pose: .idle, caption: "Free", line: "No sessions yet", ended: nil)
    }
    return WorkspaceAgent(
      pose: .idle, caption: "Free", line: displayTitle(last),
      ended: last.endedAt.map { Date(timeIntervalSince1970: Double($0) / 1000) })
  }
}
