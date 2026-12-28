# Live Talk of a Task Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The person writes to the agent of a project, sees the live talk of
the task, answers its questions, pauses it and finishes it, all in the Mac
app (#15).

**Architecture:** The app folds the entries of the core into the rows of a
talk (`Talk`, pure). `TalkStore` reads the task with `readTask` and adds the
live entries after it. `SessionStore` sends the commands. The core, the
Servo and the protocol do not change.

**Tech Stack:** Swift 6.4, SwiftUI on macOS 27, Swift Testing, MarkdownView
3.1.0 with swift-markdown.

**Spec:** `docs/superpowers/specs/2026-12-27-live-talk-of-a-task-design.md`.
The mockup is the first row of
https://claude.ai/artifact/Er3eiAS1PaWLugGKW4KKi4.

## Global Constraints

- No edit in `apps/magos` or `packages/protocol`.
- No Swift code names a service, a skill set, a plan or a kind of step
  (I-10, I-11, PDR 0027).
- MarkdownView at `exact: "3.1.0"` with `traits: []`; swift-markdown is named
  in `Package.swift`; `Package.resolved` is committed. Only the two Markdown
  files of `Talk/` import them.
- No text of an agent reaches a renderer before `cleaned(_:)`.
- Text of the content uses `contentFont`, and `.contentSecondary` for grey.
  Controls and chrome keep the size of macOS (`apps/mac/AGENTS.md`).
- A command that cannot run is hidden, not dimmed. The two exceptions are ↑
  and Answer, which stay and are disabled. A press never moves a row.
- A file is at most 300 lines, with one main type, in the folder of its area.
- UI copy, code and comments are English.
- Load `swiftui-specialist` and `swiftui-whats-new-27` before the first Swift
  edit, and `swift-concurrency` for Task 3.
- Run a test with `DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer
  swift test --package-path apps/mac --filter <name>`. Before each commit run
  `swift format --in-place --recursive apps/mac/Package.swift apps/mac/Sources apps/mac/Tests`.

## Review Focus

- A tool call whose argument is a script of many lines: one line in the
  talk, never a wall of text (Task 2).
- An answer with an option number that the question does not have: no crash,
  the other parts of the answer show (Task 2).
- The person opens another task while the first one is read: the entries of
  the first never show in the second (Task 3).
- Return twice, or a double click on ↑ or Answer: one command goes out
  (Tasks 4 and 5).
- A message of spaces and empty lines: nothing is sent (Task 4).

## Files

| File | What it holds |
| --- | --- |
| `Talk/MarkdownCleaner.swift` | `cleaned(_:)`, the rewriter of the document |
| `Talk/MarkdownBody.swift` | The view of one text of an agent, its fonts |
| `Talk/Talk.swift` | The rows of a talk, and the fold |
| `Talk/TalkStore.swift` | The talk of the open page, its read, the hold |
| `Talk/StartPlace.swift` | Where a new task starts, and its line |
| `Talk/MessageField.swift` | The one field, for the chat and the page |
| `Talk/Picks.swift` | What is picked of a question, and its `Answer` |
| `Talk/QuestionCard.swift` | The options over the field |
| `Talk/TalkRows.swift` | The views of the rows |
| `Talk/TaskPage.swift` | The page: rows, state line, card, field |
| `Talk/FieldAction.swift` | What stands at the end of the field |
| `Talk/SessionStore+Commands.swift` | `start`, `say`, `answer`, `finish` |
| `Sessions/SeenReplies.swift` | The marks of the replies that were seen |

All are under `apps/mac/Sources/Magos/`. Tests are in
`apps/mac/Tests/MagosTests/<Type>Tests.swift`.

---

### Task 1: Clean Markdown

**Files:**
- Create: `Talk/MarkdownCleaner.swift`, `Talk/MarkdownBody.swift`,
  `docs/adr/0021-markdown-of-the-talk.md`
- Modify: `apps/mac/Package.swift`, `apps/mac/Package.resolved`,
  `Makefile` (the `app` target, after `LICENSE-rive-ios`),
  `docs/ARCHITECTURE.md` (the index of the ADRs)
- Test: `MarkdownCleanerTests.swift`

**Interfaces:**
- Produces: `func cleaned(_ text: String) -> Markdown.Document`,
  `func isWeb(_ url: URL?) -> Bool` (scheme `http` or `https`, in any case),
  `struct MarkdownBody: View { init(_ text: String) }`.

- [ ] **Step 1: Add the packages**

```swift
.package(url: "https://github.com/LiYanan2004/MarkdownView", exact: "3.1.0", traits: []),
.package(url: "https://github.com/swiftlang/swift-markdown", exact: "0.9.0"),
```

Products `MarkdownView` for the target `Magos`, and `Markdown` for `Magos`
and `MagosTests`. Run `swift build --package-path apps/mac`. Expected: it
builds, and the build has no module SwiftMath. When the resolver refuses
swift-markdown 0.9.0, take the newest version that it gives.

- [ ] **Step 2: Write the failing tests**

```swift
@Test(arguments: [
  "<script>fetch('https://x.example')</script>",
  "a <img src=\"https://x.example/p.png\"> b",
  "![alt](https://x.example/p.png)",
  "[a ![alt](https://x.example/p.png) b](https://ok.example)",
  "[open](file:///etc/passwd)", "[open](javascript:alert(1))", "[open](things:///add)",
  "<things:///add>", "[open](docs/plan.md)", "[open][r]\n\n[r]: file:///etc/passwd",
])
func nothingOfAStrangerRuns(_ hostile: String) {
  for text in [hostile, "> \(hostile)", "- \(hostile)", "| a |\n| --- |\n| \(hostile) |"] {
    // forbidden(_:) walks the tree: HTMLBlock, InlineHTML, Image, or a Link
    // whose destination is not http or https.
    #expect(forbidden(cleaned(text)) == [], "\(text)")
  }
}
@Test func htmlShowsAsCode()  // "<b>x</b>\n" gives a CodeBlock whose code has "<b>x</b>";
                              // "a <i>b</i>" gives InlineCode "<i>", Text "b", InlineCode "</i>"
@Test func aPictureGivesItsWords()  // "![A chart](https://x.example/p.png)" has the plain text "A chart"
@Test func aRefusedLinkKeepsItsText()  // "[**open** it](file:///x)": plain text "open it", Strong kept
@Test func theRestStays()  // a table, a list, a code block and "[a](https://ok.example)" are unchanged
```

- [ ] **Step 3: Run them.** `--filter MarkdownCleanerTests`. Expected: FAIL,
  `cleaned` is not defined.

- [ ] **Step 4: Implement `cleaned`.** A `MarkupRewriter`. It visits the
  children first. `HTMLBlock` → `CodeBlock(language: "html", …)`,
  `InlineHTML` → `InlineCode`, `Image` → `Text(image.plainText)`, and nothing
  when that is empty. A `Link` that is not web gets `destination = nil`: the
  library then draws only its children.

- [ ] **Step 5: Run them.** Expected: PASS.

- [ ] **Step 6: Implement `MarkdownBody`.** It keeps `cleaned(text)` in
  `@State`, made once for each text. `MarkdownReader(text)` gives a result,
  the view sets its `document` to the kept one and passes it to
  `MarkdownText`. A `MarkdownFontGroup` of its own follows `TextSize.factor`:
  body `.body`, h1 `.title2`, h2 `.title3`, h3 to h6 `.headline`, code
  `.subheadline` monospaced.

- [ ] **Step 7: Prove the library by hand** in a throwaway window, not
  committed. Four real texts of an agent and the texts of Step 2. Selection
  over two paragraphs, a list and a code block; Tab from the text to a field;
  a change of the width while text is selected; 100 texts in a `LazyVStack`.
  Then `nettop -p <pid>` while the hostile texts show. Expected: no
  connection, no jump, the selection works. When one fails, stop and tell the
  person: the library is the person's choice.

- [ ] **Step 8: Write ADR 0021** by `adrs.md` of `craft:architecture`, with
  the rule "no text of an agent reaches the renderer before `cleaned`" and
  its test under *Confirmation*. Add it to the index. `make app` copies the
  licences of MarkdownView, RichText, swift-markdown, swift-cmark, Highlightr
  and highlight.js as `LICENSE-<name>`; `ls` the bundle to prove it.

- [ ] **Step 9: Commit** `feat: draw the Markdown of an agent with HTML, pictures and foreign links taken out`

### Task 2: The rows of a talk

**Files:** Create `Talk/Talk.swift`. Modify `Sessions/SessionDisplay.swift`
(`detailWords` uses `spanWords`). Test: `TalkTests.swift`.

**Interfaces:**
- Consumes: `isWeb` (Task 1).
- Produces:

```swift
struct Talk: Equatable {
  struct Row: Identifiable, Equatable { let id: Int; var body: Body }  // id: the seq of its first entry
  enum Body: Equatable {
    case mine(String), text(String), actions(Actions)
    case choice(question: String, answer: String)
    case failure(String), link(title: String, url: URL?), file(String)
  }
  struct Actions: Equatable { var calls: [Call]; let from: Int; var to: Int }
  struct Call: Equatable { let id: String; let line: String; var failed: Bool }
  private(set) var rows: [Row]
  private(set) var last: Int
  init(session: UUID)
  mutating func add(_ entry: LogEntry)
}
/// "20 sec", "3 min", "1 hr": the largest unit only, at least one second.
func spanWords(_ ms: Int, width: Duration.UnitsFormatStyle.UnitWidth) -> String
```

- [ ] **Step 1: Write the failing tests.** A helper `talk(_ bodies: (Int, EventBody)...)`
  gives entries with `seq` 1, 2, 3… at the given ms.

```swift
@Test func theFirstMessageAndTheTextsAreRows()
  // dispatched "#23", text "It moves billing." -> [.mine("#23"), .text("It moves billing.")]
@Test func callsBetweenTwoTextsAreOneRow()
  // calls at 1_000 and 61_000, text at 181_000 -> one row, 2 calls, to - from == 180_000
@Test(arguments: [EventBody.turnEnded(TurnEnded()), .sent(…), .question(…), .paused(…)])
func theseCloseTheRow(_ closing: EventBody)
  // call, closing, call -> two rows of actions
@Test func aFailedCallSaysSo()          // toolResult isError marks the call with its callId, no other
@Test func theOutputIsNotKept()         // "\(talk)" does not contain the text of the output
@Test func aCallIsOneLine()             // name "Bash", arg "cat <<E\n" + 5_000 letters -> no newline, at most 200 characters
@Test func aQuestionShowsWithItsAnswer()
  // question alone: no row. answered options [0], text "but tell me first"
  // -> .choice("What happens to the old table?", "Keep it for 30 days\nbut tell me first")
@Test func twoQuestionsOfOneCallAreTwoRows()
@Test func aSecretAnswerIsNotShown()    // "Answered"
@Test func anUnknownOptionIsLeftOut()   // options [7], text "yes" -> "yes"
@Test func anEndShowsOnlyAFailure()     // failed "limit" -> .failure("limit"); done and cancelled -> no row
@Test func aFailureWithNoTextStillSaysSo()  // "The session failed." ; sessionLost -> "The session was lost."
@Test func aForeignLinkHasNoAddress()   // LinkRef "file:///x" -> url nil
@Test func theSameEntriesTwiceAddNothing()
@Test func anotherSessionAddsNoRow()    // and `last` still moves to its seq
@Test func theCaseFilesFold()           // each file of packages/protocol/cases: no row for an open question, last == the last seq
```

- [ ] **Step 2: Run them.** `--filter TalkTests`. Expected: FAIL.
- [ ] **Step 3: Implement.** `add` returns at once when `entry.seq <= last`.
  A flag says whether the row of actions is open; while it is, each entry of
  the session moves its `to`. An entry that adds another row closes it, and
  so do `turnEnded`, `question`, `paused`, `taskPaused`, `ended` and
  `sessionLost`. Open questions are kept aside by id until their
  `answered`.
- [ ] **Step 4: Run them, and `TaskListTests`** (it covers `detailWords`).
  Expected: PASS.
- [ ] **Step 5: Commit** `feat: fold the entries of a task into the rows of its talk`

### Task 3: Read a task and follow it live

**Files:** Create `Talk/TalkStore.swift`. Modify `Helper/CoreLink.swift`,
`Sessions/SessionStore.swift`, `AppDelegate.swift`. Test:
`TalkStoreTests.swift`, `CoreLinkTests.swift`.

**Interfaces:**
- Consumes: `Talk` (Task 2).
- Produces:

```swift
typealias ReadEntries = @MainActor (ReadTask) async -> (CommandResult, [LogEntry])

@MainActor @Observable final class TalkStore {
  private(set) var task: UUID?
  private(set) var talk: Talk?       // nil until the first read of the task ends
  private(set) var refusal: String?
  init(read: @escaping ReadEntries)
  @discardableResult func open(_ task: UUID) -> Task<Void, Never>?  // nil when it is open already
  func take(_ entry: LogEntry)
  @discardableResult func reload() -> Task<Void, Never>?            // the link ended
}
// SessionStore: let talk: TalkStore ; init(send:, read:, defaults:), each with a default, as `send` has now
// CoreLink: func read(_ read: ReadTask) async -> (CommandResult, [LogEntry])
struct TaskReads { start(_ id: UUID); add(_ entry: TaskEntry); restart(); take(_ id: UUID) -> [LogEntry] }
```

- [ ] **Step 1: Write the failing tests** with a fake read that answers when
  the test says so.

```swift
@Test func aLiveEntryWaitsForTheRead()      // open; take(seq 5); the read gives 1...4 -> rows in the order 1...5
@Test func anEntryInBothShowsOnce()         // the read gives 1...5, live 5 -> one row for 5
@Test func aBrokenLinkLosesNothing()
  // read 1...3; reload(); take(7) before its end; the second read is ReadTask(after: 3) and gives 4...7
  // -> 4, 5 and 6 are there, 7 once
@Test func aSecondTaskTakesNothingOfTheFirst()
  // open(a), open(b), then the read of a ends -> talk is nil; the read of b ends -> only b's rows
@Test func openingTheSameTaskReadsOnce()
@Test func aRefusedReadSaysWhy()            // refusal == the reason
@Test func entriesGoToTheReadThatWaits()    // TaskReads: another id changes nothing; restart empties
@Test func theStoreHandsOnTheEntriesOfTheOpenTask()  // SessionStore.take: the open task's entry yes, another task's no
```

- [ ] **Step 2: Run them.** `--filter TalkStoreTests`. Expected: FAIL.
- [ ] **Step 3: Implement.** `CoreLink.read` follows `fetch`, `TaskReads`
  follows `FetchParts`, and `.taskEntry` gets its case beside `.part`; a new
  welcome calls `restart()`. `SessionStore.linked` calls `talk.reload()` when
  it goes from true to false: the command then waits for the next welcome by
  itself. While a read runs, live entries are held and added after it, and
  `reload()` does nothing: the link sends that read again.
- [ ] **Step 4: Run them, and `CoreLinkTests` and `SessionStoreTests`.**
  Expected: PASS.
- [ ] **Step 5: Commit** `feat: read the talk of a task and follow it live, also over a broken link`

### Task 4: Start a task from the chat

**Files:** Create `Talk/StartPlace.swift`, `Talk/MessageField.swift`,
`Talk/SessionStore+Commands.swift`. Modify `Window/AgentPane.swift`,
`Window/MainView.swift` (`centre`), `Window/WindowPlaces.swift` (drafts).
Test: `StartPlaceTests.swift`, `CommandsTests.swift`.

**Interfaces:**
- Produces:

```swift
enum StartPlace: Equatable {
  case looking
  case repository(String, connector: String)
  case folder(String)  // the start of its line
  static func of(project: Project?, workspace: Workspace, connectors: [Connector],
                 lists: [String: ResourceList]) -> StartPlace
  var line: String
}
// SessionStore; nil when it started, else the reason
func start(_ text: String, workspace: UUID, project: UUID?, at place: StartPlace) async -> String?
private(set) var starting: Bool
// WindowPlaces: subscript(draft id: UUID) -> String, by the id of an agent or a task
struct MessageField<End: View>: View {
  init(_ prompt: String, text: Binding<String>, secret: Bool = false, takesText: Bool = true,
       submit: @escaping () -> Void, @ViewBuilder end: () -> End)
}
```

- [ ] **Step 1: Write the failing tests**

```swift
@Test func oneRepositoryIsTaken()       // .repository("acme/shop", connector: "git")
                                        // "Works in acme/shop. The agent sees everything that you can see on this Mac."
@Test func theProjectsOwnGrantsComeFirst()   // project [acme/shop], workspace [acme/a, acme/b] -> acme/shop
@Test func aProjectWithNoneTakesTheWorkspaces()
@Test func severalOrAnOrganizationStartInAFolder()
  // [acme/shop, acme/api] and [acme]: "Starts in an empty folder: this project has more than one repository. The agent …"
  // with project nil, also for a grant of the workspace: "this workspace has more than one repository"
  // with a project that takes the grants of its workspace: "this project"
@Test func noGrantStartsInAFolder()     // "Starts in an empty folder. The agent …"
@Test func anUnknownOneIsNamed()        // "Starts in an empty folder: acme/shop is not in the list of repositories. The agent …"
@Test func noListIsSaid()               // failure, no paths: "Starts in an empty folder: the list of repositories did not come. The agent …"
@Test func itLooksWhileTheFirstListComes()   // no list yet, or loading with no paths: "Looking for the repository…"
@Test func anOldListServesWhileANewOneComes()  // loading with paths -> .repository
@Test func aGrantOfAConnectorWithNoListDoesNotCount()  // [tracker, acme/shop] -> acme/shop; [tracker] -> as no grant

@Test func aStartNamesItsPlace()
  // Dispatch(harness "claude", prompt "#23", workspace, project, repository "acme/shop", connector "git"),
  // servo, task and step nil; .folder gives neither repository nor connector
@Test func aStartAsksTheWindowForItsTask()   // done with a session -> store.request == session
@Test func aRepeatedStartIsAStart()          // .alreadyDone with a session -> as .done
@Test func aRefusedStartGivesItsReason()     // "no Servo is online"; request stays nil
@Test func spacesStartNothing()              // " \n " -> nothing sent
@Test func aSecondReturnStartsNothing()      // two starts before the first result -> one Dispatch
```

- [ ] **Step 2: Run them.** Expected: FAIL.
- [ ] **Step 3: Implement the model.** `FakeCore.answer` gets
  `session: UUID? = nil`. A done start sets `store.request`: `places.follow()`
  opens the page once the overview holds the session.
- [ ] **Step 4: Run them.** Expected: PASS.
- [ ] **Step 5: Implement the views.** `MessageField`: a `TextField` with
  `axis: .vertical`, 1 to 8 lines, radius 16, border as on the mockup.
  `onSubmit` sends, so Return in an open input method only ends the
  composition. ⇧Return and ⌥Return insert a line break at the cursor, with
  `insertNewlineIgnoringFieldEditor(_:)`. The chat of a main agent has the
  field in a `safeAreaBar(edge: .bottom)`, with the prompt "Message
  <name>", ↑, the line of the place and a refusal in red. ↑ is off with
  no link, while it looks, while a start waits and with no text.
  `.task(id: store.online.isEmpty)` calls `loadResources()`, so the list
  comes again when a Servo connects. "Other" and an agent that is not `main`
  have no field. The draft is cleared only when `start` gives nil.
- [ ] **Step 6: Look at it** on a scratch core (`MAGOS_CORE_DATA`): each line
  of the place, 8 lines of text and more, ⇧Return in the middle of a line,
  text sizes 13 and 26, Light and Dark, 700 pt wide,
  and a Servo that starts after the window: the line changes from the missing
  list to the repository.
- [ ] **Step 7: Commit** `feat: start a task with a message to an agent`

### Task 5: Answer a question

**Files:** Create `Talk/Picks.swift`, `Talk/QuestionCard.swift`. Modify
`Talk/SessionStore+Commands.swift`. Test: `PicksTests.swift`,
`CommandsTests.swift`.

**Interfaces:**
- Produces:

```swift
struct Picks: Equatable {
  let question: Question
  private(set) var picked: Set<Int>
  init(_ question: Question, draft: String, shown: Date = .now)
  mutating func toggle(_ option: Int)
  func answer(_ text: String, id: UUID = UUID()) -> Answer?  // nil: nothing to answer with
  func takesKeys(at now: Date) -> Bool                       // from 1 s after `shown`
  var takesText: Bool
}
struct QuestionCard: View { init(picks: Binding<Picks>, position: (Int, Int)?) }
// SessionStore; nil when it was answered, now or before, else the reason
func answer(_ answer: Answer, of task: TaskSummary) async -> String?
```

- [ ] **Step 1: Write the failing tests**

```swift
@Test func theRecommendedOneIsPicked()     // answer("") -> options [0], text nil
@Test func withNoMarkNothingIsPicked()     // answer("") == nil
@Test func aClickPicksAnotherOrTakesItAway()
@Test func severalChoicesTakeSeveral()     // multiple: toggle(2), toggle(0) -> options [0, 2]
@Test func theTextIsAComment()             // options [0], text "but tell me first"
@Test func ownWordsAlone()                 // toggle(0) off, "later" -> options [], text "later"
@Test func aTextThatWasThereGoesAlone()    // init(draft: "use the old one") -> picked []
@Test func aQuestionWithNoFreeText()       // takesText false; the draft picks as usual; text never in the answer
@Test func aQuestionOfTextOnly()           // answer(" ") == nil, answer("x") -> options [], text "x"
@Test func aSecretQuestionTakesWords()     // form text, secret: answer("x") -> text "x"; nothing else keeps it
@Test func theFirstSecondTakesNoKey()      // false at 0.9 s, true at 1 s
@Test func anAnswerGoesOnce()              // two calls before the result -> one Answer sent
@Test func alreadyAnsweredIsNoRefusal()    // .alreadyAnswered -> nil; .refused "why" -> "why"
```

- [ ] **Step 2: Run them.** Expected: FAIL.
- [ ] **Step 3: Implement the model**, then run them. Expected: PASS.
- [ ] **Step 4: Implement `QuestionCard`** as the mockup draws it: the
  question in semibold, each option a button with its label, "Recommended" at
  the right and its description, a pick on the grey plate, "1 of 3" when
  there are several. Options taller than half the window scroll. VoiceOver
  hears a pick as selected.
- [ ] **Step 5: Commit** `feat: answer a question of an agent with a pick, a comment or own words`

### Task 6: The page of a task

**Files:** Create `Talk/TalkRows.swift`, `Talk/TaskPage.swift`,
`Talk/FieldAction.swift`. Modify
`Window/AgentPane.swift` (the stand-in and `SessionTime` go),
`Window/MainView.swift` (`page`, the title), `Window/WindowPlaces.swift` (the
comment of `Page`), `Talk/SessionStore+Commands.swift`. Test:
`CommandsTests.swift`, `FieldActionTests.swift`.

**Interfaces:**
- Consumes: all of Tasks 1 to 5.
- Produces: `struct TaskPage: View { init(task: TaskSummary, store: SessionStore, draft: Binding<String>) }`,
  `func say(_ text: String, to task: TaskSummary) async -> String?`, which
  sends `Send` to `task.steps[0].id` and gives nil or the reason;

```swift
enum FieldAction: Equatable {  // Task 8 adds `pause` and `goOn`
  case send, answer
  static func of(_ task: TaskSummary) -> FieldAction?  // answer with an open question, nil when ended
}
```

- [ ] **Step 1: Write the failing tests**

```swift
@Test func aMessageGoesToTheFirstSession()  // Send(session: steps[0].id, text: "use the old one")
@Test func aRefusedMessageGivesItsReason()
@Test func spacesSayNothing()
@Test func theFieldAnswersOrSends()         // question .answer; working, replied .send; done, failed, cancelled, lost nil
```

- [ ] **Step 2: Run them, implement `say` and `FieldAction`, run them again.** Expected: FAIL,
  then PASS.
- [ ] **Step 3: Implement the views.**
  - Rows as the table of the spec, 14 pt apart, at most 680 pt wide. The last
    row of actions while the session works is the live one: a small spinner,
    the last call, "4 actions". When it works and the last row is no row of
    actions: a spinner with "Working". A closed one: "14 actions · 3 min", or
    "1 action · 20 sec", which opens the list.
  - The talk is a `ScrollView` with a `LazyVStack` and
    `defaultScrollAnchor(.bottom)`. The state line, the card and the field
    are in a `safeAreaBar(edge: .bottom)`.
  - The state line: `stateTitle`, the time, and the repository or "no
    repository". The time runs from the start in a
    `TimelineView(.everyMinute)`, and stops at `endedAt`. While the computer
    of an open session is away, "Its computer is not connected" stands in
    place of the time and the repository. "Waiting for you" is in the accent colour.
  - The questions of `steps[0]`, the first one shows as a `QuestionCard` in
    the frame of the field. `Picks` is made new for each question id, with the
    draft of that moment. The field is `secret` as the question says, and
    hidden when `takesText` is false: Answer then stands alone at the right.
    Return answers only when `takesKeys(at: .now)`; a click always. Answer is
    disabled while `answer(_:)` gives nil or an answer is on its way. The
    draft is cleared when the text went out with the answer or the message.
  - With no link, ↑ and Answer are disabled, and the draft stays.
  - An ended task has no field. A spinner while `talk` is nil, and `refusal` in its place.
  - The page calls `store.talk.open(task.id)` when it shows. The title of the
    page is `displayTitle(task.steps[0])`.
- [ ] **Step 4: Look at it** on a scratch core with a task that has each kind
  of row, a talk of 1,000 calls and 100 texts with 3 MB of outputs, and a
  link that stops and comes back. Expected: it opens within a second, scrolls
  with no stop, stays at its end, and stays where it is after a scroll up.
  When it stops, record an `xctrace` trace before any change.
- [ ] **Step 5: Run** `make check-mac` with `PATH=$HOME/go/bin:$PATH`.
  Expected: PASS. **Commit** `feat: show the live talk of a task on its page`

### Task 7: One real task, with the person

This is the check of the whole idea, before the rest is built.

- [ ] **Step 1: Ask the person** for the moment: `make app` and the open of
  this copy register its core and Servo in place of the ones that run.
- [ ] **Step 2:** `make app`, open it, and check that craft is in the library
  of the project and that the project has one repository.
- [ ] **Step 3:** The person sends the number of a small issue of this
  repository. Count the messages and the answers of the person, and note each
  place where the terminal would have been easier.
- [ ] **Step 4:** Show the person the notes. A defect of Tasks 1 to 6 is fixed
  now with its test. A wish outside the spec goes to the person as a
  question.

### Task 8: Pause, go on and finish

**Files:** Modify `Talk/FieldAction.swift`, `Talk/TaskPage.swift`,
`Talk/SessionStore+Commands.swift`, `Sessions/SessionStore.swift`,
`Sessions/TaskRow.swift`, `Window/ListPage.swift`,
`Window/AgentInspector.swift`, `Tray/TrayMenu.swift`. Test:
`FieldActionTests.swift`, `CommandsTests.swift`.

**Interfaces:**
- Produces:

```swift
enum FieldAction: Equatable {
  case send, pause, goOn, answer
  static func of(_ task: TaskSummary, typed: Bool, finishing: Bool, linked: Bool) -> FieldAction?  // nil: no field
}
// SessionStore
private(set) var finishing: Set<UUID>
func finish(_ task: TaskSummary) async
func canFinish(_ task: TaskSummary) -> Bool
func title(_ task: TaskSummary) -> String   // "Finishing…", else stateTitle(task)
// TaskRow(task: TaskSummary, title: String) ; AgentInspector gets the store
```

- [ ] **Step 1: Write the failing tests**

```swift
@Test func theEndOfTheField()
  // state, typed -> action: working false .pause; working true .send; question any .answer;
  // replied any .send; paused false .goOn; paused true .send; paused with a question any .answer;
  // ended nil; finishing nil; no link: .answer with a question, else .send, and both are disabled
@Test func aMessageToAPausedTaskGoesOnWithIt()  // Send, then ContinueTask, in this order
@Test func anAnswerToAPausedTaskGoesOnWithIt()  // Answer, then ContinueTask; also after .alreadyAnswered
@Test func aRefusedMessageLeavesThePause()      // Send refused -> no ContinueTask
@Test func aFinishCancelsEachOpenStep()         // steps done, waiting -> one Cancel, of the second
@Test func aFinishOfAPausedTaskTakesThePauseOff()  // Cancel, then ContinueTask
@Test func finishingLastsUntilTheEnd()          // title "Finishing…"; after `ended` "Done"
@Test func aRefusedFinishSaysWhy()              // no ContinueTask; finishing is empty, taskRefusals has the reason
@Test func onlyATaskAtRestCanFinish()           // working false; replied, question, paused true; ended, finishing, no link false
```

- [ ] **Step 2: Run them.** Expected: FAIL.
- [ ] **Step 3: Implement.** `ContinueTask` goes only when `canContinue`. The
  end of the field has one width for ■ and ↑, so the text does not move. Esc
  in the field pauses while the agent works. ⋯ at the end of the state line
  opens a menu under it with "Finish Task", with no help tag, and shows only
  when `canFinish`. The menus of a row on the list page get "Finish Task" too.
  `title` replaces `stateTitle` in the inspector, the list page and the page,
  and `stateWords(task.state)` in the tray, which shows it with a small first
  letter.
- [ ] **Step 4: Run them, look at each state on a scratch core, commit**
  `feat: pause, go on with and finish a task from its page`

### Task 9: A reply waits until it is seen

**Files:** Create `Sessions/SeenReplies.swift`. Modify
`Sessions/{SessionStore,SessionDisplay,TaskList,TaskRow}.swift`,
`Characters/AgentStatus.swift`, `Window/{MainView,AgentTabs,AgentInspector,ListPage}.swift`,
`Workspaces/WorkspaceRail.swift`, `Tray/TrayMenu.swift`,
`Talk/TaskPage.swift`. Test: `SeenRepliesTests.swift`, `SessionStoreTests.swift`, `TaskListTests.swift`,
`AgentStatusTests.swift`.

**Interfaces:**
- Consumes: `ReadEntries` (Task 3), `MemoryDefaults`.
- Produces:

```swift
struct SeenReplies {                         // key "seenReplies" in the defaults
  init(defaults: UserDefaults)
  private(set) var marks: [UUID: Int]
  mutating func see(_ task: UUID, at seq: Int)
  mutating func reply(_ task: UUID, at seq: Int)
  mutating func keep(only tasks: Set<UUID>)
  func holds(_ task: UUID) -> Bool           // a mark, and no reply after it
}
extension TaskSummary { var replied: Bool }  // it waits, with no open question
// SessionStore
var seen: Set<UUID>                          // the tasks that replied, and whose reply was seen
func see(_ task: TaskSummary)
func asks(_ task: TaskSummary) -> Bool       // a question, or a reply that was not seen
// new last parameters: TaskList(…, seen: Set<UUID> = []), AgentStatus.of(…, seen: Set<UUID> = [])
// TaskRow(task:, title:, asks: Bool) ; StateSymbol(task: TaskSummary, asks: Bool)
```

- [ ] **Step 1: Write the failing tests**

```swift
@Test func aReplyIsNewUntilItIsSeen()        // holds: false; see at 9 -> true; reply at 12 -> false; see at 12 -> true
@Test func theMarksOutliveTheApp()           // a second SeenReplies on the same defaults holds the task
@Test func aReplyWhileTheAppWasClosedIsNew()
  // mark 9; replace(overview with the task waiting) reads ReadTask(after: 9);
  // a turnEnded 12 in it -> asks true; an empty read -> asks false
@Test func aTaskThatIsGoneLosesItsMark()
@Test func aQuestionAsksAlsoWhenSeen()
@Test func theTrayCountsWhatAsks()           // question + new reply + seen reply -> waitingCount 2
@Test func aSeenReplyStandsWithTheWorkingOnes()   // TaskList order: question, failed, then seen reply and working by start, paused
@Test func theWordsOfAReply()                // stateTitle "Replied"; with a question "Waiting for you"; with a step "Review · replied"
@Test func aSeenReplyLeavesTheAgentFree()    // AgentStatus: seen -> .idle "Free"; not seen -> .waiting "Your turn"
```

- [ ] **Step 2: Run them.** Expected: FAIL.
- [ ] **Step 3: Implement.** `take` tells the marks each live `turnEnded` with
  the task of its session. `replace` drops the marks of tasks that are not
  open, and reads each replied task that has a mark; until that read ends the
  reply counts as seen. The mark is `SessionStore.last`, the number of the
  last entry of the whole log that the store folded. The page calls `see` while it shows in the key window,
  its talk is there and the task `replied`. A new reply has the accent
  colour and the symbol `bubble.left.fill` on the list page; a seen one is
  grey, with `bubble.left`. A question keeps `questionmark.bubble.fill`.
- [ ] **Step 4: Run them, and the whole `swift test`.** Expected: PASS. The
  old tests of `waitingWithoutQuestionsIsYourTurn` still hold.
- [ ] **Step 5: Commit** `feat: say "Replied" for a task whose agent ended its turn, and count it until it is seen`

### Task 10: Records and the gate

**Files:** `docs/pdr/{0006,0018,0026,0027,0029}-*.md`, `docs/PRODUCT.md`,
`docs/adr/{0007,0013,0016}-*.md`, `docs/ARCHITECTURE.md`,
`apps/mac/AGENTS.md`.

- [ ] **Step 1:** Rewrite the PDRs as *Records* of the spec says, each with
  its line under `## Updates` and the old words, by `store.md` of
  `craft:product`. ADR 0013 says that the character stays in the centre
  and that no message carries one. Drop "until #15" in the ADRs and in the comments of
  `AgentPane.swift` and `MainView.swift`. `ARCHITECTURE.md` gets `Talk/` in
  the map of the Mac app, and `apps/mac/AGENTS.md` the pin of MarkdownView
  and how to move it.
- [ ] **Step 2:** `grep -rn "until #15\|Until #15" apps docs` finds only lines
  under `## Updates`, the spec and this plan.
- [ ] **Step 3:** Run the *Done when* list of the spec, one line at a time:
  restart the app, the core and the Servo in the middle of a task and compare
  the rows; the hostile texts with the network watched. Show each screen to
  the person.
- [ ] **Step 4:** `PATH=$HOME/go/bin:$PATH make check`. Expected: PASS.
  **Commit** `docs: record the live talk, the seen reply and the process as data`
- [ ] **Step 5:** `craft:review-loop` on the whole branch, then the pull
  request with `Closes #15`, `make signoff` and the merge question.
