import Foundation
import MagosProtocol
import Testing

@testable import Magos

private let task = UUID()

@Test func aReplyIsNewUntilItIsSeen() {
  var replies = SeenReplies(defaults: MemoryDefaults())
  #expect(!replies.holds(task))
  replies.see(task, at: 9)
  #expect(replies.holds(task))
  replies.reply(task, at: 12)
  #expect(!replies.holds(task))
  replies.see(task, at: 12)
  #expect(replies.holds(task))
}

@Test func theMarksOutliveTheApp() {
  let defaults = MemoryDefaults()
  var replies = SeenReplies(defaults: defaults)
  replies.see(task, at: 9)
  #expect(SeenReplies(defaults: defaults).marks == [task: 9])
  #expect(SeenReplies(defaults: defaults).holds(task))
  replies.keep(only: [])
  #expect(SeenReplies(defaults: defaults).marks == [:])
}

/// The replies as the store follows them.
@MainActor
struct RepliesOfTheStore {
  private let defaults = MemoryDefaults()

  private func turnEnded(_ seq: Int, _ task: TaskSummary, session: UUID? = nil) -> LogEntry {
    LogEntry(
      seq: seq, at: seq, servo: task.agent.servo, session: session ?? task.id,
      body: .turnEnded(TurnEnded()))
  }

  private func show(_ tasks: [TaskSummary], in store: SessionStore, stored: Int) {
    store.replace(Overview(sessions: tasks.flatMap(\.steps)), stored: stored, servos: [])
  }

  @Test func aLiveReplyIsNewUntilItIsSeen() {
    let store = SessionStore(defaults: defaults)
    let task = sampleTask(.working)
    show([task], in: store, stored: 8)
    #expect(store.take(turnEnded(9, task)))
    var now: TaskSummary { store.openTasks[0] }
    #expect(now.replied && store.asks(now))
    store.see(now)
    #expect(!store.asks(now))
    #expect(store.seen == [task.id])
    #expect(store.take(turnEnded(10, task)))
    #expect(store.asks(now))
    #expect(store.seen.isEmpty)
  }

  @Test func theEndOfAStepIsNoReply() {
    let store = SessionStore(defaults: defaults)
    let agent = sampleTask(.waiting).agent
    var step = sampleTask(.working).agent
    step.task = agent.id
    let task = taskSummaries([agent, step])[0]
    show([task], in: store, stored: 8)
    store.see(taskSummaries([agent])[0])
    #expect(store.take(turnEnded(9, task, session: step.id)))
    #expect(store.openTasks[0].replied)
    #expect(!store.asks(store.openTasks[0]))
    #expect(store.take(turnEnded(10, task)))
    #expect(store.asks(store.openTasks[0]))
  }

  @Test(arguments: [true, false])
  func aReplyWhileTheAppWasClosedIsNew(_ replied: Bool) async {
    let task = sampleTask(.waiting)
    let first = SessionStore(defaults: defaults)
    show([task], in: first, stored: 9)
    first.see(task)

    var reads: [ReadTask] = []
    let entries = replied ? [turnEnded(12, task)] : []
    let second = SessionStore(
      read: {
        reads.append($0)
        return (CommandResult(id: $0.id, outcome: .done), entries)
      }, defaults: defaults)
    show([task, sampleTask(.waiting)], in: second, stored: 20)
    #expect(!second.asks(task), "until the read ends")
    for _ in 0..<20 { await Task.yield() }
    #expect(reads.map(\.task) == [task.id], "a task with no mark is new without a read")
    #expect(reads.map(\.after) == [9])
    #expect(second.asks(task) == replied)
  }

  /// Its reply shows only once the person goes on with the task.
  @Test func aReplyOfAPausedTaskIsNew() async {
    let task = sampleTask(.waiting, paused: true)
    var marks = SeenReplies(defaults: defaults)
    marks.see(task.id, at: 9)
    let store = SessionStore(
      read: { [entry = turnEnded(12, task)] in
        (CommandResult(id: $0.id, outcome: .done), [entry])
      }, defaults: defaults)
    show([task], in: store, stored: 20)
    for _ in 0..<20 { await Task.yield() }
    for (seq, body) in [
      (21, EventBody.taskContinued(TaskContinued(command: UUID()))),
      (22, .continued(Continued(command: UUID()))),
    ] {
      let entry = LogEntry(seq: seq, at: seq, servo: nil, session: task.id, body: body)
      #expect(store.take(entry))
    }
    #expect(store.openTasks[0].replied)
    #expect(store.asks(store.openTasks[0]))
  }

  @Test func aTaskThatIsGoneLosesItsMark() {
    let store = SessionStore(defaults: defaults)
    let task = sampleTask(.waiting)
    show([task], in: store, stored: 9)
    store.see(task)
    #expect(SeenReplies(defaults: defaults).marks == [task.id: 9])
    show([], in: store, stored: 10)
    #expect(SeenReplies(defaults: defaults).marks == [:])
  }

  @Test func aQuestionAsksAlsoWhenSeen() {
    let store = SessionStore(defaults: defaults)
    let task = sampleTask(.waiting, questions: [sampleQuestion()])
    show([task], in: store, stored: 9)
    store.see(task)
    #expect(store.asks(task))
    #expect(!task.replied)
    #expect(!store.asks(sampleTask(.working)))
    #expect(!store.asks(sampleTask(.waiting, paused: true)))
  }

  @Test func aTaskThatFinishesAsksNothing() async {
    let core = FakeCore()
    let store = SessionStore(send: core.send, defaults: defaults)
    let task = sampleTask(.waiting, questions: [sampleQuestion()])
    show([task], in: store, stored: 9)
    core.answer(.done)
    await store.finish(task)
    #expect(!store.asks(task))
    #expect(store.waitingCount == 0)
    #expect(store.openQuestionCount == 0)
    #expect(store.quiet == [task.id])
  }

  @Test func theTrayCountsWhatAsks() {
    let store = SessionStore(defaults: defaults)
    let seen = sampleTask(.waiting)
    show(
      [sampleTask(.waiting, questions: [sampleQuestion()]), sampleTask(.waiting), seen],
      in: store, stored: 9)
    #expect(store.waitingCount == 3)
    store.see(seen)
    #expect(store.waitingCount == 2)
  }
}
