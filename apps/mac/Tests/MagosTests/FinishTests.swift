import Foundation
import MagosProtocol
import Testing

@testable import Magos

/// The commands that go on with a paused task, and the finish of a task.
@MainActor
final class FinishTests {
  private let core = FakeCore()
  private let store: SessionStore
  private let paused = sampleTask(.waiting, paused: true)

  init() {
    store = SessionStore(send: core.send)
    store.linked = true
  }

  /// The commands that went out, as "send", "answer", "continue <task>" and
  /// "cancel <session>".
  private var sent: [String] {
    core.sent.map {
      switch $0 {
      case .send: "send"
      case .answer: "answer"
      case .continueTask(let m): "continue \(m.task)"
      case .cancel(let m): "cancel \(m.session)"
      default: "\($0)"
      }
    }
  }

  private func show(_ task: TaskSummary) {
    store.replace(Overview(sessions: task.steps), stored: 0, servos: [])
  }

  @Test func aMessageToAPausedTaskGoesOnWithIt() async {
    core.answer(.done)
    core.answer(.done)
    #expect(await store.say("use the old one", to: paused)?.value == nil)
    #expect(sent == ["send", "continue \(paused.id)"])
  }

  @Test(arguments: [Outcome.done, .alreadyAnswered])
  func anAnswerToAPausedTaskGoesOnWithIt(_ outcome: Outcome) async {
    core.answer(outcome)
    core.answer(.done)
    let answer = Answer(id: UUID(), question: UUID(), options: [0])
    #expect(await store.answer(answer, of: paused)?.value == nil)
    #expect(sent == ["answer", "continue \(paused.id)"])
  }

  @Test func aRefusedMessageLeavesThePause() async {
    core.answer(.refused, reason: "why")
    #expect(await store.say("use the old one", to: paused)?.value == "why")
    core.answer(.refused, reason: "why")
    let answer = Answer(id: UUID(), question: UUID(), options: [0])
    #expect(await store.answer(answer, of: paused)?.value == "why")
    #expect(sent == ["send", "answer"])
  }

  @Test func aFinishCancelsEachOpenStep() async {
    let id = UUID()
    func step(_ session: UUID, _ status: Status, at: Int) -> Session {
      Session(
        id: session, servo: UUID(), harness: "claude", status: status, connected: true,
        questions: [], title: "#23", startedAt: at, task: id)
    }
    let second = UUID()
    let task = taskSummaries([step(id, .done, at: 0), step(second, .waiting, at: 1)])[0]
    core.answer(.done)
    await store.finish(task)
    #expect(sent == ["cancel \(second)"])
  }

  /// An agent that still ran would read the end of its step.
  @Test func theFinishCancelsTheAgentFirst() async {
    let agent = sampleTask(.waiting)
    var step = sampleStep(of: agent, .waiting)
    // The clock of the core went back.
    step.startedAt = -1
    let task = agent.with(step)
    show(task)
    core.answer(.done)
    core.answer(.done)
    await store.finish(task)
    #expect(sent == ["cancel \(agent.id)", "cancel \(step.id)"])
  }

  /// The agent can start a step until the core has its cancel.
  @Test func aFinishCancelsAStepThatStartsMeanwhile() async {
    let agent = sampleTask(.waiting)
    let step = sampleStep(of: agent, .working)
    show(agent)
    async let finished: Void = store.finish(agent)
    while sent.isEmpty { await Task.yield() }
    show(agent.with(step))
    core.answer(.done)
    core.answer(.done)
    await finished
    #expect(sent == ["cancel \(agent.id)", "cancel \(step.id)"])
  }

  /// A background job woke the agent while the menu was open.
  @Test func aFinishStopsNoTurn() async {
    let id = paused.id
    var replied = paused.steps[0]
    (replied.paused, replied.taskPaused) = (nil, nil)
    var working = replied
    working.status = .working
    show(taskSummaries([working])[0])
    await store.finish(taskSummaries([replied])[0])
    #expect(sent.isEmpty)
    #expect(!store.finishing.contains(id))
  }

  /// The task was paused while the menu was open.
  @Test func aFinishTakesOffAPauseThatTheMenuDidNotKnow() async {
    var replied = paused.steps[0]
    (replied.paused, replied.taskPaused) = (nil, nil)
    show(paused)
    core.answer(.done)
    core.answer(.done)
    await store.finish(taskSummaries([replied])[0])
    #expect(sent == ["cancel \(paused.id)", "continue \(paused.id)"])
  }

  /// The pause would stay on the task after its end.
  @Test func aTaskThatFinishesTakesNoPause() async {
    let task = sampleTask(.waiting)
    show(task)
    #expect(store.canPause(task))
    core.answer(.done)
    await store.finish(task)
    #expect(!store.canPause(task))
  }

  @Test func aFinishOfAPausedTaskTakesThePauseOff() async {
    core.answer(.done)
    core.answer(.done)
    await store.finish(paused)
    #expect(sent == ["cancel \(paused.id)", "continue \(paused.id)"])
  }

  @Test func finishingLastsUntilTheEnd() async {
    let task = sampleTask(.waiting)
    show(task)
    core.answer(.done)
    await store.finish(task)
    #expect(store.title(task) == "Finishing…")
    // A new welcome, as after a broken link, keeps it.
    show(task)
    #expect(store.title(task) == "Finishing…")
    let end = LogEntry(
      seq: 1, at: 1, servo: task.steps[0].servo, session: task.id,
      body: .ended(Ended(outcome: .done, text: "")))
    #expect(store.take(end))
    let ended = taskSummaries(store.overview.sessions)[0]
    #expect(store.title(ended) == "Done")
    #expect(store.finishing.isEmpty)
  }

  @Test func aRefusedFinishSaysWhy() async {
    // The badge of the Dock has no view that follows the store.
    var told: [Set<UUID>] = []
    store.changed.append { [store] _ in told.append(store.finishing) }
    core.answer(.refused, reason: "why")
    await store.finish(paused)
    #expect(told == [[paused.id], []])
    #expect(sent == ["cancel \(paused.id)"])
    #expect(store.finishing.isEmpty)
    #expect(store.taskRefusals == [paused.id: "why"])
  }

  /// The cancel went, and the pause stayed: the task would say "Finishing…"
  /// for good.
  @Test func aRefusedWayOnEndsTheFinish() async {
    core.answer(.done)
    core.answer(.unavailable)
    await store.finish(paused)
    #expect(store.finishing.isEmpty)
    #expect(store.taskRefusals == [paused.id: "The core did not change the task."])
  }

  @Test func onlyATaskAtRestCanFinish() async {
    #expect(!store.canFinish(sampleTask(.working)))
    #expect(!store.canFinish(sampleTask(.starting)))
    let replied = sampleTask(.waiting)
    #expect(store.canFinish(replied))
    #expect(store.canFinish(sampleTask(.waiting, questions: [sampleQuestion()])))
    #expect(store.canFinish(sampleTask(.working, paused: true)))
    for status in [Status.done, .failed, .cancelled, .lost] {
      #expect(!store.canFinish(sampleTask(status)))
    }
    show(replied)
    core.answer(.done)
    await store.finish(replied)
    #expect(!store.canFinish(replied))
    store.linked = false
    #expect(!store.canFinish(sampleTask(.waiting)))
  }
}
