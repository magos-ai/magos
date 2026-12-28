import MagosProtocol
import SwiftUI

/// The field of a task's page. It says something to the agent, or answers its
/// open question, which stands over it in the same frame. While it is empty,
/// it pauses the agent that works, and goes on with a paused task.
struct TaskField: View {
  let task: TaskSummary
  let store: SessionStore
  @Binding var draft: String
  /// The height of a question over which it scrolls.
  let maxHeight: CGFloat
  /// For the question that shows. It is made when the question comes, with
  /// the draft of that moment.
  @State private var picks: Picks?
  @State private var refusal: String?
  /// The text of the answer that is on its way.
  @State private var answered: String?

  var body: some View {
    let questions = task.steps[0].questions
    let shown = Binding($picks)
    VStack(alignment: .leading, spacing: 8) {
      VStack(spacing: 0) {
        if !questions.isEmpty, let shown {
          QuestionCard(picks: shown, count: questions.count, maxHeight: maxHeight)
        }
        if questions.isEmpty || picks?.takesText != false {
          MessageField(
            prompt: prompt, text: $draft, secret: questions.first?.secret == true
          ) {
            submit(byKey: true)
          } end: {
            end
          }
          // The hidden field is another view: only a new state of the focus
          // gives it the focus of the plain one.
          .id(questions.first?.secret == true)
        } else {
          // No field takes the Return, so the button does.
          end
            .keyboardShortcut(.defaultAction)
            .frame(maxWidth: .infinity, alignment: .trailing)
            .padding(7)
        }
      }
      .messageFrame()
      if let refusal {
        Text(refusal).contentFont().foregroundStyle(.red).padding(.horizontal, 16)
      }
    }
    .onExitCommand(perform: action(typed: false) == .pause ? { pause() } : nil)
    .onChange(of: questions.first?.id, initial: true) {
      // The answer can take effect before its result comes.
      let text = draft == answered ? "" : draft
      if text != draft { draft = text }
      picks = questions.first.map { Picks($0, draft: text) }
      refusal = nil
    }
  }

  private var prompt: LocalizedStringKey {
    guard let picks else {
      return task.state == .paused ? "Say what to change" : "Message"
    }
    return picks.options.isEmpty
      ? "Answer in your own words" : "Add a comment, or answer in your own words"
  }

  @ViewBuilder private var end: some View {
    if let picks {
      Button("Answer") { submit(byKey: NSApp.currentEvent?.type == .keyDown) }
        .buttonStyle(.borderedProminent)
        .buttonBorderShape(.capsule)
        .disabled(
          !store.linked || store.answering.contains(picks.question.id)
            || picks.answer(draft) == nil)
    } else {
      switch action(typed: typed) {
      case .pause: PauseButton { pause() }
      case .goOn:
        Button("Continue") { submit(byKey: false) }
          .buttonStyle(.borderedProminent)
          .buttonBorderShape(.capsule)
      default:
        SendButton(disabled: !store.linked || store.saying.contains(task.id) || !typed) {
          submit(byKey: false)
        }
      }
    }
  }

  private var typed: Bool { !draft.allSatisfy(\.isWhitespace) }

  private func action(typed: Bool) -> FieldAction? {
    .of(
      task, typed: typed, finishing: store.finishing.contains(task.id), linked: store.linked)
  }

  /// The task as the store holds it now.
  private var now: TaskSummary? {
    taskSummaries(store.overview.sessions.filter { $0.taskID == task.id }).first
  }

  /// Only a turn that runs: the action of Esc can be from before its end.
  private func pause() {
    guard let now, now.state == .status(.working) else { return }
    store.pause(now.id)
  }

  /// Reads the store itself, as `StartField` does: the action of the field
  /// can be from before a question came.
  private func submit(byKey: Bool) {
    guard store.linked, let task = now else { return }
    let text = draft
    let sent: Task<String?, Never>?
    // The text of the field goes away with what was sent.
    var takesText = true
    switch FieldAction.of(
      task, typed: typed, finishing: store.finishing.contains(task.id), linked: store.linked)
    {
    case .send: sent = store.say(text, to: task)
    case .answer:
      guard let picks, picks.question.id == task.steps[0].questions.first?.id,
        !byKey || picks.takesKeys(at: .now), let answer = picks.answer(text)
      else { return }
      takesText = picks.takesText
      sent = store.answer(answer, of: task)
      if takesText { answered = text }
    case .goOn:
      store.goOn(task.id)
      return
    // Return in an empty field does not stop the agent.
    case .pause, nil: return
    }
    guard let sent else { return }
    refusal = nil
    Task {
      refusal = await sent.value
      answered = nil
      // The person can have written on since.
      if refusal == nil, takesText, draft == text { draft = "" }
    }
  }
}
