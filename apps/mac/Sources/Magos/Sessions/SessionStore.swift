import Combine
import Foundation
import MagosProtocol
import Observation

/// The state of the sessions that the window, the tray, the badge and the
/// notifications read: the overview of the last welcome, and each entry after
/// it folded in.
@MainActor @Observable
final class SessionStore {
  private(set) var overview = Overview(sessions: [])
  /// False until the first welcome: an empty overview before it says nothing.
  private(set) var loaded = false
  /// The line about the connection: under the spinner before the first
  /// welcome, in the bar over the content while there is no link, and in the
  /// runners popover.
  var connection = "Connecting to the core…"
  /// True from a welcome to the end of its connection.
  var linked = false {
    didSet {
      if oldValue, !linked { talk.reload() }
    }
  }
  /// The Servos that are connected to the core now.
  private(set) var online: Set<UUID> = []
  /// The days that a finished task stays in the panel, and its folder on disk:
  /// 0 for always. Nil before a welcome, and with a core from before #151.
  var keepTaskDays: Int?
  /// The choice of the person whose result has not come.
  private(set) var chosenTaskDays: Int?
  /// Why the core refused the last choice.
  private(set) var keepRefusal: String?
  /// Why the core refused the last pause of a task, the last way on or the last
  /// finish, by the task's id.
  private(set) var taskRefusals: [UUID: String] = [:]
  /// The tasks that the person finished and that have not ended. The core has
  /// no such state, so a new start of the app forgets them.
  private(set) var finishing: Set<UUID> = [] {
    didSet {
      if finishing != oldValue { callHooks() }
    }
  }
  /// The tasks whose agent replied and whose reply the person has seen. They
  /// ask for nothing.
  private(set) var seen: Set<UUID> = []
  /// True while a start of a task waits for its result.
  var starting = false
  /// The questions whose answer is on its way or taken. Their cards take no
  /// second one.
  var answering: Set<UUID> = []
  /// The tasks with a message on its way.
  var saying: Set<UUID> = []
  /// A session that the tray or a notification asks the window to open,
  /// once: the window takes it and sets it back to nil.
  var request: UUID?
  /// The requested session, once the overview holds it.
  var requestedSession: Session? {
    overview.sessions.first { $0.id == request }
  }
  /// True when code that is no view asks for the window: the tray label opens
  /// it and sets this back to false.
  var wantsWindow = false
  /// Each one runs after each welcome and each entry.
  @ObservationIgnored var changed: [(Overview) -> Void] = []
  /// Each entry that ends a session `done`, as it comes: the agent's
  /// character nudges for it. A subject, not a value: the entries of one read
  /// of the link fold in one turn, and a view sees only the last value of a
  /// turn. A welcome sends none, so a session that ended while the app had
  /// no link plays nothing.
  @ObservationIgnored let finished = PassthroughSubject<LogEntry, Never>()

  /// The talk of the task whose page is open.
  let talk: TalkStore

  /// The number of the last entry in the overview.
  private var last = 0
  @ObservationIgnored private var replies: SeenReplies
  private let read: ReadEntries
  let send: @MainActor (Message, UUID) async -> CommandResult

  init(
    send: @escaping @MainActor (Message, UUID) async -> CommandResult = { _, id in
      CommandResult(id: id, outcome: .unavailable)
    },
    read: @escaping ReadEntries = {
      (CommandResult(id: $0.id, outcome: .unavailable), [])
    },
    defaults: UserDefaults = .standard
  ) {
    self.send = send
    self.read = read
    replies = SeenReplies(defaults: defaults)
    talk = TalkStore(read: read)
  }

  func replace(_ overview: Overview, stored: Int, servos: [UUID]) {
    self.overview = overview
    last = stored
    online = Set(servos)
    loaded = true
    replies.keep(only: Set(openTasks.map(\.id)))
    // Also of a paused one: its reply shows once the person goes on with it.
    for task in openTasks where task.replied || task.state == .paused {
      if let mark = replies.marks[task.id] { readReplies(of: task.id, after: mark) }
    }
    tell()
  }

  /// Folds an entry. It gives false, and folds nothing, when the number of the
  /// entry is not the one after the last: the fold of an entry is not
  /// idempotent, and a gap would lose a change.
  func take(_ entry: LogEntry) -> Bool {
    guard entry.seq == last + 1 else { return false }
    overview = fold(overview, entry)
    last = entry.seq
    talk.take(entry)
    note(entry)
    // A finish ends each step of the task too.
    if case .ended(let body) = entry.body, body.outcome == .done,
      !overview.sessions.contains(where: { $0.id == entry.session && $0.isStep })
    {
      finished.send(entry)
    }
    if let servo = entry.servo {
      switch entry.body {
      case .servoConnected: online.insert(servo)
      case .servoLost: online.remove(servo)
      default: break
      }
    }
    tell()
    return true
  }

  /// The overview does not tell a new reply from an old one, so the entries
  /// after the mark do. Until they come, the reply counts as seen.
  private func readReplies(of task: UUID, after mark: Int) {
    Task {
      let (_, entries) = await read(ReadTask(id: UUID(), task: task, after: mark))
      entries.forEach(note)
      updateSeen()
    }
  }

  private func note(_ entry: LogEntry) {
    guard case .turnEnded = entry.body,
      let session = overview.sessions.first(where: { $0.id == entry.session }), !session.isStep
    else { return }
    replies.reply(session.taskID, at: entry.seq)
  }

  private func updateSeen() {
    let now = Set(openTasks.filter { $0.replied && replies.holds($0.id) }.map(\.id))
    if seen != now { seen = now }
  }

  /// The person sees the reply of a task.
  func see(_ task: TaskSummary) {
    guard task.replied, !seen.contains(task.id) else { return }
    replies.see(task.id, at: last)
    updateSeen()
  }

  /// The tasks that ask for nothing though they wait: their reply was seen, or
  /// they finish.
  var quiet: Set<UUID> { seen.union(finishing) }

  /// True for a task that waits for the person: it has a question, or a reply
  /// that was not seen.
  func asks(_ task: TaskSummary) -> Bool {
    task.state == .status(.waiting) && !quiet.contains(task.id)
  }

  /// Sends the choice of the person for `keepTaskDays`, which changes when the
  /// core stored it. The task ends with the result.
  @discardableResult
  func keepTasks(days: Int) -> Task<Void, Never> {
    chosenTaskDays = days
    keepRefusal = nil
    let change = ChangeSettings(id: UUID(), settings: Settings(keepTaskDays: days))
    return Task {
      let result = await send(.changeSettings(change), change.id)
      switch result.outcome {
      case .done: keepTaskDays = days
      // The link broke before the result: the welcome after it gave the value,
      // which another client can have changed since.
      case .alreadyDone: break
      default: keepRefusal = result.reason ?? "The core did not change the setting."
      }
      // A later choice can wait for its own result.
      if chosenTaskDays == days {
        chosenTaskDays = nil
      }
    }
  }

  /// Pauses a task: nothing of it runs, and everything stays (PDR 0029). The
  /// entries of the core change its state.
  @discardableResult
  func pause(_ task: UUID) -> Task<Void, Never> {
    let id = UUID()
    return change(task, .pauseTask(PauseTask(id: id, task: task)), id)
  }

  /// Lets a paused task go on in the same sessions.
  @discardableResult
  func goOn(_ task: UUID) -> Task<Void, Never> {
    let id = UUID()
    return change(task, .continueTask(ContinueTask(id: id, task: task)), id)
  }

  /// Finishes a task: ends each step of it, and takes the pause off, which
  /// would stay on it for good. The Servo gives the end, as "Done" for a task
  /// that replied.
  func finish(_ shown: TaskSummary) async {
    // The menu can be older than the task: an agent can wake by itself.
    let task = openTasks.first { $0.id == shown.id } ?? shown
    guard !task.steps.contains(where: \.works), finishing.insert(task.id).inserted else { return }
    taskRefusals[task.id] = nil
    // The agent can start a step until the core has its cancel, so each turn of
    // the loop reads the task again.
    var cancelled: Set<UUID> = []
    while let step = (openTasks.first { $0.id == task.id } ?? task).steps.first(where: {
      !hasEnded($0.status) && !cancelled.contains($0.id)
    }) {
      cancelled.insert(step.id)
      let cancel = Cancel(id: UUID(), session: step.id)
      let result = await send(.cancel(cancel), cancel.id)
      guard result.taken else {
        taskRefusals[task.id] = result.reason ?? "The core did not finish the task."
        finishing.remove(task.id)
        return
      }
    }
    if task.canContinue {
      await goOn(task.id).value
      if taskRefusals[task.id] != nil { finishing.remove(task.id) }
    }
  }

  /// A pause would stay on a task that finishes, also after its end.
  func canPause(_ task: TaskSummary) -> Bool {
    linked && task.canPause && !finishing.contains(task.id)
  }

  /// True for an open task with no turn that runs: a pause stops that one
  /// first.
  func canFinish(_ task: TaskSummary) -> Bool {
    linked && task.isOpen && !finishing.contains(task.id) && !task.steps.contains(where: \.works)
  }

  /// The words of the state of a task for a line of their own.
  func title(_ task: TaskSummary) -> String {
    finishing.contains(task.id) ? "Finishing…" : stateTitle(task)
  }

  private func change(_ task: UUID, _ message: Message, _ id: UUID) -> Task<Void, Never> {
    taskRefusals[task] = nil
    return Task {
      let result = await send(message, id)
      switch result.outcome {
      case .done, .alreadyDone: taskRefusals[task] = nil
      default: taskRefusals[task] = result.reason ?? "The core did not change the task."
      }
    }
  }

  private func tell() {
    updateSeen()
    if !finishing.isEmpty { finishing.formIntersection(openTasks.map(\.id)) }
    callHooks()
  }

  private func callHooks() {
    for hook in changed {
      hook(overview)
    }
  }

  /// Asks for the window, and for a session in it when one is given.
  func show(_ session: UUID?) {
    if let session {
      request = session
    }
    wantsWindow = true
  }

  /// The open tasks, the paused ones too, the newest first.
  var openTasks: [TaskSummary] {
    taskSummaries(overview.sessions).filter(\.isOpen)
  }

  /// The count of the tasks that wait for the person.
  var waitingCount: Int {
    openTasks.count(where: asks)
  }

  /// The count of the open questions of the sessions that wait.
  var openQuestionCount: Int {
    countOpenQuestions(overview.sessions, quiet: quiet)
  }
}

/// The count of the open questions of the sessions that wait, but not of the
/// tasks of `quiet`.
func countOpenQuestions(_ sessions: [Session], quiet: Set<UUID> = []) -> Int {
  sessions.filter { $0.waits && !quiet.contains($0.taskID) }.reduce(0) { $0 + $1.questions.count }
}
