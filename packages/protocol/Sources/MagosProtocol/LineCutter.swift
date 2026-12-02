import Foundation

/// Cuts a stream of bytes into lines as `line.go` reads them: a line ends at
/// `\n` only, never at U+2028, U+0085 or a `\r`, which the line readers of
/// Foundation also take as ends, and a line longer than the limit is an error.
public struct LineCutter {
  private let limit: Int
  /// The bytes of the line that has no `\n` yet.
  private var open = Data()
  /// How many bytes of `open` hold no `\n`: the search skips them.
  private var searched = 0

  public init(limit: Int = Constants.maxMessageBytes) {
    self.limit = limit
  }

  /// Adds the bytes that came, and gives each line that they end, without its
  /// `\n`. It throws as soon as the open line passes the limit.
  public mutating func add(_ bytes: Data) throws -> [Data] {
    open.append(bytes)
    var lines: [Data] = []
    var start = open.startIndex
    var from = open.startIndex + searched
    while let end = open[from...].firstIndex(of: 0x0A) {
      if end - start > limit {
        throw LineTooLong()
      }
      lines.append(Data(open[start..<end]))
      start = end + 1
      from = start
    }
    if start != open.startIndex {
      open = Data(open[start...])
    }
    searched = open.count
    if open.count > limit {
      throw LineTooLong()
    }
    return lines
  }
}

/// A line longer than the limit came: the stream is not usable after it.
public struct LineTooLong: Error, Equatable {
  public init() {}
}
