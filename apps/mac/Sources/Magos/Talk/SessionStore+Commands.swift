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
      guard result.taken else { return result.reason ?? "The core did not start the task." }
      request = result.session
      return nil
    }
  }

  /// Says something to the agent of a task, and lets a paused one go on: the
  /// message alone would leave the pause on the task. One message to a task
  /// runs at a time, so a second Return says nothing twice.
  func say(_ text: String, to task: TaskSummary) -> Task<String?, Never>? {
    let text = text.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !text.isEmpty, saying.insert(task.id).inserted else { return nil }
    let message = Send(id: UUID(), session: task.steps[0].id, text: text)
    return Task {
      defer { saying.remove(task.id) }
      let result = await send(.send(message), message.id)
      guard result.taken else { return result.reason ?? "The core did not take the message." }
      await wake(task)
      return nil
    }
  }

  /// Answers an open question of a task, once, and lets a paused task go on.
  /// The core says `alreadyAnswered` when another window was first.
  func answer(_ answer: Answer, of task: TaskSummary) -> Task<String?, Never>? {
    guard answering.insert(answer.question).inserted else { return nil }
    return Task {
      let result = await send(.answer(answer), answer.id)
      guard result.taken || result.outcome == .alreadyAnswered else {
        answering.remove(answer.question)
        return result.reason ?? "The core did not take the answer."
      }
      await wake(task)
      return nil
    }
  }

  /// Takes the pause off a task, also one that came while the command was on
  /// its way.
  private func wake(_ task: TaskSummary) async {
    let now = openTasks.first { $0.id == task.id } ?? task
    if now.canContinue { await goOn(task.id).value }
  }
}

extension CommandResult {
  var taken: Bool { outcome == .done || outcome == .alreadyDone }
}
