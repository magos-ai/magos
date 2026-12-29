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

@Test func aStepOutlivesItsAgent() {
  let failed = sampleTask(.failed)
  func end(_ task: TaskSummary, typed: Bool = false, finishing: Bool = false, linked: Bool = true)
    -> FieldAction?
  {
    FieldAction.of(task, typed: typed, finishing: finishing, linked: linked)
  }
  let working = failed.with(sampleStep(of: failed, .working))
  let asks = failed.with(sampleStep(of: failed, .waiting, questions: [sampleQuestion()]))
  // A draft of the time before the end changes nothing.
  for typed in [false, true] {
    #expect(end(working, typed: typed) == .pause)
    #expect(end(asks, typed: typed) == .answer)
    #expect(end(working, typed: typed, linked: false) == nil)
  }
  #expect(end(failed.with(sampleStep(of: failed, .waiting))) == nil, "at rest")
  let paused = sampleTask(.failed, paused: true)
  let pausedStep = paused.with(sampleStep(of: paused, .working, paused: true))
  #expect(end(pausedStep) == .goOn)
  #expect(end(pausedStep, linked: false) == nil)
  for task in [working, asks, pausedStep] { #expect(end(task, finishing: true) == nil) }
}

@Test func theQuestionOfAStepIsAnsweredFirst() {
  let task = sampleTask(.working)
  let asks = task.with(sampleStep(of: task, .waiting, questions: [sampleQuestion()]))
  #expect(FieldAction.of(asks, typed: false, finishing: false, linked: true) == .answer)
}
