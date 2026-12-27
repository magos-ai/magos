import Foundation
import MagosProtocol
import Testing

@testable import Magos

/// A question with three options; `marks` are the recommended ones.
private func ask(
  marks: Set<Int> = [0], multiple: Bool = false, freeText: Bool = true
) -> Question {
  let options = (0..<3).map {
    Option(label: "Option \($0)", description: "", recommended: marks.contains($0))
  }
  return Question(
    id: UUID(), header: "", text: "What happens to the old table?",
    form: .choice(Choice(options: options, multiple: multiple, freeText: freeText)),
    secret: false, attachments: [])
}

private func askForText(secret: Bool = false) -> Question {
  Question(
    id: UUID(), header: "", text: "Which name?", form: .text(FreeText()), secret: secret,
    attachments: [])
}

@Test func theRecommendedOneIsPicked() {
  let question = ask()
  let answer = Picks(question, draft: "").answer("")
  #expect(answer?.question == question.id)
  #expect(answer?.options == [0])
  #expect(answer?.text == nil)
}

@Test func withNoMarkNothingIsPicked() {
  #expect(Picks(ask(marks: []), draft: "").answer(" \n") == nil)
}

/// A question of one choice takes one pick, also with two marks.
@Test func oneChoiceTakesTheFirstMark() {
  #expect(Picks(ask(marks: [1, 2]), draft: "").picked == [1])
  #expect(Picks(ask(marks: [1, 2], multiple: true), draft: "").picked == [1, 2])
}

@Test func aClickPicksAnotherOrTakesItAway() {
  var picks = Picks(ask(), draft: "")
  picks.toggle(1)
  #expect(picks.picked == [1])
  picks.toggle(1)
  #expect(picks.picked == [])
}

@Test func severalChoicesTakeSeveral() {
  var picks = Picks(ask(marks: [], multiple: true), draft: "")
  picks.toggle(2)
  picks.toggle(0)
  #expect(picks.answer("")?.options == [0, 2])
}

@Test func theTextIsAComment() {
  let answer = Picks(ask(), draft: "").answer("but tell me first\n")
  #expect(answer?.options == [0])
  #expect(answer?.text == "but tell me first")
}

@Test func ownWordsAlone() {
  var picks = Picks(ask(), draft: "")
  picks.toggle(0)
  let answer = picks.answer("later")
  #expect(answer?.options == [])
  #expect(answer?.text == "later")
}

/// The text was meant for the agent, before the question came.
@Test func aTextThatWasThereGoesAlone() {
  #expect(Picks(ask(), draft: "use the old one").picked == [])
  #expect(Picks(ask(), draft: " \n").picked == [0])
}

@Test func aQuestionWithNoFreeText() {
  let picks = Picks(ask(freeText: false), draft: "use the old one")
  #expect(!picks.takesText)
  #expect(picks.picked == [0])
  #expect(picks.answer("use the old one")?.text == nil)
}

@Test func aQuestionOfTextOnly() {
  let picks = Picks(askForText(), draft: "")
  #expect(picks.takesText)
  #expect(picks.answer(" ") == nil)
  #expect(picks.answer("x")?.options == [])
  #expect(picks.answer("x")?.text == "x")
}

/// A space can be a part of a password.
@Test func aSecretGoesAsItWasTyped() {
  #expect(Picks(askForText(secret: true), draft: "").answer(" x ")?.text == " x ")
}

@Test func theFirstSecondTakesNoKey() {
  let shown = Date(timeIntervalSince1970: 1000)
  let picks = Picks(ask(), draft: "", shown: shown)
  #expect(!picks.takesKeys(at: shown + 0.9))
  #expect(picks.takesKeys(at: shown + 1))
}
