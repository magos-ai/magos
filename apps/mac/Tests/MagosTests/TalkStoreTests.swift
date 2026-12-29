import Foundation
import MagosProtocol
import Testing

@testable import Magos

/// The reads of the store, each one answered when the test says so.
@MainActor
private final class FakeReads {
  private(set) var sent: [ReadTask] = []
  private var waiting: [CheckedContinuation<(CommandResult, [LogEntry]), Never>] = []

  func read(_ read: ReadTask) async -> (CommandResult, [LogEntry]) {
    sent.append(read)
    return await withCheckedContinuation { waiting.append($0) }
  }

  /// Waits until the store has sent `count` reads.
  func arrived(_ count: Int) async {
    while sent.count < count { await Task.yield() }
  }

  /// Answers the read number `index`, counted from 0. A read keeps its place.
  func answer(_ index: Int, _ entries: [LogEntry], refused: String? = nil) {
    let outcome: Outcome = refused == nil ? .done : .refused
    waiting[index].resume(
      returning: (CommandResult(id: sent[index].id, outcome: outcome, reason: refused), entries))
  }
}

private func entry(_ seq: Int, _ task: UUID) -> LogEntry {
  LogEntry(
    seq: seq, at: seq, servo: nil, session: task, body: .text(AgentText(text: "Text \(seq)")))
}

extension TalkStore {
  fileprivate var numbers: [Int]? { talk?.rows.map(\.id) }
}

@MainActor
@Test func aLiveEntryWaitsForTheRead() async {
  let (reads, task) = (FakeReads(), UUID())
  let store = TalkStore(read: reads.read)
  let read = store.open(task)
  await reads.arrived(1)
  store.take(entry(5, task))
  #expect(store.numbers == nil)
  reads.answer(0, (1...4).map { entry($0, task) })
  await read?.value
  #expect(reads.sent.map(\.task) == [task])
  #expect(reads.sent.map(\.after) == [0])
  #expect(store.numbers == [1, 2, 3, 4, 5])
  store.take(entry(6, task))
  #expect(store.numbers == [1, 2, 3, 4, 5, 6])
}

@MainActor
@Test func anEntryInBothShowsOnce() async {
  let (reads, task) = (FakeReads(), UUID())
  let store = TalkStore(read: reads.read)
  let read = store.open(task)
  await reads.arrived(1)
  store.take(entry(5, task))
  reads.answer(0, (1...5).map { entry($0, task) })
  await read?.value
  #expect(store.numbers == [1, 2, 3, 4, 5])
}

@MainActor
@Test func aBrokenLinkLosesNothing() async {
  let (reads, task) = (FakeReads(), UUID())
  let store = TalkStore(read: reads.read)
  let first = store.open(task)
  await reads.arrived(1)
  reads.answer(0, (1...3).map { entry($0, task) })
  await first?.value

  let second = store.reload()
  await reads.arrived(2)
  #expect(reads.sent.map(\.after) == [0, 3])
  store.take(entry(7, task))
  #expect(store.numbers == [1, 2, 3], "7 would hide the missed ones")
  reads.answer(1, (4...7).map { entry($0, task) })
  await second?.value
  #expect(store.numbers == [1, 2, 3, 4, 5, 6, 7])
}

/// The link can end between the result of a read and the turn that takes it.
/// Without a new read, a live entry after the reconnect would hide the missed
/// ones for good.
@MainActor
@Test func aLinkThatEndsWithTheResultReadsAgain() async {
  let (reads, task) = (FakeReads(), UUID())
  let store = TalkStore(read: reads.read)
  let first = store.open(task)
  await reads.arrived(1)
  store.take(entry(5, task))
  // The link sends a read that waits again by itself, so these make one read.
  #expect(store.reload() == nil)
  #expect(store.reload() == nil)
  reads.answer(0, (1...3).map { entry($0, task) })
  while reads.sent.count < 2, store.numbers == nil { await Task.yield() }
  for _ in 0..<20 { await Task.yield() }
  #expect(reads.sent.map(\.after) == [0, 3])
  store.take(entry(7, task))
  guard reads.sent.count == 2 else { return }
  reads.answer(1, (4...7).map { entry($0, task) })
  await first?.value
  #expect(store.numbers == [1, 2, 3, 4, 5, 6, 7])
}

@MainActor
@Test func aSecondTaskTakesNothingOfTheFirst() async {
  let (reads, a, b) = (FakeReads(), UUID(), UUID())
  let store = TalkStore(read: reads.read)
  let first = store.open(a)
  await reads.arrived(1)
  let second = store.open(b)
  await reads.arrived(2)
  store.take(entry(3, a))
  reads.answer(0, [entry(1, a)])
  await first?.value
  #expect(store.talk == nil)
  reads.answer(1, [entry(2, b)])
  await second?.value
  #expect(store.task == b)
  #expect(store.numbers == [2])

  let third = store.open(a)
  #expect(store.talk == nil)
  await reads.arrived(3)
  #expect(reads.sent[2].after == 0)
  reads.answer(2, [entry(1, a)])
  await third?.value
  #expect(store.numbers == [1])
}

@MainActor
@Test func openingTheSameTaskReadsOnce() async {
  let (reads, task) = (FakeReads(), UUID())
  let store = TalkStore(read: reads.read)
  let read = store.open(task)
  #expect(store.open(task) == nil)
  await reads.arrived(1)
  reads.answer(0, [])
  await read?.value
  #expect(store.open(task) == nil)
  #expect(store.numbers == [])
  #expect(reads.sent.count == 1)
}

@MainActor
@Test func aRefusedReadSaysWhy() async {
  let (reads, task) = (FakeReads(), UUID())
  let store = TalkStore(read: reads.read)
  let first = store.open(task)
  await reads.arrived(1)
  reads.answer(0, [], refused: "The core knows no such task.")
  await first?.value
  #expect(store.refusal == "The core knows no such task.")
  #expect(store.talk == nil)
  store.take(entry(1, task))
  #expect(store.talk == nil, "the entries before it are not here")

  // Another open of the page tries again.
  let second = store.open(task)
  #expect(store.refusal == nil)
  await reads.arrived(2)
  reads.answer(1, [entry(1, task)])
  await second?.value
  #expect(store.numbers == [1])
}

/// The store hands on the live entries, and the end of the link.
@MainActor
@Test func theStoreHandsOnTheEntriesOfTheOpenTask() async {
  let (reads, task) = (FakeReads(), UUID())
  let store = SessionStore(read: reads.read)
  store.replace(Overview(sessions: []), stored: 1, servos: [])
  store.linked = true
  let read = store.talk.open(task)
  await reads.arrived(1)
  reads.answer(0, [entry(1, task)])
  await read?.value
  #expect(store.take(entry(2, task)))
  #expect(store.take(entry(3, UUID())))
  #expect(store.talk.numbers == [1, 2])

  store.linked = false
  await reads.arrived(2)
  #expect(reads.sent.map(\.after) == [0, 2])
  reads.answer(1, [])
  for _ in 0..<20 { await Task.yield() }
  // The ends of a link that did not come back read nothing.
  store.linked = false
  for _ in 0..<20 { await Task.yield() }
  #expect(reads.sent.count == 2)
}

private func started(_ seq: Int, _ step: UUID, of task: UUID) -> LogEntry {
  let body = Dispatched(
    command: UUID(), servo: UUID(), harness: "codex", prompt: "Review it", task: task)
  return LogEntry(seq: seq, at: seq, servo: nil, session: step, body: .dispatched(body))
}

@MainActor
@Test func theTalkOfAStepFollowsLive() async {
  let (reads, task, step) = (FakeReads(), UUID(), UUID())
  let store = TalkStore(read: reads.read)
  let read = store.open(task)
  await reads.arrived(1)
  // The store does not know yet that this one is a step of the task.
  store.take(entry(4, step))
  store.take(entry(5, UUID()))
  reads.answer(0, [entry(1, task), started(2, step, of: task), entry(3, step)])
  await read?.value
  store.take(entry(6, step))
  store.take(entry(7, UUID()))
  #expect(store.steps.keys.map(\.self) == [step])
  #expect(store.steps[step]?.rows.map(\.id) == [2, 3, 4, 6])
  #expect(store.talk?.rows.map(\.body) == [.text("Text 1"), .step(step)])
  #expect(store.talk?.last == 6)
}

@MainActor
@Test func aStepThatStartsLiveGetsATalk() async {
  let (reads, task, step) = (FakeReads(), UUID(), UUID())
  let store = TalkStore(read: reads.read)
  let read = store.open(task)
  await reads.arrived(1)
  reads.answer(0, [entry(1, task)])
  await read?.value
  store.take(started(2, step, of: task))
  store.take(started(3, UUID(), of: UUID()))
  store.take(entry(4, step))
  #expect(store.steps.keys.map(\.self) == [step])
  #expect(store.steps[step]?.rows.map(\.id) == [2, 4])
  #expect(store.numbers == [1, 2])
}

@MainActor
@Test func aReloadKeepsTheTalkOfAStep() async {
  let (reads, task, step) = (FakeReads(), UUID(), UUID())
  let store = TalkStore(read: reads.read)
  let first = store.open(task)
  await reads.arrived(1)
  reads.answer(0, [entry(1, task), started(2, step, of: task)])
  await first?.value
  let second = store.reload()
  await reads.arrived(2)
  #expect(reads.sent.map(\.after) == [0, 2])
  #expect(store.steps[step]?.rows.map(\.id) == [2])
  reads.answer(1, [entry(3, step)])
  await second?.value
  #expect(store.steps[step]?.rows.map(\.id) == [2, 3])
}

@MainActor
@Test func anotherTaskHasNoStepsOfTheFirst() async {
  let (reads, task, step) = (FakeReads(), UUID(), UUID())
  let store = TalkStore(read: reads.read)
  let first = store.open(task)
  await reads.arrived(1)
  reads.answer(0, [started(1, step, of: task)])
  await first?.value
  #expect(store.steps.count == 1)
  let second = store.open(UUID())
  #expect(store.steps.isEmpty)
  await reads.arrived(2)
  store.take(entry(3, step))
  reads.answer(1, [])
  await second?.value
  #expect(store.steps.isEmpty)
}
