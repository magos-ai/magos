import MagosProtocol
import Testing

@testable import Magos

@Test func theEndOfTheField() {
  func end(_ task: TaskSummary, typed: Bool, finishing: Bool = false, linked: Bool = true)
    -> FieldAction?
  {
    FieldAction.of(task, typed: typed, finishing: finishing, linked: linked)
  }
  let working = sampleTask(.working)
  let paused = sampleTask(.waiting, paused: true)
  let asked = sampleTask(.waiting, questions: [sampleQuestion()])
  let askedInPause = sampleTask(.waiting, questions: [sampleQuestion()], paused: true)
  for status in [Status.starting, .working] {
    #expect(end(sampleTask(status), typed: false) == .pause)
    #expect(end(sampleTask(status), typed: true) == .send)
  }
  #expect(end(paused, typed: false) == .goOn)
  #expect(end(paused, typed: true) == .send)
  for typed in [false, true] {
    #expect(end(sampleTask(.waiting), typed: typed) == .send, "replied")
    #expect(end(asked, typed: typed) == .answer)
    #expect(end(askedInPause, typed: typed) == .answer)
    for status in [Status.done, .failed, .cancelled, .lost] {
      #expect(end(sampleTask(status), typed: typed) == nil)
    }
    for task in [working, paused, asked] {
      #expect(end(task, typed: typed, finishing: true) == nil)
    }
    // Both are disabled then.
    #expect(end(working, typed: typed, linked: false) == .send)
    #expect(end(paused, typed: typed, linked: false) == .send)
    #expect(end(asked, typed: typed, linked: false) == .answer)
  }
}
