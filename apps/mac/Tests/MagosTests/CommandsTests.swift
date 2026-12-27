import Foundation
import MagosProtocol
import Testing

@testable import Magos

private let (workspace, project) = (UUID(), UUID())
private let shop = StartPlace.repository("acme/shop", connector: "git")

@MainActor
@Test(arguments: [shop, .folder("Starts in an empty folder")])
func aStartNamesItsPlace(_ place: StartPlace) async throws {
  let core = FakeCore()
  let store = SessionStore(send: core.send)
  core.answer(.done, session: UUID())
  let start = store.start(" #23\n", workspace: workspace, project: project, at: place)
  #expect(await start?.value == nil)
  guard case .dispatch(let sent)? = core.sent.first else {
    Issue.record("no dispatch")
    return
  }
  let inShop = place == shop
  #expect(
    sent
      == Dispatch(
        id: sent.id, harness: "claude", prompt: "#23", workspace: workspace, project: project,
        repository: inShop ? "acme/shop" : nil, connector: inShop ? "git" : nil))
}

/// After a broken link the core answers `alreadyDone`, with the session.
@MainActor
@Test(arguments: [Outcome.done, .alreadyDone])
func aStartAsksTheWindowForItsTask(_ outcome: Outcome) async {
  let core = FakeCore()
  let store = SessionStore(send: core.send)
  let session = UUID()
  core.answer(outcome, session: session)
  let start = store.start("#23", workspace: workspace, project: nil, at: shop)
  #expect(store.starting)
  #expect(await start?.value == nil)
  #expect(store.request == session)
  #expect(!store.starting)
}

@MainActor
@Test func aRefusedStartGivesItsReason() async {
  let core = FakeCore()
  let store = SessionStore(send: core.send)
  core.answer(.refused, reason: "no Servo is online")
  let start = store.start("#23", workspace: workspace, project: nil, at: shop)
  #expect(await start?.value == "no Servo is online")
  #expect(store.request == nil)
  #expect(!store.starting)
}

@MainActor
@Test func spacesStartNothing() {
  let store = SessionStore(send: FakeCore().send)
  #expect(store.start(" \n ", workspace: workspace, project: nil, at: shop) == nil)
  #expect(store.start("#23", workspace: workspace, project: nil, at: .looking) == nil)
  #expect(!store.starting)
}

@MainActor
@Test func aSecondReturnStartsNothing() async {
  let core = FakeCore()
  let store = SessionStore(send: core.send)
  let first = store.start("#23", workspace: workspace, project: nil, at: shop)
  #expect(store.start("#23", workspace: workspace, project: nil, at: shop) == nil)
  core.answer(.done, session: UUID())
  _ = await first?.value
  #expect(core.sent.count == 1)
}

private let question = UUID()

@MainActor
@Test func anAnswerGoesOnce() async {
  let core = FakeCore()
  let store = SessionStore(send: core.send)
  let answer = Answer(id: UUID(), question: question, options: [0])
  let first = store.answer(answer)
  #expect(store.answer(Answer(id: UUID(), question: question, options: [1])) == nil)
  core.answer(.done)
  #expect(await first?.value == nil)
  #expect(core.sent == [.answer(answer)])
  // Until the question leaves the overview, its card takes no second answer.
  #expect(store.answer(answer) == nil)
}

@MainActor
@Test func alreadyAnsweredIsNoRefusal() async {
  let core = FakeCore()
  let store = SessionStore(send: core.send)
  let answer = Answer(id: UUID(), question: question, options: [0])
  core.answer(.refused, reason: "why")
  #expect(await store.answer(answer)?.value == "why")
  core.answer(.alreadyAnswered)
  #expect(await store.answer(answer)?.value == nil)
  #expect(core.sent.count == 2)
}
