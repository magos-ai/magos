import Foundation
import MagosProtocol
import Testing

@testable import Magos

private let question = Question(
  id: UUID(), header: "", text: "Merge it?", form: .text(FreeText()), secret: false,
  attachments: [], callId: nil)

private func overview(_ status: Status, paused: Bool? = nil) -> Overview {
  Overview(sessions: [
    Session(
      id: UUID(uuidString: "01a23626-0000-7000-8000-000000000001")!, servo: UUID(),
      harness: "claude", status: status, connected: true, questions: [question],
      lastStep: nil, title: "Fix the login bug", model: nil, startedAt: 0, endedAt: nil,
      workspace: nil, agent: nil, paused: paused)
  ])
}

private func posted(_ actions: Notices.Actions) -> [UUID] {
  actions.post.map(\.question.id)
}

/// A read of the settings before the first welcome keeps the questions that
/// an earlier run posted, and their notifications.
@Test func readBeforeTheFirstWelcome() {
  var notices = Notices(posted: [question.id.uuidString])
  #expect(notices.read(allowed: true).remove.isEmpty)
  #expect(notices.posted == [question.id.uuidString])
  #expect(!notices.update(overview(.waiting)).read)
  #expect(posted(notices.read(allowed: true)).isEmpty)
}

/// A new question waits for the read of the settings that it started, also
/// when another entry comes first.
@Test func newQuestionWaitsForItsRead() {
  var notices = Notices(posted: [])
  _ = notices.update(overview(.working))
  _ = notices.read(allowed: true)
  #expect(notices.update(overview(.waiting)).read)
  #expect(posted(notices.update(overview(.waiting))).isEmpty)
  #expect(posted(notices.read(allowed: true)) == [question.id])
  #expect(posted(notices.update(overview(.waiting))).isEmpty)
  #expect(posted(notices.read(allowed: true)).isEmpty)
}

/// A post that failed is posted again after the person allows notifications.
@Test func failedPostIsPostedAgain() {
  var notices = Notices(posted: [])
  _ = notices.update(overview(.waiting))
  #expect(posted(notices.read(allowed: true)) == [question.id])
  notices.failed(question.id.uuidString)
  #expect(!notices.posted.contains(question.id.uuidString))
  #expect(notices.update(overview(.waiting)).read)
  #expect(posted(notices.read(allowed: false)).isEmpty)
  #expect(posted(notices.read(allowed: true)) == [question.id])
}

/// A question whose post failed after its session stopped waiting, and that
/// is posted again when the session waits again, goes again when it stops.
@Test func repostedQuestionGoesAgain() {
  var notices = Notices(posted: [])
  _ = notices.update(overview(.waiting))
  _ = notices.read(allowed: true)
  _ = notices.update(overview(.lost))
  notices.failed(question.id.uuidString)
  _ = notices.update(overview(.waiting))
  #expect(posted(notices.read(allowed: true)) == [question.id])
  #expect(notices.update(overview(.lost)).remove == [question.id.uuidString])
}

/// The notification of a question goes when its session stops waiting, once
/// while the question stays, and the question is not posted again.
@Test func closedQuestionGoesOnce() {
  var notices = Notices(posted: [])
  _ = notices.update(overview(.waiting))
  _ = notices.read(allowed: true)
  #expect(notices.waits(question.id.uuidString))
  #expect(notices.update(overview(.lost)).remove == [question.id.uuidString])
  #expect(!notices.waits(question.id.uuidString))
  #expect(notices.update(overview(.lost)).remove.isEmpty)
  #expect(!notices.update(overview(.waiting)).read)
  #expect(posted(notices.read(allowed: true)).isEmpty)
}

/// A question that leaves the overview, as when its session ends, goes once,
/// and its id leaves the posted ones.
@Test func questionThatLeavesGoesOnce() {
  var notices = Notices(posted: [])
  _ = notices.update(overview(.waiting))
  _ = notices.read(allowed: true)
  var done = overview(.done)
  done.sessions[0].questions = []
  #expect(notices.update(done).remove == [question.id.uuidString])
  #expect(notices.update(done).remove.isEmpty)
  #expect(notices.posted.isEmpty)
}

/// A read that finds notifications not allowed names each question that gets
/// none once while it waits; an entry names none. So the log gets no line for
/// each entry, or for each time the app comes to the front.
@Test func aSkippedQuestionIsNamedOnce() {
  var notices = Notices(posted: [])
  #expect(notices.read(allowed: false).skipped.isEmpty)
  #expect(notices.update(overview(.waiting)).skipped.isEmpty)
  #expect(notices.read(allowed: false).skipped == [question.id.uuidString])
  #expect(notices.update(overview(.waiting)).skipped.isEmpty)
  #expect(notices.read(allowed: false).skipped.isEmpty)
  #expect(notices.read(allowed: false).skipped.isEmpty)
  let allowed = notices.read(allowed: true)
  #expect(allowed.skipped.isEmpty)
  #expect(posted(allowed) == [question.id])
  #expect(notices.read(allowed: false).skipped.isEmpty)
  notices.failed(question.id.uuidString)
  #expect(notices.read(allowed: false).skipped == [question.id.uuidString])
}

/// A lost session keeps its question, but nothing waits on it: it is not
/// skipped.
@Test func aLostSessionSkipsNothing() {
  var notices = Notices(posted: [])
  _ = notices.update(overview(.lost))
  #expect(notices.read(allowed: false).skipped.isEmpty)
}

/// A paused session asks nothing, and a question that was posted before the
/// pause is not posted again after it.
@Test func aPausedSessionPostsNothing() {
  var notices = Notices(posted: [])
  #expect(!notices.update(overview(.waiting, paused: true)).read)
  _ = notices.update(overview(.waiting))
  #expect(posted(notices.read(allowed: true)) == [question.id])
  #expect(notices.update(overview(.waiting, paused: true)).remove == [question.id.uuidString])
  #expect(!notices.update(overview(.waiting)).read)
  #expect(posted(notices.read(allowed: true)).isEmpty)
}

/// The person knows the task, not the brief of its step.
@Test func theTitleOfAStepsQuestionIsItsTask() {
  var agent = sampleTask(.working).agent
  agent.title = "Checkout"
  let step = sampleStep(of: taskSummaries([agent])[0], .waiting, questions: [question])
  #expect(noticeTitle(step, in: [agent, step]) == "Checkout")
  #expect(noticeTitle(agent, in: [agent, step]) == "Checkout")
}
