import Foundation
import MagosProtocol

/// What the person picked for an open question, and the answer that it makes
/// with the text of the field.
struct Picks: Equatable {
  let question: Question
  private(set) var picked: Set<Int> = []
  /// Since when the page shows the question.
  var shown: Date

  /// The recommended options are picked at the start, so Return takes them.
  /// A draft was meant for the agent before the question came, so it goes
  /// alone.
  init(_ question: Question, draft: String, shown: Date = .now) {
    self.question = question
    self.shown = shown
    guard let choice, !takesText || draft.allSatisfy(\.isWhitespace) else { return }
    let marks = choice.options.indices.filter { choice.options[$0].recommended }
    picked = Set(choice.multiple ? marks : Array(marks.prefix(1)))
  }

  var options: [Option] { choice?.options ?? [] }

  /// Whether the answer can hold the person's own words.
  var takesText: Bool { choice.map { $0.freeText || $0.options.isEmpty } ?? true }

  mutating func toggle(_ option: Int) {
    if picked.contains(option) {
      picked.remove(option)
    } else if choice?.multiple == true {
      picked.insert(option)
    } else {
      picked = [option]
    }
  }

  /// Nil when there is nothing to answer with.
  func answer(_ text: String, id: UUID = UUID()) -> Answer? {
    let words = text.trimmingCharacters(in: .whitespacesAndNewlines)
    let hasText = takesText && !words.isEmpty
    guard hasText || !picked.isEmpty else { return nil }
    return Answer(
      id: id, question: question.id, options: picked.sorted(),
      // A space can be a part of a password.
      text: hasText ? (question.secret ? text : words) : nil)
  }

  /// A Return in the first second was meant for a message.
  func takesKeys(at now: Date) -> Bool { now >= shown + 1 }

  private var choice: Choice? {
    if case .choice(let choice) = question.form { choice } else { nil }
  }
}
