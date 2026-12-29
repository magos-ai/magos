import MagosProtocol
import SwiftUI

/// The field of a task's page. It says something to the agent, or answers an
/// open question of the task, which stands over it in the same frame. While it
/// is empty, it pauses the task that works, and goes on with a paused one. With
/// an agent that ended, only the button stands there.
struct TaskField: View {
  let task: TaskSummary
  let store: SessionStore
  @Binding var draft: String
  /// The height of a question over which it scrolls.
  let maxHeight: CGFloat
  /// For the question that shows. It is made when the question comes, with
  /// the draft of that moment, and outlives the page.
  @State private var picks: Picks?
  @State private var refusal: String?

  var body: some View {
    let questions = questions
    VStack(alignment: .leading, spacing: 8) {
      if questions.isEmpty, hasEnded(task.agent.status) {
        end.frame(maxWidth: .infinity, alignment: .trailing).padding(7)
      } else {
        framed(questions)
      }
      if let refusal {
        Text(refusal).contentFont().foregroundStyle(.red).padding(.horizontal, 16)
      }
    }
    .onExitCommand(perform: action(typed: false) == .pause ? { pause() } : nil)
    .onChange(of: questions.first?.id, initial: true) {
      var kept = store.talk.picks[task.id]
      if kept?.question.id != questions.first?.id {
        // It can be a password, and the next field is a plain one.
        if kept?.question.secret == true { draft = "" }
        kept = nil
      }
      kept?.shown = .now
      picks = kept ?? questions.first.map { Picks($0, draft: draft) }
      store.talk.picks[task.id] = picks
      refusal = nil
    }
    .onChange(of: picks) { store.talk.picks[task.id] = picks }
  }

  /// The open questions, first the one that shows: a new one of the agent takes
  /// no place of one that the person answers.
  private var questions: [Question] {
    let shown = (picks ?? store.talk.picks[task.id])?.question.id
    let open = task.openQuestions
    return open.filter { $0.id == shown } + open.filter { $0.id != shown }
  }

  /// The field, and the first of the open questions over it.
  private func framed(_ questions: [Question]) -> some View {
    VStack(spacing: 0) {
      if !questions.isEmpty, let shown = Binding($picks) {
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
    var takesText = true
    switch FieldAction.of(
      task, typed: typed, finishing: store.finishing.contains(task.id), linked: store.linked)
    {
    case .send: sent = store.say(text, to: task)
    case .answer:
      guard let picks, task.openQuestions.contains(where: { $0.id == picks.question.id }),
        !byKey || picks.takesKeys(at: .now), let answer = picks.answer(text)
      else { return }
      takesText = picks.takesText
      sent = store.answer(answer, of: task)
    case .goOn:
      store.goOn(task.id)
      return
    // Return in an empty field does not stop the agent.
    case .pause, nil: return
    }
    guard let sent else { return }
    refusal = nil
    // At once: a question can come before the result, and the text is no draft
    // for it.
    if takesText { draft = "" }
    let question = picks?.question.id
    Task {
      refusal = await sent.value
      // The person can have written on since, and an answer, which can be a
      // password, is for its question alone.
      if refusal != nil, takesText, draft.isEmpty,
        question == nil || picks?.question.id == question
      {
        draft = text
      }
    }
  }
}
