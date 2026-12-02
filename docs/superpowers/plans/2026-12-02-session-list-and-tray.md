# The session list, the tray and the overview at connect: Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Magos.app connects to the core, gets the overview of the sessions in the welcome, and shows every session in a window, in the tray, in the Dock badge and in one notification for each question; the Go fold runs in place.

**Architecture:** The schema gets four fields of `Session` and two optional fields of the hello and the welcome. Both folds set the new fields and empty the questions at `ended`. Go folds in place in a type with a map by id, and the core sends a deep copy of its overview in the welcome. The app cuts the socket stream into lines with a cutter in `MagosProtocol`, folds the live entries with the Swift `fold`, and drives SwiftUI views from one `ObservableObject`.

**Tech Stack:** Go 1.27 (`encoding/json/v2` through the generated code), SQLite through modernc; Swift 6.4, SwiftUI, Network.framework, UserNotifications, ServiceManagement, AppKit; macOS 27.

**Spec:** `docs/superpowers/specs/2026-12-02-session-list-and-tray-design.md`

## Global Constraints

- Swift 6.4 on the Command Line Tools has no macros: `ObservableObject`, `@Published`, `@StateObject`, `@ObservedObject`; no `@Observable`, no `@State` macro use beyond what builds now, no `#Preview`.
- macOS 27 is the only platform. No new dependency: only Network.framework, UserNotifications, AppKit, ServiceManagement and SwiftUI.
- `swift test` runs only for `packages/protocol`; the app has no test target. Code that needs a test goes in `MagosProtocol`. (The review of #16 gave the app a test target, `apps/mac/Tests`, for `Notices.swift`.)
- Protocol v1 keeps version 1. Each new field of `Hello` and `Welcome` is optional. From now on, a new field of `Session` is optional or raises the version.
- A message is one line of at most 16,777,216 bytes (`MaxMessageBytes`, `Constants.maxMessageBytes`).
- Go and Swift fold with the same rules; the case files in `packages/protocol/cases` prove it.
- `title` and `lastStep`: drop every `\n` at the start, keep the text up to the next `\n`, cut to at most 100 Unicode scalars. Go works on runes, Swift on `unicodeScalars`, also for the search of `\n`.
- The words of the states: `starting` and `working` show "working"; `waiting` shows "waiting for you"; then "done", "failed", "cancelled", "lost".
- Code, comments and commit messages are English. Commits are `type: sentence`, with no `Co-Authored-By:` trailer.
- After a schema change run `go -C apps/magos generate ./...` and commit the files it writes.
- Format with `gofmt -w apps/magos` and `swift format --in-place --recursive apps/mac/Package.swift apps/mac/Sources packages/protocol/Package.swift packages/protocol/Sources packages/protocol/Tests`.
- Scratch code (the measure, the dispatch script of the hand check) stays in the session's scratchpad, never in the repository.

## Review Focus

1. The core restarts, or the Mac sleeps and wakes, while a question is open: the app connects again, replaces its overview, and posts no second notification for that question. Pinned in Task 7, step 4, and Task 9, step 4.
2. A question is answered, or its session ends, while its notification shows: the notification leaves the Notification Center, and the badge drops. Pinned in Task 7, step 4.
3. A prompt that is empty, one that is only `\n`, and a text with an emoji sequence across the 100th scalar: Go and Swift cut at the same place, and a row with an empty title shows the harness instead of a blank line. Pinned in Task 1 (the hand case) and Task 6, step 3.
4. The app starts before the core listens, as after a rebuild: the connects fail and go on, and the window says that the core does not answer, not an empty list with no word. Pinned in Task 5, step 5.
5. Many clients connect while the core writes entries: each gets its first entry at `stored + 1` and then each number once. Pinned in Task 3, step 1 (`TestOverviewWhileEntriesCome`).

---

### Task 1: The new fields of a session, and the new rules of both folds

**Files:**
- Modify: `packages/protocol/schema.json:11-12` (`Hello`, `Welcome`), `:48` (`Session`)
- Generated: `apps/magos/internal/protocol/protocol.go`, `packages/protocol/Sources/MagosProtocol/Protocol.swift`
- Modify: `apps/magos/internal/protocol/fold.go`, `packages/protocol/Sources/MagosProtocol/Fold.swift`
- Create: `packages/protocol/cases/hand-titles-and-ended-questions.json`
- Modify: the five other `hand-*.json` cases; re-record `packages/protocol/cases/two-processes.json`
- Modify: `packages/protocol/samples.jsonl` (two lines at the end)
- Modify: `apps/magos/internal/core/commands_test.go:308` (the reason in `TestAnswerChecks`)

**Interfaces:**
- Produces (schema, appended after the existing fields so the order of the old fields stays):
  - `Hello.overview: "bool?"` → Go `Overview *bool`, Swift `overview: Bool?`
  - `Welcome.overview: "Overview?"` → Go `Overview *Overview`, Swift `overview: Overview?`
  - `Session.title: "string"`, `Session.model: "string?"`, `Session.startedAt: "int"`, `Session.endedAt: "int?"` → Go `Title string`, `Model *string`, `StartedAt int64`, `EndedAt *int64`; Swift `title: String`, `model: String?`, `startedAt: Int`, `endedAt: Int?`
- Produces: Go `func firstLine(s string) string` (unexported, `fold.go`); Swift `func firstLine(_ text: String) -> String` (internal, `Fold.swift`).
- The function `protocol.Fold` keeps its signature in this task; Task 2 replaces it.

- [ ] **Step 1: Change the schema and generate**

Add the six fields above to `schema.json`. Run `go -C apps/magos generate ./...`. Expected: `protocol.go` and `Protocol.swift` change; Go builds; the Swift package fails to build only at the `Session(...)` call in `Fold.swift`, which misses the new parameters.

- [ ] **Step 2: Write the new hand case**

`packages/protocol/cases/hand-titles-and-ended-questions.json`, in the form of the other hand cases (`entries`, then `overview`), servo `019ac6a0-0000-7000-8000-000000000001`. The entries:

| seq | at | session | body |
|---|---|---|---|
| 1 | 1795873100000 | S1 | `dispatched`, harness `claude`, prompt `"\n\nFix the login bug\r\nThen run the tests"` |
| 2 | 1795873100100 | S1 | `started`, harness `claude`, model `opus` |
| 3 | 1795873100200 | S1 | `text`, text: 98 × `a`, then `👩‍💻` (U+1F469 U+200D U+1F4BB), then `\nsecond line` |
| 4 | 1795873100300 | S1 | `question` Q1, free text, header `Name`, text `Which name?` |
| 5 | 1795873100400 | S1 | `ended`, outcome `done`, text `Done.` |
| 6 | 1795873101000 | S2 | `dispatched`, harness `codex`, prompt `""` |
| 7 | 1795873101100 | S2 | `toolCall`, name `Bash`, arg `"echo one\necho two"` |
| 8 | 1795873101200 | S2 | `question` Q2, free text, header `Path`, text `Привет, which path?` |
| 9 | 1795873101300 | S2 | `sessionLost` |
| 10 | 1795873102000 | S3 | `dispatched`, harness `claude`, prompt `"\n"` + 120 × `я` + `"\nsecond line"` |
| 11 | 1795873103000 | S4 | `dispatched`, harness `claude`, prompt `"\n"` |

The overview, written by hand from these rules, not by running a fold:

- S1: status `done`, `title` `"Fix the login bug\r"`, `model` `"opus"`, `startedAt` 1795873100000, `endedAt` 1795873100400, `questions` `[]`, `lastStep` = 98 × `a` + U+1F469 + U+200D (100 scalars).
- S2: status `lost`, `title` `""`, no `model`, `startedAt` 1795873101000, `endedAt` 1795873101300, `questions` `[Q2]`, `lastStep` `"Bash echo one"`.
- S3: status `starting`, `title` = 100 × `я`, `startedAt` 1795873102000, no `model`, no `endedAt`, no `lastStep`.
- S4: status `starting`, `title` `""`, `startedAt` 1795873103000, no `model`, no `endedAt`, no `lastStep`.

- [ ] **Step 3: Update the five hand cases by hand**

In each `hand-*.json` overview: `title` from the first line of its prompt, `startedAt` from the `at` of its `dispatched`, `model` where a `started` came, `endedAt` where `ended` or `sessionLost` came, and `questions: []` for a session that `ended`.

- [ ] **Step 4: Add two samples**

Append to `samples.jsonl`, in the byte order that Go writes (the field order of the schema; `TestSamplesRoundTrip` compares bytes):

```
{"t":"hello","role":"app","version":1,"live":[],"overview":true}
{"t":"welcome","version":1,"core":"019ac6a0-0000-7000-8000-000000000002","stored":42,"reset":false,"overview":{"sessions":[<one session with every field, model and endedAt included, and one open question>]}}
```

- [ ] **Step 5: Run the tests to see them fail**

Run: `go -C apps/magos test -count=1 ./internal/protocol/` and `DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer swift test --package-path packages/protocol`
Expected: Go FAIL in `TestCases` for the hand cases, as the fold does not set the new fields; Swift fails to build at the `Session(...)` call in `Fold.swift`.

- [ ] **Step 6: Change both folds**

Both folds, in the same order:
- `dispatched`: `title = firstLine(prompt)`, `startedAt = entry.at`.
- `started`: `model = body.model`.
- `text`: `lastStep = firstLine(text)`; `toolCall`: `lastStep = firstLine(name)` with no arg, else `firstLine(name + " " + arg)`.
- `ended`: the status as now, `questions = []`, `endedAt = entry.at`.
- `sessionLost`: status `lost`, `endedAt = entry.at`; the questions stay.

Go `foldSession` gets the `at` of the entry as a parameter; Swift `foldSession` gets `at: Int`. `firstLine`, Go:

```go
func firstLine(s string) string {
	s = strings.TrimLeft(s, "\n")
	s, _, _ = strings.Cut(s, "\n")
	if r := []rune(s); len(r) > 100 {
		s = string(r[:100])
	}
	return s
}
```

Swift (in a `String`, `"\r\n"` is one `Character`, so work on scalars):

```swift
func firstLine(_ text: String) -> String {
  let line = text.unicodeScalars.drop { $0 == "\n" }.prefix { $0 != "\n" }.prefix(100)
  return String(String.UnicodeScalarView(line))
}
```

- [ ] **Step 7: Correct the reason in `TestAnswerChecks`**

The question of a session that ended is no longer open, so the case "answer in a session that ended" (`commands_test.go:308`) wants `"refused: the question is not open"`. Correct the comment above the S2 setup ("so the question stays open") to say that `ended` closes it. `TestAnswerToALostSession` stays as it is: `sessionLost` keeps the question.

- [ ] **Step 8: Re-record the case of two processes**

Run: `go -C apps/magos test -count=1 -run TestTwoProcesses . -args -record-cases`
Expected: PASS, and `git diff packages/protocol/cases/two-processes.json` shows only the new fields in the overview (titles cut from the JSON of the script prompts).

- [ ] **Step 9: Run the tests to see them pass**

Run: `make check`
Expected: PASS. The Swift `Session(...)` calls compile with the new init parameters.

- [ ] **Step 10: Commit**

```bash
git add packages/protocol apps/magos
git commit -m "feat: give a session its title, model and times, and close the questions of an ended session"
```

---

### Task 2: Go folds in place

**Files:**
- Modify: `apps/magos/internal/protocol/fold.go`, `apps/magos/internal/protocol/fold_test.go`
- Modify: `apps/magos/internal/core/core.go:47-62,128-190`, `servos.go:84,170,193`, `commands.go:162,174`, `fetch.go:41`
- Modify: `apps/magos/client_test.go:30-40,134,220`, `apps/magos/main_test.go:519-522`, `apps/magos/internal/core/commands_test.go:540-543`, `apps/magos/internal/core/core_test.go:620-623`

**Interfaces:**
- Consumes: the fold rules of Task 1.
- Produces, in `internal/protocol/fold.go` (the function `Fold` is removed):

```go
// Folder folds the entries of the log into Overview, in place. Its zero
// value is an empty overview. Callers read Overview, and change it only
// through Add.
type Folder struct {
	Overview Overview
	index    map[uuid.UUID]int // the place of each session in Overview.Sessions
}

func (f *Folder) Add(e LogEntry)
func (f *Folder) Session(id uuid.UUID) (Session, bool)
// Copy gives a deep copy of Overview: the list of sessions, and the list of
// questions of each. Add replaces the pointers of a session and never writes
// through them, so they are shared.
func (f *Folder) Copy() Overview
```

- The core: the field `overview protocol.Overview` becomes `fold protocol.Folder`; `core.session` is removed, and its callers call `c.fold.Session(id)`; loops read `c.fold.Overview.Sessions`.

- [ ] **Step 1: Write the failing tests**

In `fold_test.go`, `TestCases` folds with a `Folder` and drops its check that `Fold` does not change its argument (`:36-47`). Add:

```go
// A copy keeps its encoding while more entries fold into the Folder:
// answered moves the questions of a session in place, and ended empties them.
func TestCopyIsDeep(t *testing.T) {
	// S with questions Q1 and Q2; copy; then answered Q1, text, ended.
	before := marshal(copy) // taken right after Copy
	// … fold the three entries …
	if after := marshal(copy); after != before { t.Fatalf("the copy changed:\n%s\n%s", before, after) }
}

// BenchmarkFold folds 100,000 entries over 1,000 sessions: 1,000 dispatched,
// then texts and tool calls in turn over the sessions.
func BenchmarkFold(b *testing.B) {
	// build entries once; for b.Loop() { var f Folder; for _, e := range entries { f.Add(e) } }
}
```

- [ ] **Step 2: Run them to see them fail**

Run: `go -C apps/magos test -count=1 ./internal/protocol/`
Expected: FAIL to compile: `Folder` is not defined.

- [ ] **Step 3: Write `Folder`, and move every caller to it**

`Add` keeps the rules of Task 1. A `dispatched` appends and sets `index[id]`; any other entry with a session finds it through `index`; `servoConnected` and `servoLost` still walk every session of the Servo. `answered` deletes in place (`slices.DeleteFunc` on the session's own list). `load` and `addEntry` call `c.fold.Add(e)`. The test client in `client_test.go` keeps a `fold protocol.Folder` in place of `overview`, and `TestTwoProcesses` compares `cl.fold.Overview`.

- [ ] **Step 4: Run the tests to see them pass**

Run: `make check-magos` and `go -C apps/magos test -run '^$' -bench BenchmarkFold ./internal/protocol/`
Expected: PASS; the benchmark prints one line in ns/op. Write its number down for Task 9.

- [ ] **Step 5: Commit**

```bash
git add apps/magos
git commit -m "refactor: fold the log in place, with a map from a session to its place"
```

---

### Task 3: The core sends the overview at connect

**Files:**
- Modify: `apps/magos/internal/core/clients.go:36-58` (`helloClient`)
- Test: `apps/magos/internal/core/core_test.go` (helper and two tests next to `TestClientCursor`)

**Interfaces:**
- Consumes: `Hello.Overview`, `Welcome.Overview` (Task 1); `Folder.Copy` (Task 2).
- Produces: a client whose hello has `overview: true` gets a welcome with `Overview` = the copy, `Stored` = the last number of the log, `Reset` false, and the stream from `Stored + 1`. The cursor of that hello is not read. A hello without the flag gets what it gets today (`Stored` 0, no `Overview`).

- [ ] **Step 1: Write the failing tests**

```go
// overviewClient connects with overview: true and reads its welcome.
func overviewClient(t *testing.T, sock string, cursor *protocol.Cursor) (*peer, protocol.Welcome)

func TestOverviewAtConnect(t *testing.T) {
	// dispatchOne; the Servo sends started, a question and, last, a toolResult.
	// The first client reads all entries, so the last one read is the toolResult.
	// An overview client with a cursor of another core:
	//   w.Overview != nil, w.Reset == false, w.Stored == seq of the toolResult,
	//   marshal(*w.Overview) == marshal(the Folder of the entries of core.db
	//   up to Stored), read with finalLog after the core stops (runCore).
	// The Servo closes: the overview client's next message is an entry with
	// Seq == w.Stored+1 (the servoLost).
	// A plain client: w.Overview == nil and w.Stored == 0.
}

// Twenty overview clients connect while a Servo connects and drops 50 times.
// Each one reads its welcome, then entries up to the last number of the log:
// the first is Stored+1, and each next one is the number after it.
func TestOverviewWhileEntriesCome(t *testing.T)
```

- [ ] **Step 2: Run them to see them fail**

Run: `go -C apps/magos test -count=1 -run 'TestOverview' ./internal/core/`
Expected: FAIL: `w.Overview` is nil.

- [ ] **Step 3: Change `helloClient`**

Under `c.mu`, as now: with `h.Overview != nil && *h.Overview`, take `o := c.fold.Copy()`, send `Welcome{Version, Core, Stored: last, Overview: &o}`, and set `from = last`; skip the cursor. Add above it:

```go
// ponytail: the welcome holds every session and every open question, so it
// passes MaxMessageBytes near 15,000 sessions, and the writer then closes the
// connection; send only the sessions that have not ended, or pages, then.
```

- [ ] **Step 4: Run the tests to see them pass**

Run: `go -C apps/magos test -count=1 -race ./internal/core/` and then `make check-magos`
Expected: PASS, and no race report.

- [ ] **Step 5: Commit**

```bash
git add apps/magos
git commit -m "feat: send a client the overview of the sessions in its welcome"
```

---

### Task 4: The Swift cut of the stream into lines

**Files:**
- Create: `packages/protocol/Sources/MagosProtocol/Lines.swift`
- Test: `packages/protocol/Tests/MagosProtocolTests/LinesTests.swift`

**Interfaces:**
- Produces:

```swift
/// A line longer than the limit came: the stream is not usable after it.
public struct LineTooLong: Error, Equatable {}

/// Cuts a stream of bytes into lines as `line.go` reads them: a line ends at
/// `\n` only, never at U+2028, U+0085 or a bare `\r`, and a line longer than
/// the limit is an error.
public struct LineCutter {
  public init(limit: Int = Constants.maxMessageBytes)
  /// Adds the bytes that came, and gives each line that they end, without its
  /// `\n`. It throws as soon as the open line passes the limit.
  public mutating func add(_ bytes: Data) throws -> [Data]
}
```

- [ ] **Step 1: Write the failing tests**

```swift
@Test func lineOfExactlyTheLimit() throws {
  var cutter = LineCutter()
  let lines = try cutter.add(Data(repeating: 0x61, count: Constants.maxMessageBytes) + Data([0x0A]))
  #expect(lines.map(\.count) == [Constants.maxMessageBytes])
}

@Test func longerLineThrows() {
  var cutter = LineCutter()
  // No \n yet: the cutter throws before it holds more than the limit.
  #expect(throws: LineTooLong()) {
    try cutter.add(Data(repeating: 0x61, count: Constants.maxMessageBytes + 1))
  }
}

@Test func lineInManyPieces() throws {
  var cutter = LineCutter()
  var lines: [Data] = []
  for byte in Data("abc\ndef\n".utf8) { lines += try cutter.add(Data([byte])) }
  #expect(lines == [Data("abc".utf8), Data("def".utf8)])
  // A line of 1 MiB in pieces of 1,000 bytes gives one line.
}

@Test func rawSeparatorsStayInTheLine() throws {
  // An entry of a text "a\u{2028}b\u{85}c\rd" as Go writes it: U+2028 and U+0085
  // raw, and the \r escaped as the two bytes `\r` (JSON allows no raw \r).
  // One line comes out, and it decodes to .entry with a .text body whose text is equal.
}
```

- [ ] **Step 2: Run them to see them fail**

Run: `DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer swift test --package-path packages/protocol`
Expected: FAIL to compile: `LineCutter` is not defined.

- [ ] **Step 3: Write `LineCutter`**

It keeps the open bytes and how far it searched them, and searches for `0x0A` only in the new bytes, so a long line that comes in many pieces costs its length once.

- [ ] **Step 4: Run them to see them pass**

Run: `make check-mac`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add packages/protocol
git commit -m "feat: cut the stream of the core into lines in MagosProtocol"
```

---

### Task 5: The app connects to the core

**Files:**
- Modify: `apps/mac/Package.swift` (the dependency)
- Create: `apps/mac/Sources/Magos/SessionStore.swift`, `apps/mac/Sources/Magos/CoreLink.swift`, `apps/mac/Sources/Magos/AppDelegate.swift`
- Modify: `apps/mac/Sources/Magos/Helper.swift` (`registerAgain`), `apps/mac/Sources/Magos/MagosApp.swift` (the start)

**Interfaces:**
- Consumes: `LineCutter`, `LineTooLong` (Task 4); `fold` and the generated types (Task 1).
- Produces:

```swift
/// The state of the sessions that the window, the tray, the badge and the
/// notifications read.
@MainActor final class SessionStore: ObservableObject {
  @Published private(set) var overview = Overview(sessions: [])
  /// The line about the connection that the window shows above the list:
  /// "Connecting to the core…", "Connected to the core.", or the problem.
  @Published var connection = "Connecting to the core…"
  @Published var selected: UUID?
  /// True when code that is no view asks for the window; the tray label
  /// opens it and sets it back to false.
  @Published var wantsWindow = false
  /// Runs after each welcome and each entry (Task 6 and Task 7 hook here).
  var changed: [(Overview) -> Void] = []

  func replace(_ overview: Overview, stored: Int)
  /// Folds e; false when its number is not the one after the last.
  func take(_ entry: LogEntry) -> Bool
  func show(_ session: UUID?)   // sets selected, and wantsWindow = true
  var newestFirst: [Session] { get }        // by startedAt, newest first
  var running: [Session] { get }            // starting, working, waiting; newest first
  var waitingCount: Int { get }             // sessions with status waiting
  var openQuestionCount: Int { get }        // questions of the sessions that wait
}

/// The one connection of the app to the core. It connects again after each end.
@MainActor final class CoreLink {
  init(store: SessionStore)
  func start()
}

extension Helper {
  /// Unregisters and registers each agent again, and stamps it. Out of a
  /// bundle it does nothing.
  static func registerAgain() async
}

/// Owns the objects of the app and starts them.
@MainActor final class AppDelegate: NSObject, NSApplicationDelegate {
  let agents: Agents
  let store: SessionStore
  let link: CoreLink
  // applicationDidFinishLaunching: agents.state = await Helper.start(),
  // then link.start().
}
```

- [ ] **Step 1: Depend on `MagosProtocol`**

`apps/mac/Package.swift`: `dependencies: [.package(path: "../../packages/protocol")]`, and the target gets `.product(name: "MagosProtocol", package: "protocol")`.
Run: `swift build --package-path apps/mac`
Expected: PASS.

- [ ] **Step 2: Write `SessionStore`**

`replace` sets the overview and the last number; `take` folds with `fold(_:_:)` only when `entry.seq == last + 1`. Both run each closure in `changed`.

- [ ] **Step 3: Write `CoreLink`**

- `NWConnection(to: .unix(path:), using: .tcp)` to `~/Library/Application Support/Magos/core/magos.sock`, on its own serial queue. Each connect gets the next number of a generation; a message of an older generation is dropped.
- At `.ready`: send `Message.hello(Hello(role: .app, version: Constants.version, servo: nil, live: [], last: nil, cursor: nil, overview: true))` with `JSONEncoder`, and `\n`.
- Receive in a loop; cut with `LineCutter` and decode with `JSONDecoder` on the queue, off the main actor. Hand each chunk's messages to the main actor in order with `DispatchQueue.main.async { MainActor.assumeIsolated { … } }`.
- `.welcome` with an overview: `store.replace(overview, stored:)`, `connection = "Connected to the core."`, the count of failed connects is 0.
- `.versionMismatch`, or `.welcome` with no overview: the first time in this run of the app, `await Helper.registerAgain()` and connect at once; after that, `connection` says that the core speaks another version (or has no overview) and that `make app` builds both, and the app goes on connecting after the wait.
- `.entry`: `store.take`; false closes the connection, and the app connects again.
- `LineTooLong`, a line that does not decode, an end, or a failure: cancel the connection, and connect again after 1 s. A connection that ends before its welcome counts as failed. At 3 in a row, `connection` = "The core closed the connection 3 times in a row. Its log: ~/Library/Application Support/Magos/core/log".
- A connect that goes to `.waiting` or `.failed` before `.ready` (no socket, or no core behind it): cancel it, set `connection` = "The core does not answer.", and connect again after 1 s. `NWConnection` does not fail on its own in `.waiting`.
- `MagosApp` gets `@NSApplicationDelegateAdaptor(AppDelegate.self)`; the `Agents` object no longer starts `Helper.start` in its `init`: `AppDelegate` does, and starts `CoreLink` after it returns. The window shows, under the lines of the agents, `store.connection` and one line "N sessions, M waiting for you"; Task 6 replaces that line with the list.

- [ ] **Step 4: Build**

Run: `make check-mac`
Expected: PASS (lint, plists, build, `swift test`).

- [ ] **Step 5: Check the start by hand with no core**

Run: `make app && open apps/mac/.build/Magos.app`; then, while it runs, `launchctl bootout gui/$(id -u)/dev.kalinichenko.magos.core`; then quit the app and run `make app && open apps/mac/.build/Magos.app` again (the new stamp registers the core again).
Expected: the line "N sessions, …" matches `core.db`; after the bootout, the window shows "The core does not answer."; after the second start, the line goes.

- [ ] **Step 6: Commit**

```bash
git add apps/mac
git commit -m "feat: connect the Mac app to the core and fold the live entries"
```

---

### Task 6: The window, the tray, the badge, and the start at login

**Files:**
- Modify: `apps/mac/Sources/Magos/MagosApp.swift`, `apps/mac/Sources/Magos/AppDelegate.swift`
- Create: `apps/mac/Sources/Magos/SessionViews.swift`
- Modify: `apps/mac/Sources/Magos/Helper.swift` (`registerAppOnce`)

**Interfaces:**
- Consumes: `SessionStore`, `CoreLink` (Task 5).
- Produces:

- `AppDelegate` (Task 5) gets: in `applicationDidFinishLaunching`, the login check, `Helper.registerAppOnce()` and the badge hook; `applicationShouldTerminateAfterLastWindowClosed` gives false; `applicationShouldHandleReopen(_:hasVisibleWindows:)` calls `store.show(nil)` when no window is visible.

```swift
extension Helper {
  /// Registers the app with SMAppService.mainApp once, and keeps the mark
  /// "loginItemRegistered" in UserDefaults after a register() that did not
  /// throw. Out of a bundle it does nothing.
  static func registerAppOnce()
}

func stateWords(_ status: Status) -> String
```

- [ ] **Step 1: The scenes**

`MagosApp` has two scenes: `Window("Magos", id: "main")` with `.defaultLaunchBehavior(.suppressed)`, holding the state of the agents (as now), `store.connection`, and the list; and a `MenuBarExtra`. The views take `delegate.store` and `delegate.agents` as `@ObservedObject`.

- [ ] **Step 2: The window at a start**

In `applicationDidFinishLaunching`, the start is at login when `NSAppleEventManager.shared().currentAppleEvent` has the event id `kAEOpenApplication` and its `keyAEPropData` parameter has the enum code `keyAELaunchedAsLogInItem`. A start by hand calls `store.show(nil)`. The label of the `MenuBarExtra` exists from the start: `.onReceive(store.$wantsWindow)` gives the current value at once and each change, so a request made before the label appears is not lost; on true it calls `openWindow(id: "main")` and `NSApp.activate()`, and sets `wantsWindow` back to false. A click on the Dock icon with no window open goes through `applicationShouldHandleReopen`.

- [ ] **Step 3: The views**

- The list: `store.newestFirst`, with `List(selection: $store.selected)`.
- A row: the title, or the harness when the title is empty; `stateWords(status)`; the harness and the model; the time, from `startedAt` to now while the status is `starting`, `working` or `waiting`, and to `endedAt` after it ended (the row reads `endedAt` only for `done`, `failed`, `cancelled` and `lost`); the last step on one line; and, for a session that has not ended with `connected` false, a mark that its computer is not connected.
- The tray label: an icon, and `store.waitingCount` next to it when above 0. Its menu: one item for each of `store.running` (the title and the state words), which calls `store.show(id)`; then "Open Magos" and "Quit Magos".
- The badge: a closure in `store.changed` sets `NSApp.dockTile.badgeLabel` to `String(store.openQuestionCount)`, or nil at 0.

- [ ] **Step 4: Build**

Run: `make check-mac`
Expected: PASS.

- [ ] **Step 5: Check by hand**

Run: `make app && open apps/mac/.build/Magos.app`
Expected: the window opens; closing it leaves the app in the tray and the Dock; a click on the Dock icon opens it again; a click on an item of the tray opens the window with that session selected; System Settings, General, Login Items lists Magos.

- [ ] **Step 6: Commit**

```bash
git add apps/mac
git commit -m "feat: list every session in the window and the tray, with the Dock badge"
```

---

### Task 7: One notification for each question

**Files:**
- Create: `apps/mac/Sources/Magos/Notifier.swift`
- Modify: `apps/mac/Sources/Magos/AppDelegate.swift` (a `let notifier: Notifier`, started in a bundle only)

**Interfaces:**
- Consumes: `SessionStore.changed`, `SessionStore.show` (Tasks 5 and 6).
- Produces:

```swift
@MainActor final class Notifier: NSObject, UNUserNotificationCenterDelegate {
  init(store: SessionStore)
  /// Sets the delegate, asks for .alert once, and hooks update into store.changed.
  func start()
  func update(_ overview: Overview)
}
```

- [ ] **Step 1: Write `update`**

The rule, in this order (the key in `UserDefaults` is `notifiedQuestions`, a list of UUID strings):

```
waitingNow = the ids of the questions of the sessions whose status is waiting
present    = the ids of the questions of every session, whatever its status
before     = the stored set
notified   = before ∩ present          // an id leaves only when its question leaves questions
for each question of a waiting session, not in notified: post it, add its id
removeDeliveredNotifications(withIdentifiers: before − waitingNow)
store notified when it changed
```

A notification: identifier = the question id; title = the session title, or the harness when it is empty; body = the text of the question (`secret` marks the answer, not the text); `userInfo["session"]` = the session id.

- [ ] **Step 2: The delegate**

`didReceive`: `store.show(session)` from `userInfo`. `willPresent`: `[.banner, .list]`, so a notification shows while the app is in front too. Both are `nonisolated` and hop to the main actor.

- [ ] **Step 3: Build**

Run: `make check-mac`
Expected: PASS.

- [ ] **Step 4: Check by hand** (write the Servo and the dispatch script of Task 9, step 3, now)

Expected:
- a question gives one notification and the badge 1;
- a quit and a start of the app, and a restart of the core (`launchctl kickstart -k gui/$(id -u)/dev.kalinichenko.magos.core`), give no second notification;
- an answer from the script removes the notification, and the badge goes;
- a session that ends while its question is open removes its notification;
- a click on a notification opens the window with its session selected.

- [ ] **Step 5: Commit**

```bash
git add apps/mac
git commit -m "feat: notify each new question of a waiting session once"
```

---

### Task 8: The docs and the records

**Files:**
- Create: `docs/adr/0008-a-client-gets-the-overview-at-connect.md`
- Modify: `docs/ARCHITECTURE.md:14-15,23-24,36-39,47-49`, its index of ADRs
- Modify: `docs/adr/0003-control-protocol-v1.md:74-78,99-101,167-168`, and a `## Updates` heading after its Date line
- Modify: `docs/pdr/0023-agent-look.md` (a `## Got in the way` section), `docs/pdr/0018-thread.md` (`## Checked`)
- Modify: `CLAUDE.md` (the `make app` item)

- [ ] **Step 1: Write ADR 0008**

"0008 A client gets the overview of the sessions at connect", status accepted, date 2026-12-02, in the template of ADR 0007. Context: the table of *The measure* in the spec, copied as it is, and the numbers of Task 9, step 1. Options: the overview at connect; the whole log with a fast fold (about 1 to 1.5 s for 100,000 entries, 10 s and 700 MB for a million); a cursor and an overview on the app's disk. Consequences, good: a start of the app at any size of the log. Bad: the ceiling near 15,000 sessions, and its way past; the overview carries the open questions whole and the first lines of the prompts and of the steps, so it is a second carrier of the text of a thread, beside `entry`, and the filter of #61 covers it too (ADR 0006); a new field of `Session` is optional or raises the version. Invariants: none. Confirmation: `TestOverviewAtConnect`, `TestOverviewWhileEntriesCome`, the case files. Add its line to the index in `docs/ARCHITECTURE.md`.

- [ ] **Step 2: Correct ADR 0003 and the architecture file**

ADR 0003: correct the three passages in place, and add one line for each under `## Updates`, as `- 2026-12-02 #16: <section>. Was: "<the old words>".` The passages: the hello of a client and `reset` (a client can ask for the overview instead, ADR 0008); "So a client that connects again gets each entry once, with no gap" (or each entry after its overview); "and a client with no cursor reads the whole log. #16 measures when that gets slow" (the measure of #16, and ADR 0008).

`docs/ARCHITECTURE.md`: the app connects to the core in #16, not #15 (`:14-15`, `:23-24`), and gets the overview at connect; `fold.go` holds the fold in place (`:36-39`); `MagosProtocol` has a second hand-written file, `Lines.swift` (`:47-49`); the Mac app depends on `MagosProtocol`.

- [ ] **Step 3: The PDRs and `CLAUDE.md`**

- PDR 0023, new `## Got in the way`: `- 2026-12-02 #16: the list shows the seven statuses of the protocol; prOpen and merged are no status of a session, and #19 decides the map of the eight states of a character.`
- PDR 0018, `## Checked`: `- 2026-12-02 #16: the app posts one notification for each question of a waiting session, and the Dock badge counts the open questions, while the app runs.`
- `CLAUDE.md`, `make app`: the app registers itself once as a login item, opens no window at login, and connects to the core; "System Settings, General, Login Items turns them off" names the app too.

- [ ] **Step 4: Check the links**

Run: `grep -n "0008" docs/ARCHITECTURE.md docs/adr/0003-control-protocol-v1.md`
Expected: the index line and the ADR 0003 references resolve to the new file name.

- [ ] **Step 5: Commit**

```bash
git add docs CLAUDE.md
git commit -m "docs: record the overview at connect in ADR 0008 and correct the docs it changes"
```

---

### Task 9: The measure, the hand check, and the gate

**Files:** none in the repository; scratch code only in the session's scratchpad.

- [ ] **Step 1: The measure again**

Run `BenchmarkFold` (Task 2, step 4). Measure the start of the core on 100,000 entries and 1,000 sessions with the scratch test `scratchpad/corebench/internal/core/measure_test.go`, before and after, in the same sitting: before, in a temporary worktree of `origin/main` (`git worktree add --detach <scratchpad>/main origin/main`, then remove it); after, on the branch. Copy the test into `apps/magos/internal/core/` of each, run `go -C apps/magos test -count=1 -run TestMeasureLoad -v ./internal/core/`, and delete it at once. Then, with the scratch package `scratchpad/swiftbench`, decode in release one welcome line of 1,000 sessions, each with a `lastStep` of 100 scalars and one open question, and fold 1,000 entries into it.
Expected: the start on the branch well under the time on main; the welcome decodes and folds in well under 1 s (the anti-goal). The numbers go into the PR description and into ADR 0008.

- [ ] **Step 2: Build and open the app**

Run: `make app && open apps/mac/.build/Magos.app`
Expected: the core and the Servo are registered; the window opens.

- [ ] **Step 3: The dispatch script**

In the scratchpad: run a second Servo by hand with the script harness, `MAGOS_SCRIPT_HARNESS=1 go -C apps/magos run . servo --data <scratchpad>/servo --core ~/Library/Application\ Support/Magos/core/magos.sock`, and a small Go program that connects as a client and dispatches three scripted sessions to that Servo's id (from `<scratchpad>/servo/id`): one that works and ends `done`, one that asks a question and waits, and one that works for 60 s. It answers the question when told.
Expected: the window and the tray show the three states; the tray count and the badge show 1; one notification.

- [ ] **Step 4: The restarts and the login**

Expected:
- a quit and a start of the app, and `launchctl kickstart -k` of the core, give no second notification;
- the answer from the script removes the notification and the badge;
- a log out and a log in start the app with no window, and the tray works;
- a quit and a start from the Finder open the window.

If the start at login opens the window, stop: the Apple event has no login mark on macOS 27, and the owner chooses (spec, *The window at a start*).

- [ ] **Step 5: The gate**

Run: `make check`
Expected: PASS on every part; the themes part runs or says why it is skipped.

## After the merge

Not tasks of this plan: *Finishing* of `craft:github` adds the line about the overview to #61, `Done in #<PR>.` to #63, and takes the label `in progress` off #16 and #63.
