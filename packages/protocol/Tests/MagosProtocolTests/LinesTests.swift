import Foundation
import MagosProtocol
import Testing

/// A line of exactly the limit is a line.
@Test func lineOfExactlyTheLimit() throws {
  var cutter = LineCutter()
  let lines = try cutter.add(Data(repeating: 0x61, count: Constants.maxMessageBytes) + Data([0x0A]))
  #expect(lines.map(\.count) == [Constants.maxMessageBytes])
}

/// A longer line throws as soon as it passes the limit, before its `\n`.
@Test func longerLineThrows() {
  var cutter = LineCutter()
  #expect(throws: LineTooLong()) {
    try cutter.add(Data(repeating: 0x61, count: Constants.maxMessageBytes + 1))
  }
  var withEnd = LineCutter()
  #expect(throws: LineTooLong()) {
    try withEnd.add(Data(repeating: 0x61, count: Constants.maxMessageBytes + 1) + Data([0x0A]))
  }
}

/// Lines that come a byte at a time, and a long line in many pieces, come
/// out whole.
@Test func linesInManyPieces() throws {
  var cutter = LineCutter()
  var lines: [Data] = []
  for byte in Data("abc\ndef\n".utf8) {
    lines += try cutter.add(Data([byte]))
  }
  #expect(lines == [Data("abc".utf8), Data("def".utf8)])
  var whole = LineCutter()
  #expect(try whole.add(Data("abc\ndef\n".utf8)) == [Data("abc".utf8), Data("def".utf8)])

  let long = Data(repeating: 0x62, count: 1 << 20)
  lines = []
  for start in stride(from: 0, to: long.count, by: 1000) {
    lines += try cutter.add(long[start..<min(start + 1000, long.count)])
  }
  lines += try cutter.add(Data([0x0A]))
  #expect(lines == [long])
}

/// U+2028 and U+0085 stay inside a line, as Go writes them raw in a JSON
/// string; a `\r` comes escaped, as JSON allows no raw one.
@Test func separatorsStayInTheLine() throws {
  let line =
    Data(#"{"t":"entry","seq":1,"at":1,"body":{"kind":"text","text":"a"#.utf8)
    + Data("\u{2028}b\u{85}c".utf8) + Data(#"\rd"}}"#.utf8) + Data([0x0A])
  var cutter = LineCutter()
  let lines = try cutter.add(line)
  try #require(lines.count == 1)
  let message = try JSONDecoder().decode(Message.self, from: lines[0])
  guard case .entry(let entry) = message, case .text(let body) = entry.body else {
    Issue.record("got \(message), want an entry of a text")
    return
  }
  #expect(body.text == "a\u{2028}b\u{85}c\rd")
}
