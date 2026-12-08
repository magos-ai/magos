import Foundation
import MagosProtocol

@testable import Magos

/// A core that records each command and answers it when the test says so.
/// An answer before the command comes waits for it.
@MainActor
final class FakeCore {
  private(set) var sent: [Message] = []
  private var calls: [(id: UUID, continuation: CheckedContinuation<CommandResult, Never>)] = []
  private var answers: [(Outcome, String?)] = []

  func send(_ message: Message, _ id: UUID) async -> CommandResult {
    sent.append(message)
    if !answers.isEmpty {
      let (outcome, reason) = answers.removeFirst()
      return CommandResult(id: id, outcome: outcome, reason: reason, session: nil)
    }
    return await withCheckedContinuation { calls.append((id, $0)) }
  }

  /// Answers the oldest command that waits, or the next one to come.
  func answer(_ outcome: Outcome, reason: String? = nil) {
    guard !calls.isEmpty else {
      answers.append((outcome, reason))
      return
    }
    let call = calls.removeFirst()
    call.continuation.resume(
      returning: CommandResult(id: call.id, outcome: outcome, reason: reason, session: nil))
  }
}
