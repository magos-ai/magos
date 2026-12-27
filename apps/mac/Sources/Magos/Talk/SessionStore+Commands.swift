import Foundation
import MagosProtocol

/// What the person sends to an agent. Each command gives nil when it sent
/// nothing, else a task that ends with the result: nil when the core took it,
/// or the reason why not.
extension SessionStore {
  /// Starts a task with its first message, and asks the window for its page.
  /// One start runs at a time, so a second Return starts no second task.
  func start(
    _ text: String, workspace: UUID, project: UUID?, at place: StartPlace
  ) -> Task<String?, Never>? {
    let prompt = text.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !prompt.isEmpty, place != .looking, !starting else { return nil }
    var dispatch = Dispatch(
      id: UUID(), harness: "claude", prompt: prompt, workspace: workspace, project: project)
    if case .repository(let path, let connector) = place {
      dispatch.repository = path
      dispatch.connector = connector
    }
    starting = true
    return Task {
      defer { starting = false }
      let result = await send(.dispatch(dispatch), dispatch.id)
      switch result.outcome {
      case .done, .alreadyDone:
        request = result.session
        return nil
      default: return result.reason ?? "The core did not start the task."
      }
    }
  }

  /// Answers an open question, once. The core says `alreadyAnswered` when
  /// another window was first.
  func answer(_ answer: Answer) -> Task<String?, Never>? {
    guard answering.insert(answer.question).inserted else { return nil }
    return Task {
      let result = await send(.answer(answer), answer.id)
      switch result.outcome {
      case .done, .alreadyDone, .alreadyAnswered: return nil
      default:
        answering.remove(answer.question)
        return result.reason ?? "The core did not take the answer."
      }
    }
  }
}
