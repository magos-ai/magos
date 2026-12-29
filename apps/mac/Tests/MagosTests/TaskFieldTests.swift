import AppKit
import MagosProtocol
import SwiftUI
import Testing

@testable import Magos

extension FieldsInWindows {
  /// Esc pauses a turn that runs, and nothing else. Return in the empty field
  /// goes on with a paused task, and never stops the agent.
  @Test func theKeysOfAnEmptyField() async throws {
    let core = FakeCore()
    let store = SessionStore(send: core.send)
    store.linked = true
    let working = sampleTask(.working)
    func show(_ status: Status, paused: Bool) -> TaskSummary {
      var session = working.steps[0]
      (session.status, session.paused, session.taskPaused) = (status, paused, paused)
      store.replace(Overview(sessions: [session]), stored: 0, servos: [])
      return taskSummaries([session])[0]
    }
    func field(_ task: TaskSummary) -> TaskField {
      TaskField(task: task, store: store, draft: .constant(""), maxHeight: 200)
    }
    let view = NSHostingView(rootView: field(show(.working, paused: false)))
    let window = window(of: view, height: 300)
    defer { window.close() }
    func keys() async throws {
      for (characters, code) in [("\r", UInt16(36)), ("\u{1b}", 53)] {
        #expect(await wait(view) { window.firstResponder is NSTextView })
        try press(characters, code, in: window)
        try await Task.sleep(for: .milliseconds(50))
      }
    }

    try await keys()
    #expect(core.sent.count == 1)
    guard case .pauseTask(let pause)? = core.sent.first else {
      Issue.record("sent \(core.sent)")
      return
    }
    #expect(pause.task == working.id)

    view.rootView = field(show(.waiting, paused: false))
    try await keys()
    #expect(core.sent.count == 1, "a task that replied")

    view.rootView = field(show(.waiting, paused: true))
    try await keys()
    #expect(core.sent.count == 2)
    guard case .continueTask? = core.sent.last else {
      Issue.record("sent \(core.sent)")
      return
    }
  }

  /// The field of a task in a window, with the draft that the test can read
  /// and change.
  @MainActor
  private final class Stand {
    let core = FakeCore()
    let store: SessionStore
    var session: Session
    var step: Session?
    var draft = ""
    let view: NSHostingView<AnyView>
    init(_ task: TaskSummary) {
      store = SessionStore(send: core.send)
      store.linked = true
      session = task.steps[0]
      view = NSHostingView(rootView: AnyView(EmptyView()))
    }

    func show() {
      let sessions = [session] + [step].compactMap(\.self)
      store.replace(Overview(sessions: sessions), stored: 0, servos: [])
      view.rootView = AnyView(
        TaskField(
          task: taskSummaries(sessions)[0], store: store,
          draft: Binding(get: { self.draft }, set: { self.draft = $0 }), maxHeight: 200))
    }
  }

  private func choice(_ labels: String...) -> Question {
    var question = sampleQuestion()
    question.form = .choice(
      Choice(
        options: labels.map { Option(label: $0, description: "", recommended: $0 == labels[0]) },
        multiple: false, freeText: true))
    return question
  }

  /// A question takes no Return in its first second.
  private func pastTheFirstSecond(_ view: NSView) async {
    let end = Date.now + 1.1
    _ = await wait(view) { Date.now >= end }
  }

  /// As in a text of the talk that the person selects.
  @Test func escPausesWithTheFocusElsewhere() async throws {
    let stand = Stand(sampleTask(.working))
    stand.show()
    let window = window(of: stand.view, height: 300)
    defer { window.close() }
    #expect(await wait(stand.view) { window.firstResponder is NSTextView })
    window.makeFirstResponder(nil)
    try press("\u{1b}", 53, in: window)
    #expect(await wait(stand.view) { stand.core.sent.count == 1 })
  }

  @Test func aMessageLeavesTheFieldAtOnce() async throws {
    let stand = Stand(sampleTask(.working))
    stand.draft = "go on"
    stand.show()
    let window = window(of: stand.view, height: 300)
    defer { window.close() }
    #expect(await wait(stand.view) { window.firstResponder is NSTextView })
    try press("\r", 36, in: window)
    #expect(await wait(stand.view) { stand.core.sent.count == 1 })
    guard case .send(let sent)? = stand.core.sent.first else {
      Issue.record("sent \(stand.core.sent)")
      return
    }
    #expect(sent.text == "go on")
    #expect(stand.draft == "")
    stand.draft = "and then"
    stand.core.answer(.refused, reason: "why")
    #expect(await wait(stand.view) { stand.store.saying.isEmpty })
    try await Task.sleep(for: .milliseconds(50))
    #expect(stand.draft == "and then", "the person wrote on")
  }

  /// The entry of an answer can come before its result: its text is no draft
  /// for the next question. A refused one comes back into the field.
  @Test func theTextOfAnAnswerIsNotForTheNextQuestion() async throws {
    let next = choice("Yes")
    let stand = Stand(sampleTask(.waiting, questions: [sampleQuestion(), next]))
    stand.draft = "In Lisbon"
    stand.show()
    let window = window(of: stand.view, height: 300)
    defer { window.close() }
    #expect(await wait(stand.view) { window.firstResponder is NSTextView })
    try press("\r", 36, in: window)
    try await Task.sleep(for: .milliseconds(50))
    #expect(stand.core.sent.isEmpty, "in the first second")

    await pastTheFirstSecond(stand.view)
    try press("\r", 36, in: window)
    #expect(await wait(stand.view) { stand.core.sent.count == 1 })
    #expect(stand.draft == "")
    stand.core.answer(.refused, reason: "why")
    #expect(await wait(stand.view) { stand.draft == "In Lisbon" })
    try press("\r", 36, in: window)
    #expect(await wait(stand.view) { stand.core.sent.count == 2 })
    stand.session.questions.removeFirst()
    stand.show()
    await pastTheFirstSecond(stand.view)
    try press("\r", 36, in: window)
    #expect(await wait(stand.view) { stand.core.sent.count == 3 })
    guard case .answer(let sent)? = stand.core.sent.last else {
      Issue.record("sent \(stand.core.sent)")
      return
    }
    #expect(sent.question == next.id)
    #expect(sent.options == [0])
    #expect(sent.text == nil)
  }

  /// A password never shows in the plain field: not when its question closes
  /// before the person sends it, and not when it comes back refused.
  @Test(arguments: [true, false])
  func aSecretStaysWithItsQuestion(_ sends: Bool) async throws {
    var secret = sampleQuestion()
    secret.secret = true
    let stand = Stand(sampleTask(.waiting, questions: [secret, choice("Yes")]))
    stand.draft = "hunter2"
    stand.show()
    let window = window(of: stand.view, height: 300)
    defer { window.close() }
    await pastTheFirstSecond(stand.view)
    if sends {
      try press("\r", 36, in: window)
      #expect(await wait(stand.view) { stand.core.sent.count == 1 })
    }
    stand.session.questions.removeFirst()
    stand.show()
    try await Task.sleep(for: .milliseconds(100))
    if sends { stand.core.answer(.refused, reason: "the question is not open") }
    try await Task.sleep(for: .milliseconds(100))
    #expect(stand.draft == "")
  }

  @Test func aSecretGoesWithAQuestionThatClosedBehindAnotherPage() async throws {
    var secret = sampleQuestion()
    secret.secret = true
    let stand = Stand(sampleTask(.working))
    stand.store.talk.picks[stand.session.id] = Picks(secret, draft: "")
    stand.draft = "hunter2"
    stand.show()
    let window = window(of: stand.view, height: 300)
    defer { window.close() }
    #expect(await wait(stand.view) { stand.draft.isEmpty })
    #expect(stand.store.talk.picks.isEmpty, "the next draft stays")
  }

  /// The person looks at another page before the answer.
  @Test func aPickOutlivesThePage() async throws {
    let question = choice("Keep", "Drop")
    let stand = Stand(sampleTask(.waiting, questions: [question]))
    var picks = Picks(question, draft: "", shown: .distantPast)
    picks.toggle(1)
    stand.store.talk.picks[stand.session.id] = picks
    stand.show()
    let window = window(of: stand.view, height: 300)
    defer { window.close() }
    #expect(await wait(stand.view) { window.firstResponder is NSTextView })
    try press("\r", 36, in: window)
    try await Task.sleep(for: .milliseconds(50))
    #expect(stand.core.sent.isEmpty, "in the first second of the page")
    await pastTheFirstSecond(stand.view)
    try press("\r", 36, in: window)
    #expect(await wait(stand.view) { stand.core.sent.count == 1 })
    guard case .answer(let sent)? = stand.core.sent.first else {
      Issue.record("sent \(stand.core.sent)")
      return
    }
    #expect(sent.options == [1])
  }

  @Test func theQuestionOfAStepIsAnswered() async throws {
    let question = choice("Keep", "Drop")
    let task = sampleTask(.working)
    let stand = Stand(task)
    stand.step = sampleStep(of: task, .waiting, questions: [question])
    stand.show()
    let window = window(of: stand.view, height: 300)
    defer { window.close() }
    await pastTheFirstSecond(stand.view)
    try press("\r", 36, in: window)
    #expect(await wait(stand.view) { stand.core.sent.count == 1 })
    guard case .answer(let sent)? = stand.core.sent.first else {
      Issue.record("sent \(stand.core.sent)")
      return
    }
    #expect(sent.question == question.id)
    #expect(sent.options == [0])
  }

  @Test func theQuestionOfTheAgentComesFirst() async throws {
    let question = choice("Keep", "Drop")
    let task = sampleTask(.waiting, questions: [question])
    let stand = Stand(task)
    stand.step = sampleStep(of: task, .waiting, questions: [choice("Yes")])
    stand.show()
    let window = window(of: stand.view, height: 300)
    defer { window.close() }
    #expect(
      await wait(stand.view) { stand.store.talk.picks[task.id]?.question.id == question.id })
  }

  /// What the person picked on an earlier visit is for its own question, also
  /// when the agent asked since.
  @Test func theQuestionOfAnEarlierVisitStays() async throws {
    let task = sampleTask(.waiting, questions: [choice("Yes")])
    let stand = Stand(task)
    let ofStep = choice("Keep", "Drop")
    stand.step = sampleStep(of: task, .waiting, questions: [ofStep])
    var picks = Picks(ofStep, draft: "", shown: .distantPast)
    picks.toggle(1)
    stand.store.talk.picks[task.id] = picks
    stand.show()
    let window = window(of: stand.view, height: 300)
    defer { window.close() }
    #expect(await wait(stand.view) { stand.store.talk.picks[task.id]?.shown != .distantPast })
    #expect(stand.store.talk.picks[task.id]?.question.id == ofStep.id)
    #expect(stand.store.talk.picks[task.id]?.picked == [1])
  }

  /// The agent asks while the person answers its step: the question that shows
  /// stays, with what they picked and wrote.
  @Test func theQuestionThatShowsStays() async throws {
    let question = choice("Keep", "Drop")
    let task = sampleTask(.working)
    let stand = Stand(task)
    stand.step = sampleStep(of: task, .waiting, questions: [question])
    stand.show()
    let window = window(of: stand.view, height: 300)
    defer { window.close() }
    await pastTheFirstSecond(stand.view)
    stand.draft = "Only the tests"
    stand.session.status = .waiting
    stand.session.questions = [choice("Yes")]
    stand.show()
    #expect(await wait(stand.view) { stand.store.openQuestionCount == 2 })
    try await Task.sleep(for: .milliseconds(50))
    #expect(stand.store.talk.picks[task.id]?.question.id == question.id)
    try press("\r", 36, in: window)
    #expect(await wait(stand.view) { stand.core.sent.count == 1 })
    guard case .answer(let sent)? = stand.core.sent.first else {
      Issue.record("sent \(stand.core.sent)")
      return
    }
    #expect(sent.question == question.id)
    #expect(sent.text == "Only the tests")
  }

  /// Nobody reads a message to an agent that ended, but its step can be
  /// paused.
  @Test func theFieldOfAnEndedAgentIsOnlyAButton() async throws {
    let task = sampleTask(.failed)
    let stand = Stand(task)
    stand.step = sampleStep(of: task, .working)
    stand.show()
    let window = window(of: stand.view, height: 300)
    defer { window.close() }
    try await Task.sleep(for: .milliseconds(100))
    #expect(!(window.firstResponder is NSTextView))
    try press("\u{1b}", 53, in: window)
    #expect(await wait(stand.view) { stand.core.sent.count == 1 })
    guard case .pauseTask? = stand.core.sent.first else {
      Issue.record("sent \(stand.core.sent)")
      return
    }
  }

  /// The renderer runs HTML and loads pictures: it must get the cleaned text.
  @Test func aTextIsDrawnCleaned() async {
    let view = NSHostingView(
      rootView: MarkdownBody("Before ![a cat](http://127.0.0.1:9/cat.png) after"))
    let window = window(of: view, height: 200)
    defer { window.close() }
    func texts(_ view: NSView) -> [String] {
      [(view as? NSTextView)?.string].compactMap(\.self) + view.subviews.flatMap(texts)
    }
    #expect(
      await wait(view) { texts(view).joined().contains("Before a cat after") }, "\(texts(view))")
  }
}
