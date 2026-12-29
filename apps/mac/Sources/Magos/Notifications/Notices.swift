import MagosProtocol

/// The bookkeeping of the notifications, apart from the calls to macOS, so
/// that a test can drive it. `Notifier` makes the calls that it returns.
struct Notices {
  /// What `Notifier` does next.
  struct Actions {
    var post: [(question: Question, session: Session)] = []
    var remove: Set<String> = []
    /// The questions that wait and get no notification, as macOS does not
    /// allow them now, each once while it waits.
    var skipped: Set<String> = []
    /// Read the settings, and give the answer to `read(allowed:)`.
    var read = false
  }

  /// The ids of the questions that were posted. `Notifier` keeps them in
  /// UserDefaults, so a new start of the app or of the core posts no
  /// question twice.
  private(set) var posted: Set<String>
  /// The last overview from the core. Before the first welcome there is
  /// none: an empty one would take away what an earlier run posted.
  private var overview: Overview?
  /// Whether the person allows notifications, as the settings said at the
  /// last read that ended. False when a new question starts a read, as a post
  /// that they do not allow fails. A read that started before can still end
  /// first and post it: `failed(_:)` is the guard then.
  private var allowed = false
  /// The questions that waited for a post when the last read started. The
  /// settings are read again for each new question, as the person can change
  /// them while the app runs in the tray.
  private var checked: Set<String> = []
  /// The ids whose notifications this run took away: a lost session keeps
  /// its questions, and each entry would take them away again.
  private var removed: Set<String> = []
  /// The questions that the last read did not allow.
  private var skipped: Set<String> = []

  init(posted: Set<String>) {
    self.posted = posted
  }

  /// The overview after a welcome or an entry.
  mutating func update(_ overview: Overview) -> Actions {
    self.overview = overview
    return decide()
  }

  /// The answer of a read of the settings.
  mutating func read(allowed: Bool) -> Actions {
    self.allowed = allowed
    var actions = decide()
    let before = skipped
    skipped =
      allowed ? [] : Set(waiting.flatMap { $0.questions.map(\.id.uuidString) }).subtracting(posted)
    actions.skipped = skipped.subtracting(before)
    return actions
  }

  /// A post failed, as when the person turned notifications off after the
  /// last read: the question counts as not posted, and the read that its
  /// next entry starts posts it again.
  mutating func failed(_ id: String) {
    posted.remove(id)
    checked.remove(id)
    removed.remove(id)
  }

  /// Whether a session waits on the question.
  func waits(_ id: String) -> Bool {
    waiting.contains { $0.questions.contains { $0.id.uuidString == id } }
  }

  private var waiting: [Session] {
    overview?.sessions.filter(\.waits) ?? []
  }

  private mutating func decide() -> Actions {
    var actions = Actions()
    guard let overview else { return actions }
    let waiting = self.waiting
    let waitingNow = Set(waiting.flatMap { $0.questions.map(\.id.uuidString) })
    let present = Set(overview.sessions.flatMap { $0.questions.map(\.id.uuidString) })
    let before = posted
    // An id leaves only when its question leaves the overview: a session
    // that waits again on the same question gets no second notification.
    posted.formIntersection(present)
    let fresh = waitingNow.subtracting(posted)
    checked.formIntersection(waitingNow)
    if !fresh.isSubset(of: checked) {
      // A new question: read the settings first, and post after the read.
      checked.formUnion(fresh)
      allowed = false
      actions.read = true
    } else if allowed {
      for session in waiting {
        for question in session.questions where fresh.contains(question.id.uuidString) {
          actions.post.append((question, session))
          posted.insert(question.id.uuidString)
        }
      }
    }
    actions.remove = before.subtracting(waitingNow).subtracting(removed)
    removed = removed.union(actions.remove).intersection(present)
    return actions
  }
}

/// The title of the notification for a question of `session`: the name of its
/// task, as the person does not know the brief of a step.
func noticeTitle(_ session: Session, in sessions: [Session]) -> String {
  displayTitle(sessions.first { $0.id == session.taskID } ?? session)
}
