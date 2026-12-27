import MagosProtocol
import Testing

@testable import Magos

@Test func theFieldAnswersOrSends() {
  #expect(FieldAction.of(sampleTask(.waiting, questions: [sampleQuestion()])) == .answer)
  #expect(
    FieldAction.of(sampleTask(.waiting, questions: [sampleQuestion()], paused: true)) == .answer)
  for status in [Status.starting, .working, .waiting] {
    #expect(FieldAction.of(sampleTask(status)) == .send)
  }
  for status in [Status.done, .failed, .cancelled, .lost] {
    #expect(FieldAction.of(sampleTask(status)) == nil)
  }
}
