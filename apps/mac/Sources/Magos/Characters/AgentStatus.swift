import Foundation
import MagosProtocol

/// The state of one agent, made from its sessions.
struct AgentStatus: Equatable {
  let state: AgentState
  let caption: String
  let line: String
  let ended: Date?

  /// The state of an agent. `sessions` come newest first. The first row
  /// that holds is the answer: no link, a session that waits, a session that
  /// works, no runner online, then the session that ended last: failed when
  /// it failed or was lost, else free. A paused session neither waits nor
  /// works, and one of a task of `quiet` does not wait. A step of a task counts
  /// only while it works or asks, and an agent that waits for a step that works
  /// does not wait for the person.
  static func of(
    _ sessions: [Session], linked: Bool, runnersOnline: Int, quiet: Set<UUID> = []
  ) -> AgentStatus {
    func step(_ session: Session) -> String { session.lastStep ?? displayTitle(session) }

    if !linked {
      return AgentStatus(state: .off, caption: "No link to the core", line: "", ended: nil)
    }
    let busy = Set(sessions.filter(\.works).map(\.taskID))
    let waiting = sessions.filter {
      $0.waits && !quiet.contains($0.taskID)
        && (!$0.questions.isEmpty || !$0.isStep && !busy.contains($0.taskID))
    }
    if let newest = waiting.first {
      // The count of the tile and of the Dock badge.
      let count = countOpenQuestions(waiting)
      let caption =
        count == 0 ? "Your turn" : count == 1 ? "1 question" : "\(count) questions"
      let question = waiting.first { !$0.questions.isEmpty }?.questions.first
      let line = question?.text ?? step(newest)
      return AgentStatus(state: .waiting, caption: caption, line: line, ended: nil)
    }
    if let working = sessions.first(where: \.works) {
      return AgentStatus(state: .working, caption: "Working", line: step(working), ended: nil)
    }
    if runnersOnline == 0 {
      return AgentStatus(state: .off, caption: "Runner offline", line: "", ended: nil)
    }
    // With sessions in parallel, an older one can end after a newer one.
    let ended = sessions.filter { hasEnded($0.status) && !$0.isStep }
    guard let last = ended.max(by: { ($0.endedAt ?? 0) < ($1.endedAt ?? 0) }) else {
      let line = sessions.isEmpty ? "No sessions yet" : ""
      return AgentStatus(state: .idle, caption: "Free", line: line, ended: nil)
    }
    let failed = last.status == .failed || last.status == .lost
    return AgentStatus(
      state: failed ? .failed : .idle,
      caption: last.status == .failed ? "Failed" : last.status == .lost ? "Lost" : "Free",
      line: displayTitle(last),
      ended: last.endedAt.map(Date.init(ms:)))
  }
}

/// The states of a character in contract 1 of the themes (ADR 0007); the
/// raw value is the key of the theme's enum.
enum AgentState: String, CaseIterable {
  case idle, working, waiting, prOpen, merged, failed, stuck, off
}
