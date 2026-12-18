import Foundation
import MagosProtocol
import Testing

/// The lines of a file of the package, as samples.jsonl.
private func lines(of name: String) throws -> [Data] {
  let url = URL(filePath: #filePath).deletingLastPathComponent()
    .appending(path: "../../\(name)")
  return try String(contentsOf: url, encoding: .utf8)
    .split(separator: "\n")
    .map { Data($0.utf8) }
}

/// The lines of samples.jsonl, each one message.
private func sampleLines() throws -> [Data] {
  try lines(of: "samples.jsonl")
}

/// A line of refused.jsonl: its name, and the field that its message misses
/// or gives as null.
private struct Refused: Decodable {
  var name: String
  var missing: String
}

/// The message of a line of refused.jsonl.
private struct RefusedLine: Decodable {
  var line: Message
}

/// Whether value holds the case unknown of a union, at any depth.
private func holdsUnknown(_ value: Any) -> Bool {
  let mirror = Mirror(reflecting: value)
  if mirror.displayStyle == .enum, mirror.children.first?.label == "unknown" {
    return true
  }
  return mirror.children.contains { holdsUnknown($0.value) }
}

/// Each sample decodes with no unknown tag in it, and its encoding decodes
/// to an equal value.
@Test func samplesRoundTrip() throws {
  for line in try sampleLines() {
    let message = try JSONDecoder().decode(Message.self, from: line)
    #expect(!holdsUnknown(message), "\(message)")
    let again = try JSONDecoder().decode(Message.self, from: JSONEncoder().encode(message))
    #expect(again == message)
  }
}

/// The three hardest messages of v1 decode into their types: a hello with
/// its live sessions, a tool call with its input as JSON text, and a
/// question with a choice and two attachments.
@Test func threeHardestMessages() throws {
  let messages = try sampleLines().map { try JSONDecoder().decode(Message.self, from: $0) }
  try #require(messages.count >= 3)

  if case .hello(let hello) = messages[0] {
    #expect(hello.live.count == 2)
    #expect(hello.last == 7)
  } else {
    Issue.record("line 1 is \(messages[0]), want a hello")
  }

  if case .entry(let entry) = messages[1], case .toolCall(let call) = entry.body {
    #expect(call.input == #"{"command":"ls -la"}"#)
  } else {
    Issue.record("line 2 is \(messages[1]), want an entry of a tool call")
  }

  if case .entry(let entry) = messages[2], case .question(let question) = entry.body,
    case .choice(let choice) = question.form
  {
    #expect(choice.options.count == 2)
    #expect(choice.options.first?.recommended == true)
    #expect(choice.freeText)
    let kinds: [String] = question.attachments.map { attachment in
      switch attachment {
      case .file: "file"
      case .link: "link"
      case .unknown(let tag): tag
      }
    }
    #expect(kinds == ["file", "link"])
  } else {
    Issue.record("line 3 is \(messages[2]), want an entry of a question with a choice")
  }
}

/// Each message of refused.jsonl fails to decode on the field that its line
/// names, as the Go types refuse it.
@Test func refusedLines() throws {
  let refused = try lines(of: "refused.jsonl")
  #expect(!refused.isEmpty)
  for data in refused {
    let want = try JSONDecoder().decode(Refused.self, from: data)
    do {
      _ = try JSONDecoder().decode(RefusedLine.self, from: data)
      Issue.record("\(want.name): the message decodes")
    } catch DecodingError.keyNotFound(let key, _) {
      #expect(key.stringValue == want.missing, "\(want.name)")
    } catch DecodingError.valueNotFound(_, let context) {
      #expect(context.codingPath.last?.stringValue == want.missing, "\(want.name)")
    }
  }
}
