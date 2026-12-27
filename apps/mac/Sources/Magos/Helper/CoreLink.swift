import Foundation
import MagosProtocol
import Network
import os

/// The one connection of the app to the core. At each connect it asks for the
/// overview of the sessions, and then folds each entry into the store
/// (ADR 0008). It keeps no cursor, and connects again after each end. It
/// sends the commands of the app, and writes each one again after each
/// welcome until its result comes (ADR 0003).
@MainActor
final class CoreLink {
  private static let folder: URL = {
    #if DEBUG
      // A debug build can talk to a scratch core, for a walk with made-up
      // data.
      if let path = ProcessInfo.processInfo.environment["MAGOS_CORE_DATA"] {
        return URL(filePath: path, directoryHint: .isDirectory)
      }
    #endif
    return FileManager.default.homeDirectoryForCurrentUser
      .appending(path: "Library/Application Support/Magos/core")
  }()
  private nonisolated static let log = Logger(
    subsystem: "dev.kalinichenko.magos", category: "core-link")
  private let store: SessionStore
  private let workspaces: WorkspaceStore
  private let agents: Agents
  private let queue = DispatchQueue(label: "dev.kalinichenko.magos.core-link")
  private var connection: NWConnection?
  /// Grows at each connect and each end: a callback of an older connection
  /// is dropped, as the fold of an entry is not idempotent.
  private var generation = 0
  private var welcomed = false
  private var registeredAgain = false
  private var ends = LinkEnds()
  private var pending = PendingCommands()
  private var parts = FetchParts()
  private var reads = TaskReads()
  private var answers = InspectAnswers()

  init(store: SessionStore, workspaces: WorkspaceStore, agents: Agents) {
    self.store = store
    self.workspaces = workspaces
    self.agents = agents
  }

  /// Sends a command, and gives its result. While the link is down, the
  /// command waits for the next welcome: it never fails on its own.
  func send(_ message: Message, id: UUID) async -> CommandResult {
    await withCheckedContinuation { continuation in
      pending.add(message, id: id) { continuation.resume(returning: $0) }
      if welcomed, let connection {
        Self.write(message, on: connection)
      }
    }
  }

  /// Sends a fetch, and gives its result and the data of its parts. While
  /// the link is down, the fetch waits for the next welcome, as a command.
  func fetch(_ fetch: Fetch) async -> (CommandResult, Data) {
    parts.start(fetch.id)
    let result = await send(.fetch(fetch), id: fetch.id)
    return (result, parts.take(fetch.id))
  }

  /// Reads the entries of a task, and gives its result and the entries. While
  /// the link is down, the read waits for the next welcome, as a command.
  func read(_ read: ReadTask) async -> (CommandResult, [LogEntry]) {
    reads.start(read.id)
    let result = await send(.readTask(read), id: read.id)
    return (result, reads.take(read.id))
  }

  /// Sends an inspection, and gives its result and the answer of the Servo
  /// that came before it, nil when none came. While the link is down, it
  /// waits for the next welcome, as a command.
  func inspect(_ inspect: Inspect) async -> (CommandResult, Inspected?) {
    answers.start(inspect.id)
    let result = await send(.inspect(inspect), id: inspect.id)
    return (result, answers.take(inspect.id))
  }

  /// The overview, the workspaces and the Servos online of a welcome, or nil
  /// when one of them is missing: an older core sent it.
  nonisolated static func lists(of welcome: Welcome) -> (Overview, [Workspace], [UUID])? {
    guard let overview = welcome.overview, let list = welcome.workspaces,
      let servos = welcome.servos
    else { return nil }
    return (overview, list, servos)
  }

  func start() {
    connect()
  }

  private func connect() {
    generation += 1
    welcomed = false
    let generation = generation
    let socket = Self.folder.appending(path: "magos.sock").path(percentEncoded: false)
    let connection = NWConnection(to: .unix(path: socket), using: .tcp)
    self.connection = connection
    let reader = Reader()
    // The handlers run on the queue, and hand their results to the main
    // actor with DispatchQueue.main, which keeps their order.
    connection.stateUpdateHandler = { [weak self] state in
      switch state {
      case .ready:
        reader.ready = true
        Self.sendHello(on: connection)
        Self.receive(on: connection, reader) { [weak self] received in
          DispatchQueue.main.async {
            MainActor.assumeIsolated { self?.take(received, generation) }
          }
        }
      case .waiting(let error), .failed(let error):
        // Once the connection is ready, its read gives the end. The state can
        // come first, with "Network is down" for a socket that the core closed.
        guard !reader.ready else { return }
        DispatchQueue.main.async {
          MainActor.assumeIsolated { self?.ended(generation, ready: false, "\(error)") }
        }
      default:
        break
      }
    }
    connection.start(queue: queue)
  }

  /// Sends the hello of the app: it asks for the overview and gives no cursor.
  private nonisolated static func sendHello(on connection: NWConnection) {
    write(
      .hello(
        Hello(
          role: .app, version: Constants.version, servo: nil, live: [], last: nil, cursor: nil,
          overview: true, extensions: nil)),
      on: connection)
  }

  /// Writes a message as one line.
  private nonisolated static func write(_ message: Message, on connection: NWConnection) {
    guard var line = try? JSONEncoder().encode(message) else { return }
    line.append(0x0A)
    connection.send(content: line, completion: .contentProcessed { _ in })
  }

  /// Reads the connection until it ends: each chunk gives the messages of the
  /// lines that it ends, and the end gives its reason.
  private nonisolated static func receive(
    on connection: NWConnection, _ reader: Reader,
    _ deliver: @escaping @Sendable (Received) -> Void
  ) {
    connection.receive(minimumIncompleteLength: 1, maximumLength: 1 << 20) {
      data, _, isComplete, error in
      if let data, !data.isEmpty {
        do {
          let messages = try reader.cutter.add(data).map {
            try JSONDecoder().decode(Message.self, from: $0)
          }
          if !messages.isEmpty {
            deliver(.messages(messages))
          }
        } catch {
          // A line past the limit, or a line that is no message.
          deliver(.ended("a line of the core is not readable: \(error)"))
          return
        }
      }
      if isComplete || error != nil {
        deliver(.ended(error.map { "\($0)" } ?? "the core closed the connection"))
        return
      }
      receive(on: connection, reader, deliver)
    }
  }

  private func take(_ received: Received, _ generation: Int) {
    guard generation == self.generation else { return }
    let messages: [Message]
    switch received {
    case .messages(let list):
      messages = list
    case .ended(let reason):
      ended(generation, ready: true, reason)
      return
    }
    for message in messages {
      switch message {
      case .welcome(let welcome):
        guard case (let overview, let list, let servos)? = Self.lists(of: welcome) else {
          mismatch("The core is older than the app.")
          return
        }
        welcomed = true
        pending.welcomed()
        ends.connected()
        Self.log.notice("Connected to the core.")
        store.replace(overview, stored: welcome.stored, servos: servos)
        store.keepTaskDays = welcome.settings?.keepTaskDays
        store.connection = "Connected to the core."
        store.linked = true
        workspaces.replace(list, connectors: welcome.connectors ?? [])
        parts.restart()
        reads.restart()
        answers.restart()
        if let connection {
          for message in pending.messages {
            Self.write(message, on: connection)
          }
        }
      case .result(let result):
        pending.finish(result)
      case .part(let part):
        parts.add(part)
      case .taskEntry(let entry):
        reads.add(entry)
      case .inspected(let answer):
        answers.add(answer)
      case .versionMismatch(let mismatch):
        self.mismatch(
          "The core speaks protocol version \(mismatch.version), and the app \(Constants.version).")
        return
      case .entry(let entry):
        guard store.take(entry) else {
          // A gap: the fold would miss a change, so the app asks for the
          // overview again. The app ends this connection, not the core, so
          // it counts as no failure.
          drop("entry \(entry.seq) of the core is not the next one")
          store.connection = "Connecting to the core…"
          connectLater()
          return
        }
      default:
        break
      }
    }
  }

  /// The core speaks another version, or its welcome misses a list: an older
  /// copy of the helper runs. The first time, the app registers its agents
  /// again, so launchd runs the helper of this copy (#12); then it says so, and
  /// tries again each minute, as only a new build or start changes the core.
  private func mismatch(_ reason: String) {
    drop(reason)
    guard registeredAgain else {
      registeredAgain = true
      store.connection = "Starting the core of this copy of the app…"
      Task {
        agents.state = await Helper.start(force: true)
        connect()
      }
      return
    }
    store.connection = reason + " Build both with make app."
    connectLater(after: 60)
  }

  private func ended(_ generation: Int, ready: Bool, _ reason: String) {
    guard generation == self.generation else { return }
    let welcomed = welcomed
    drop(reason)
    var delay = 1.0
    if !ready {
      store.connection = "The core does not answer."
    } else {
      pending.ended(welcomed: welcomed)
      if pending.failures >= 3 {
        store.connection =
          "The core closed the connection \(pending.failures) times in a row. Its log: "
          + Self.folder.appending(path: "log").path(percentEncoded: false)
        // The core fails at each connect: wait longer each time, up to a
        // minute, as after a mismatch.
        delay = min(60, pow(2, Double(pending.failures - 2)))
      } else if welcomed {
        store.connection = "Connecting to the core…"
      }
    }
    connectLater(after: delay)
  }

  /// Cancels the connection, logs why, and drops each callback that is still
  /// to come.
  private func drop(_ reason: String) {
    if ends.isNew(reason) {
      // Public: a decode error names the field, and at most the value of an
      // enum, never the line.
      Self.log.notice("No connection to the core: \(reason, privacy: .public)")
    }
    connection?.cancel()
    connection = nil
    generation += 1
    store.linked = false
  }

  private func connectLater(after seconds: Double = 1) {
    let generation = generation
    DispatchQueue.main.asyncAfter(deadline: .now() + seconds) {
      MainActor.assumeIsolated {
        if generation == self.generation {
          self.connect()
        }
      }
    }
  }
}

/// What the reader of a connection gives.
private enum Received: Sendable {
  case messages([Message])
  /// The connection ended, for this reason.
  case ended(String)
}

/// Which ends of the connection to log. The app connects again each second
/// while the core is down: only the first end of a row with the same reason is
/// new.
struct LinkEnds {
  private var last: String?

  mutating func isNew(_ reason: String) -> Bool {
    defer { last = reason }
    return reason != last
  }

  /// A welcome ends the row.
  mutating func connected() {
    last = nil
  }
}

/// The state of one connection, used only on the queue of the link.
private final class Reader: @unchecked Sendable {
  var cutter = LineCutter()
  var ready = false
}

/// The data of the parts of each fetch that waits, by its id.
struct FetchParts {
  private var data: [UUID: Data] = [:]

  mutating func start(_ id: UUID) {
    data[id] = Data()
  }

  /// Adds the data of a part of a fetch that waits. A part of another id
  /// changes nothing.
  mutating func add(_ part: Part) {
    data[part.id]?.append(part.data)
  }

  /// A new connection sends each fetch that waits again, whole: its parts
  /// start again.
  mutating func restart() {
    for id in data.keys {
      data[id] = Data()
    }
  }

  mutating func take(_ id: UUID) -> Data {
    data.removeValue(forKey: id) ?? Data()
  }
}

/// The entries of each read of a task that waits, by its id.
struct TaskReads {
  private var entries: [UUID: [LogEntry]] = [:]

  mutating func start(_ id: UUID) {
    entries[id] = []
  }

  /// Adds an entry of a read that waits. An entry of another id changes
  /// nothing.
  mutating func add(_ entry: TaskEntry) {
    entries[entry.id]?.append(entry.entry)
  }

  /// A new connection sends each read that waits again, whole: its entries
  /// start again.
  mutating func restart() {
    for id in entries.keys {
      entries[id] = []
    }
  }

  mutating func take(_ id: UUID) -> [LogEntry] {
    entries.removeValue(forKey: id) ?? []
  }
}

/// The answer of each inspection that waits, by its id.
struct InspectAnswers {
  private var waiting: Set<UUID> = []
  private var answers: [UUID: Inspected] = [:]

  mutating func start(_ id: UUID) {
    waiting.insert(id)
  }

  /// Keeps the answer of an inspection that waits. An answer of another id
  /// changes nothing.
  mutating func add(_ answer: Inspected) {
    if waiting.contains(answer.id) {
      answers[answer.id] = answer
    }
  }

  /// A new connection sends each inspection that waits again: its answer
  /// comes again.
  mutating func restart() {
    answers = [:]
  }

  mutating func take(_ id: UUID) -> Inspected? {
    waiting.remove(id)
    return answers.removeValue(forKey: id)
  }
}

/// The commands that wait for their result, in the order of their sends, and
/// the count of the connections in a row that ended with no progress.
struct PendingCommands {
  private var waiting: [(id: UUID, message: Message, done: (CommandResult) -> Void)] = []
  /// The connections in a row that ended before their welcome, or while a
  /// command waited: a core with a lasting error of its store closes the
  /// connection with no result (#79), and each connect sends it again.
  private(set) var failures = 0

  /// The messages of the commands that wait: a new connection writes them
  /// again.
  var messages: [Message] {
    waiting.map(\.message)
  }

  mutating func add(_ message: Message, id: UUID, done: @escaping (CommandResult) -> Void) {
    waiting.append((id, message, done))
  }

  /// Gives the result to its command, which then waits no more. A result of
  /// no command that waits changes nothing.
  mutating func finish(_ result: CommandResult) {
    guard let index = waiting.firstIndex(where: { $0.id == result.id }) else { return }
    waiting.remove(at: index).done(result)
    if waiting.isEmpty {
      failures = 0
    }
  }

  /// A welcome ends the row of failures when no command waits.
  mutating func welcomed() {
    if waiting.isEmpty {
      failures = 0
    }
  }

  /// Counts the end of a connection that was ready, unless it had its
  /// welcome and no command waited.
  mutating func ended(welcomed: Bool) {
    if !welcomed || !waiting.isEmpty {
      failures += 1
    }
  }
}
