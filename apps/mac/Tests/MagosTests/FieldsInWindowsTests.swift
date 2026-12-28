import AppKit
import MagosProtocol
import SwiftUI
import Testing

@testable import Magos

enum Shown: CaseIterable { case message, picksOnly, secret }

/// The fields in real windows, one at a time: the focus of one window can take
/// away that of another.
@MainActor @Suite(.serialized)
struct FieldsInWindows {
  /// SwiftUI can keep the action of `onSubmit` from before a change of the
  /// stores: Return must send the place that the line shows now, not the one
  /// from when the person began to write.
  @Test func returnSendsThePlaceOfNow() async throws {
    let core = FakeCore()
    let store = SessionStore(send: core.send)
    var lists: [CheckedContinuation<(CommandResult, Data), Never>] = []
    let workspaces = WorkspaceStore(
      send: core.send, fetch: { _ in await withCheckedContinuation { lists.append($0) } })
    let grant = Grant(id: UUID(), connector: "git", resource: "acme/shop", hint: "")
    let project = Project(id: UUID(), name: "Shop", grants: [grant])
    let workspace = Workspace(id: UUID(), name: "Work", grants: [], projects: [project])
    let git = Connector(
      id: "git", title: "Git", many: "an organization", one: "a repository", list: true)
    workspaces.replace([workspace], connectors: [git])
    store.replace(Overview(sessions: []), stored: 0, servos: [])
    store.linked = true
    let places = WindowPlaces(workspaces: workspaces, sessions: store, defaults: MemoryDefaults())

    let view = NSHostingView(
      rootView: StartField(
        agent: project.allAgents[0], workspace: workspace.id, project: project.id,
        workspaces: workspaces, store: store, places: places))
    let window = NSWindow(
      contentRect: NSRect(x: 0, y: 0, width: 700, height: 200), styleMask: .titled,
      backing: .buffered, defer: false)
    window.isReleasedWhenClosed = false
    window.contentView = view
    defer { window.close() }

    /// Lets SwiftUI and the tasks run until the condition holds, at most 5 s.
    func wait(_ condition: () -> Bool) async -> Bool {
      for _ in 0..<500 where !condition() {
        view.layoutSubtreeIfNeeded()
        try? await Task.sleep(for: .milliseconds(10))
      }
      return condition()
    }
    func answer(_ outcome: Outcome, _ list: String) {
      lists.removeFirst().resume(
        returning: (CommandResult(id: UUID(), outcome: outcome), Data(list.utf8)))
    }

    #expect(await wait { window.firstResponder is NSTextView && lists.count == 1 })
    answer(.unavailable, "")
    #expect(await wait { workspaces.resources["git"]?.failure != nil })
    (window.firstResponder as? NSTextView)?.insertText(
      "#23", replacementRange: NSRange(location: NSNotFound, length: 0))
    #expect(await wait { places[draft: project.id] == "#23" })
    // The Servo connects, and the list comes.
    store.replace(Overview(sessions: []), stored: 0, servos: [UUID()])
    try #require(await wait { lists.count == 1 })
    answer(.done, "acme/shop\n")
    #expect(await wait { workspaces.resources["git"]?.paths == ["acme/shop"] })
    try await Task.sleep(for: .milliseconds(100))

    try press("\r", 36, in: window)
    #expect(await wait { !core.sent.isEmpty })
    guard case .dispatch(let sent)? = core.sent.first else {
      Issue.record("no dispatch")
      return
    }
    #expect(sent.prompt == "#23")
    #expect(sent.repository == "acme/shop")
  }

  /// What stands over the field changes while the page is open, and the person
  /// writes on with no click.
  @Test(arguments: Shown.allCases, Shown.allCases)
  func theFieldThatComesHasTheFocus(_ before: Shown, _ after: Shown) async throws {
    func task(_ shown: Shown) -> TaskSummary {
      switch shown {
      case .message: return sampleTask(.working)
      case .picksOnly:
        let choice = Choice(
          options: [Option(label: "Yes", description: "", recommended: true)], multiple: false,
          freeText: false)
        var question = sampleQuestion()
        question.form = .choice(choice)
        return sampleTask(.waiting, questions: [question])
      case .secret:
        var question = sampleQuestion()
        question.secret = true
        return sampleTask(.waiting, questions: [question])
      }
    }
    func field(_ shown: Shown) -> TaskField {
      TaskField(task: task(shown), store: SessionStore(), draft: .constant(""), maxHeight: 200)
    }
    let view = NSHostingView(rootView: field(before))
    let window = NSWindow(
      contentRect: NSRect(x: 0, y: 0, width: 700, height: 300), styleMask: .titled,
      backing: .buffered, defer: false)
    window.isReleasedWhenClosed = false
    window.contentView = view
    defer { window.close() }

    func settles(_ shown: Shown) async -> Bool {
      for _ in 0..<200 {
        view.layoutSubtreeIfNeeded()
        if window.firstResponder is NSTextView != (shown == .picksOnly) { return true }
        try? await Task.sleep(for: .milliseconds(10))
      }
      return false
    }
    #expect(await settles(before), "at first")
    try await Task.sleep(for: .milliseconds(50))
    view.rootView = field(after)
    try await Task.sleep(for: .milliseconds(50))
    #expect(await settles(after), "after the change")
  }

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
    let window = NSWindow(
      contentRect: NSRect(x: 0, y: 0, width: 700, height: 300), styleMask: .titled,
      backing: .buffered, defer: false)
    window.isReleasedWhenClosed = false
    window.contentView = view
    defer { window.close() }
    func wait(_ condition: () -> Bool) async -> Bool {
      for _ in 0..<200 where !condition() {
        view.layoutSubtreeIfNeeded()
        try? await Task.sleep(for: .milliseconds(10))
      }
      return condition()
    }
    func keys() async throws {
      for (characters, code) in [("\r", UInt16(36)), ("\u{1b}", 53)] {
        #expect(await wait { window.firstResponder is NSTextView })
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

  /// The entry of an answer can come before its result: its text is no draft
  /// for the next question.
  @Test func theTextOfAnAnswerIsNotForTheNextQuestion() async throws {
    let core = FakeCore()
    let store = SessionStore(send: core.send)
    store.linked = true
    var next = sampleQuestion()
    next.form = .choice(
      Choice(
        options: [Option(label: "Yes", description: "", recommended: true)], multiple: false,
        freeText: true))
    var session = sampleTask(.waiting, questions: [sampleQuestion(), next]).steps[0]
    var draft = "In Lisbon"
    func field() -> TaskField {
      store.replace(Overview(sessions: [session]), stored: 0, servos: [])
      return TaskField(
        task: taskSummaries([session])[0], store: store,
        draft: Binding(get: { draft }, set: { draft = $0 }), maxHeight: 200)
    }
    let view = NSHostingView(rootView: field())
    let window = NSWindow(
      contentRect: NSRect(x: 0, y: 0, width: 700, height: 300), styleMask: .titled,
      backing: .buffered, defer: false)
    window.isReleasedWhenClosed = false
    window.contentView = view
    defer { window.close() }
    func rest(_ ms: Int) async throws {
      for _ in 0..<ms / 10 {
        view.layoutSubtreeIfNeeded()
        try await Task.sleep(for: .milliseconds(10))
      }
    }

    // A card takes no Return in its first second.
    try await rest(1100)
    try press("\r", 36, in: window)
    try await rest(50)
    #expect(core.sent.count == 1)
    session.questions.removeFirst()
    view.rootView = field()
    try await rest(1100)
    #expect(draft == "")
    core.answer(.done)
    try press("\r", 36, in: window)
    try await rest(50)
    guard core.sent.count == 2, case .answer(let sent) = core.sent[1] else {
      Issue.record("sent \(core.sent)")
      return
    }
    #expect(sent.question == next.id)
    #expect(sent.options == [0])
    #expect(sent.text == nil)
  }

  /// Half of the page, not of what the question leaves over it: that is a
  /// third, and options hide with room above them.
  @Test func aLongQuestionTakesHalfOfThePage() async throws {
    var question = sampleQuestion()
    question.form = .choice(
      Choice(
        options: (1...30).map { Option(label: "\($0)", description: "", recommended: false) },
        multiple: false, freeText: true))
    let page = TaskPage(
      task: sampleTask(.waiting, questions: [question]), store: SessionStore(),
      draft: .constant(""))
    let view = NSHostingView(rootView: page)
    let window = NSWindow(
      contentRect: NSRect(x: 0, y: 0, width: 700, height: 800), styleMask: .borderless,
      backing: .buffered, defer: false)
    window.isReleasedWhenClosed = false
    window.contentView = view
    defer { window.close() }
    func scroll(_ view: NSView) -> NSScrollView? {
      view as? NSScrollView ?? view.subviews.lazy.compactMap(scroll).first
    }
    for _ in 0..<50 {
      view.layoutSubtreeIfNeeded()
      try await Task.sleep(for: .milliseconds(10))
    }
    #expect(scroll(view)?.frame.height == 400)
  }

  /// A reply is seen on its page, and not in a window behind another one.
  @Test(arguments: [true, false])
  func thePageSeesAReply(_ active: Bool) async throws {
    let task = sampleTask(.waiting)
    let store = SessionStore(
      read: { (CommandResult(id: $0.id, outcome: .done), []) }, defaults: MemoryDefaults())
    store.replace(Overview(sessions: task.steps), stored: 9, servos: [])
    let page = TaskPage(task: task, store: store, draft: .constant(""))
    let view = NSHostingView(rootView: page.environment(\.appearsActive, active))
    let window = NSWindow(
      contentRect: NSRect(x: 0, y: 0, width: 700, height: 400), styleMask: .borderless,
      backing: .buffered, defer: false)
    window.isReleasedWhenClosed = false
    window.contentView = view
    defer { window.close() }
    for _ in 0..<30 {
      view.layoutSubtreeIfNeeded()
      try await Task.sleep(for: .milliseconds(10))
    }
    #expect(store.talk.talk != nil)
    #expect(store.asks(task) == !active)
  }

  private func press(_ characters: String, _ code: UInt16, in window: NSWindow) throws {
    let event = try #require(
      NSEvent.keyEvent(
        with: .keyDown, location: .zero, modifierFlags: [], timestamp: 0,
        windowNumber: window.windowNumber, context: nil, characters: characters,
        charactersIgnoringModifiers: characters, isARepeat: false, keyCode: code))
    window.sendEvent(event)
  }
}
