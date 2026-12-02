# The list of sessions, the tray and the overview at connect (#16)

- Date: 2026-12-02
- Issue: #16 Show every session's state in a list and the tray, and
  measure the fold of the whole log at a start
- Status: approved

## The start of the feature

**Problem:** The owner runs several sessions at once, but cannot see in
Magos.app which of them works, waits for an answer or failed: the
window shows only the state of the two LaunchAgents, and the app does
not connect to the core.

**Touches:**

- `apps/mac/Sources/Magos/MagosApp.swift:7`: one window with the state
  of the two agents, and no connection to the core.
- `apps/mac/Package.swift:4`: the app does not depend on the Swift
  package `MagosProtocol`.
- `packages/protocol/Sources/MagosProtocol/Fold.swift:4`: the fold of
  the log into an `Overview`, in Swift.
- `packages/protocol/schema.json:48`: `Session` has no title, no model
  and no times.
- `apps/magos/internal/core/clients.go:10`: the core streams the log to
  a client from its cursor; with no cursor, from entry 1.
- `apps/magos/internal/protocol/fold.go:13,20`: `Fold` copies the list
  of sessions at each entry.
- `apps/magos/internal/core/core.go:138`: the core folds the whole log
  at each start.
- `apps/magos/internal/core/servos.go:86,192,222`: at each connect of a
  Servo, the core notes each session of it and looks each one up in a
  list.
- `apps/magos/client_test.go:17`: a Go client of the core for the tests,
  with the reconnect, the cursor, the fold and a check of the number of
  each entry.

## The product report

The full depth: two readers, Fable and Codex, each with a web search,
merged in the main session on 2026-12-02.

**Verdict:** do it another way

**Why:**

- Ready now: the list, the tray, a notification for each question and
  the Dock badge. The protocol gives the status, the open questions and
  the last step. The model and the times come cheap from the log
  (`Started.model`, the `at` of each entry). Only the app's connection
  to the core is missing.
- No source of data for "PR open" and "merged": no event carries a pull
  request, and the adapters #10 and #11 are open.
- No number for "stuck": "a wait longer than usual" needs real sessions,
  and none has run.
- No value in M1 for the computer of a session: M1 runs on one Mac.
- The count of the sessions that wait goes wrong in two places:
  `turnEnded` sets `waiting` with no question (`fold.go:68`), and an
  ended session keeps its open questions (the defect in #63).
- Codex: a question can be secret (`schema.json:33`), and the replay of
  the log must not notify old questions again. Fable: who notifies when
  the app is quit.

**Options:**

1. (recommended) Now: the connection, the list, the tray, the
   notifications, the badge, and a fast fold. Later, in issues of their
   own: the states of a pull request, "stuck" and the computer.
2. All of #16 after #10 and #11: the list waits for two adapters, and
   "stuck" still has no number.
3. Nothing in the app; a menu-bar tool on the hooks of Claude Code: no
   Codex, and no answer in Magos.

**Rests on:** the scripted sessions of the Servo give the events in the
same order as the real ones. Cheapest test: the first real session of
#10.

**Touches decisions:** PDR 0023: its eight states of a character do
not map onto the seven statuses of the protocol; #19 decides the map.
PDR 0002: the line of M1 on the states needs #10 or #11 too. The spec of
#9: "when that read gets slow" gets its numbers here.

**Sources:** https://github.com/poorfish/ClaudeDot,
https://github.com/m1ckc3s/claude-status-bar,
https://code.claude.com/docs/en/hooks, the Apple Developer Program
License Agreement, Attachment 1 §4.

## The owner's decisions

On 2026-12-02 the owner decided:

- A pull request is no state of a session. Most sessions write no code
  (`docs/PRODUCT.md`). A pull request is a link that a session makes, a
  `link` event, as a site or a document, and the thread shows it (#15).
  The statuses of the protocol are the states of the list. #16, the
  done-when of M1 and #19 are corrected.
- "Stuck" waits for the timings of #17: #70. The computer of a session
  comes with the second computer of M3: #71.
- The app gets the state of the sessions from the core at connect, not
  by a read of the whole log (*Approaches*).
- At login the app opens no window; at a start by hand it opens the
  window.
- The owner checked these calls and did not change them: the row of a
  session, the counts of the tray and of the badge, the questions of an
  ended session, the notifications while the app runs and the app at
  login, the version check in #16.

## Intent

The owner sees at a glance which sessions work, which wait for an
answer, and which ended, in the window and in the menu bar, and gets a
notification for each question. The app connects to the core for the
first time, and the start of the core and of the app stays fast as the
log grows.

## Goals

1. The app connects to the core, gets the overview of the sessions at
   connect and each new entry after it, and connects again when the
   core restarts.
2. The window lists every session; the tray shows how many wait for the
   person, and lists the running ones; the Dock badge counts the open
   questions; each new question gets one notification.
3. The fold of the core takes time in proportion to the entries, not to
   the entries times the sessions. The numbers of the measure are
   written down.
4. A session that ended has no open question (the part of #63).

## Non-goals

- The thread of a session, the card of a question, an answer from the
  app (#15). A click on a notification selects the session in the
  list, until #15.
- The characters of the agents in the rows (#19).
- "Stuck" (#70), the computer of a session (#71), the states of a pull
  request.
- Notifications of other events, and sounds (#36).
- A snapshot of the core's own state on disk. The core still folds its
  log at its start.
- Archiving of finished sessions (#52).

## Anti-goals

The work fails, even when it runs, if any of these happens:

- A question gets a second notification after a restart of the app or
  of the core.
- The tray or the badge counts a session that ended.
- The overview at connect and the entries after it leave a gap or give
  one entry twice.
- Go and Swift give different overviews for the same entries.
- The app takes more than a second to show the list after the core
  answers, whatever the size of the log.

## Constraints

- Swift 6.4 on the Command Line Tools: no macros, so `ObservableObject`
  and `@StateObject`, as in `MagosApp.swift` now. macOS 27.
- `swift test` ran only for `packages/protocol` (`make check-mac`), and
  code that needs a test went there. Round 3 of the review found three
  defects in the bookkeeping of the notifications, so the app got a test
  target: `Notices.swift` and its tests (review of #16).
- No new dependency: Network.framework, UserNotifications, AppKit and
  ServiceManagement come with macOS.
- Protocol v1 keeps its version: each new field is optional or lives
  only in the overview (ADR 0003).
- A welcome is one line, at most 16 MiB.
- The fold stays the same rules in Go and in Swift; the case files prove
  it.

## Approaches

The main choice was how the app gets the state of the sessions at its
start.

- **The overview at connect** (chosen). The hello of a client asks for
  it; the welcome carries the core's overview, and the stream starts
  after the last entry in it. The start is fast at any size of the log.
  Cost: two optional fields of the protocol, and an ADR.
- **The whole log at each start, with a fast fold.** No change of the
  protocol. Measured: about 1 to 1.5 s for 100,000 entries, and linear:
  about 10 s and 700 MB over the socket for a million. Rejected: the
  core holds the overview already, and a client that only shows the
  state does not need the history.
- **A cursor and an overview on the app's disk.** Fast too, but a second
  store of the state, outside the core, which can drift from the log.

## The measure

On a copy of the module outside the repository, on 2026-12-02, on the
owner's Mac:

| What | Entries | Sessions | Time |
|---|---|---|---|
| Go `Fold` | 10,000 | 100 | 31 ms |
| Go `Fold` | 100,000 | 1,000 | 1.3 s |
| Go `Fold` | 1,000,000 | 1,000 | 10.7 s |
| The start of the core (`load`), tool results of 1 KiB | 100,000 | 1,000 | 2.2 s; the read of SQLite alone 0.36 s |
| Go fold in place, with a map by id | 1,000,000 | 10,000 | 57 ms |
| Swift `fold`, release | 100,000 | 1,000 | 2.4 s |
| Swift decode of the lines (71 MB) | 100,000 | | 0.68 s |

The cost is the copy of the list of sessions at each entry, not the
read. In place, the fold costs about 5 % of the read.

## The design

### The protocol

`packages/protocol/schema.json` gets:

- `Hello.overview: bool?`: a client asks for the overview. The core
  reads it only in the hello of a client.
- `Welcome.overview: Overview?`: the overview of the core when the
  welcome leaves, for a client that asked. `stored` gives the number of
  the last entry that the overview holds, and the stream to that client
  starts with the entry after it. The core then does not read the
  cursor of the hello, and `reset` is false. The log has no gap, so the
  client checks that each entry has the next number, as
  `client_test.go:129` does.
- `Session.title: string`: the first line of the prompt of the
  dispatch.
- `Session.model: string?`: from `started`.
- `Session.startedAt: int`: the `at` of the `dispatched` entry.
- `Session.endedAt: int?`: the `at` of `ended` or `sessionLost`.

`go -C apps/magos generate ./...` writes the Go and the Swift types
again. A client with no `overview` in its hello gets what it gets
today, so the clients of `TestTwoProcesses` stay as they are.
`samples.jsonl` gets a hello with the flag and a welcome with an
overview (ADR 0004).

`Session` goes on the wire for the first time, inside the welcome. So
from now on, a new field of `Session` is optional, or it raises the
version: Swift refuses a whole welcome with a required key missing.

The ADR of the pull request: "0008 A client gets the overview of the
sessions at connect". It also says:

- The overview carries the open questions whole, and the first lines of
  the prompts and of the steps. It is a second carrier of the text of a
  thread, beside `entry`, so the filter of #61 covers it too (ADR 0006).
- The ceiling of the welcome (below).

### The fold

The rules of both languages change in the same way:

- `dispatched` sets `title` and `startedAt`; `started` sets `model`;
  `ended` and `sessionLost` set `endedAt`.
- `ended` empties the open questions of the session. `sessionLost`
  keeps them: its run can resume and take the answer (#14). So the core
  finds no open question for an answer to an ended session, and its
  reason of the refusal changes: the tests of the answers say which.
- The row uses `endedAt` only while the status is `done`, `failed`,
  `cancelled` or `lost`. How a resume clears it is for #14.
- `title` and `lastStep` are one line: the text with every `\n` and `\r`
  at its start dropped, up to its next `\n` or `\r`, at most 100 Unicode
  scalars. A `\r` ends a line in a menu item and a notification too
  (review of #16). Both languages work on Unicode scalars: Go on runes,
  Swift on `unicodeScalars`, also for the search of the end (in a Swift
  `String`, `"\r\n"` is one character, and `firstIndex(of: "\n")` does
  not find it). So both cut at the same place.
  So the overview stays small: a prompt or a text of an agent can be
  many kilobytes.

Go has one fold, in place. A hand-written type in
`internal/protocol/fold.go` holds the `Overview` and a map from the id
of a session to its index; its method folds one entry into it, and
another method gives a deep copy of the overview: the sessions and the
questions of each. The function `Fold` goes, and its callers in the
tests use the type. The core keeps one, and `core.session` uses the
map, so `refusal`, the replay of a Servo, the commands and the fetches
find a session at once. `noted` stays a list: it keeps the order of the
`sessionLost` entries, and one scan for each forward is cheap.

The Swift `fold` stays a function that gives a new overview: the app
folds only the live entries now, and the case files test it as they
do.

Because the core changes its overview in place, the welcome gets the
deep copy, made under `c.mu`: the writer of the connection encodes it
later, outside the lock. A copy of one level is not enough: `answered`
moves the questions of a session in place.

**The ceiling.** A welcome holds every session and every open question.
At about 1 KB a session after the cut, it passes 16 MiB near 15,000
sessions, or sooner with very long questions: the questions of the
harnesses are short (#4), but a question keeps its whole text, and a
lost session keeps its questions. Past the ceiling, the writer refuses
the welcome and closes the connection (`line.go:81`). A `ponytail:`
comment names the ceiling and the way past it: send the sessions that
have not ended, or pages. The app shows the reason after three closed
connects in a row, with the path of the core's log.

### The core

- `helloClient`: with `overview`, the welcome carries the copy of the
  overview and, in `stored`, the last number of the log, and the stream
  starts after that number. All three are read under `c.mu`, and each
  entry is stored and folded under it (`core.go:167`), so no entry
  falls between them.
- `load` and `addEntry` fold in place.

### The app

`apps/mac/Package.swift` depends on `packages/protocol` by its path.

- **The connection.** `NWConnection` to the Unix socket
  `~/Library/Application Support/Magos/core/magos.sock`, after
  `Helper.start` returns: before that, an old core can still run. The
  app sends a hello with the role `app`, version 1 and
  `overview: true`. It reads one message a line, at most 16 MiB; a
  longer line closes the connection. The cut into lines is in
  `MagosProtocol`, as `line.go` is in Go, so `swift test` covers it: the
  line readers of Foundation also cut at U+2028 and U+0085, which Go
  writes raw inside a JSON string. When the connection
  ends, the app connects again after a short wait, and asks for the
  overview again: the app keeps no cursor. A message of an older
  connection is dropped: the Swift fold of an entry is not idempotent.
- **A version mismatch,** and a welcome with no overview (a core from
  before ADR 0008, with version 1 too): the app registers its agents
  again (`unregister()`, then `register()`), connects again, and shows
  the problem when it comes again (from #12). The app never folds the
  log from entry 1: the old questions would pass through "open" and get
  notifications.
- **An entry with a gap.** An entry whose number is not the next one
  closes the connection, and the app connects again.
- **The state.** One `ObservableObject` on the main actor holds the
  overview: the welcome replaces it, and each entry folds into it. The
  window, the tray, the badge and the notifications read it.
- **A Servo that is not connected.** A session that has not ended, with
  `connected: false`, keeps its state, its place in the counts and its
  notification: the core keeps an answer to it until its Servo comes
  back (`commands.go:160`). Its row says that its computer is not
  connected.
- **The words of the states:** working (`starting`, `working`),
  waiting for you (`waiting`), done, failed, cancelled, lost.
- **The window** lists every session, the newest first. A row shows the
  title, the state, the harness and the model, the time (from
  `startedAt` to now while it runs, to `endedAt` after it ends), and
  the last step. Above the list: the state of the agents, as now, and
  of the connection.
- **The tray** (`MenuBarExtra`) shows the count of the sessions that
  wait for the person, and lists the sessions that run: `starting`,
  `working` and `waiting`. An item opens the window with that session
  selected. Its menu starts with the line about the connection, so a
  list that the core no longer updates says so (review of #16).
- **The Dock badge** (`NSApp.dockTile.badgeLabel`) counts the open
  questions of the sessions that wait; with none, no badge.
- **The notifications.** The app asks for the permission of alerts and
  badges at its first start. After each welcome and each entry, it posts
  one notification for each question of a waiting session that it has
  not notified yet, while the person allows notifications: it reads the
  settings again for each new question and when the app comes to the
  front, and a question that it could not post waits for the next read
  (review of #16).
  The id of the notification is the id of the question. The ids that it
  notified are kept in `UserDefaults`. An id leaves the set when its
  question leaves the `questions` of its session: so a question of a
  lost session that resumes (#14) gets no second notification. It
  leaves it too when its post fails, so that a later read posts it
  again (review of #16). A
  delivered notification leaves the Notification Center when its
  question leaves `questions`, or when its session no longer waits. A
  notification shows the title of the session and the text of the
  question: `secret` marks the answer, not the text. A click opens the
  window with the session selected.
- **At login.** The app registers itself with `SMAppService.mainApp`
  when this copy is not the copy that it registered last, and keeps the
  path of this copy in `UserDefaults`: a registration at each start
  would undo the person's turn-off in System Settings, General, Login
  Items. As with the agents (#12), the copy that opened last starts at
  login, and a start of another copy registers again (review of #16). The notifications come
  only while the app runs.
- **The window at a start.** At login the app opens no window: the
  tray, the badge and the notifications work, and a click on the Dock
  icon or on an item of the tray opens the window. At a start by hand,
  the window opens. The app tells the two apart by the Apple event that
  opens it: at login, its `keyAEPropData` is `keyAELaunchedAsLogInItem`.
  Apple does not document that a start by `SMAppService.mainApp` sets
  it, and public reports differ. If a real login on macOS 27 does not
  set it, the builder stops and brings the choice to the owner: no
  window at any start, or a LaunchAgent that starts the app with an
  argument.
- Out of a bundle, as with `swift run`, the app does not touch the
  notifications, as `Helper.start` does not register the agents.

### Docs and records in the same pull request

- ADR 0008, and its line in the index of `docs/ARCHITECTURE.md`.
- ADR 0003, a line under `## Updates` for "a client with no cursor
  reads the whole log. #16 measures" (`:167-168`), the one passage that
  becomes false. The passages on the cursor and `reset` of a client
  (`:74-78`) and "gets each entry once" (`:99-101`) stay as they are:
  they still hold for a client with a cursor, and ADR 0008 says that it
  adds to them (the review of the architecture in the review of #16).
- `docs/ARCHITECTURE.md`: the app connects to the core in #16, not #15
  (`:14-15`, `:23-24`), and gets the overview at connect; `fold.go`
  holds the fold in place; `MagosProtocol` holds a second hand-written
  file, the cut into lines (`:47-49`); the Mac app depends on
  `MagosProtocol`.
- #61: the filter covers the overview of the welcome too.
- PDR 0023, *Got in the way*: the list shows the statuses of the
  protocol; `prOpen` and `merged` get no status of a session (#16,
  #19).
- PDR 0018, *Checked*: one notification for each question and the badge,
  while the app runs.
- `CLAUDE.md`, if a command or a check changes.
- #63: `Done in #<PR>.` under its part on ended sessions.

## My calls, for the owner to check

- `overview` in the hello, not a new message kind: the welcome already
  answers each hello once. `stored` gives its position, so the schema
  gets no field for it.
- The app asks for the overview at each connect, and keeps no cursor: on
  one Mac a connect is rare, and the overview is small. The iPhone app
  (#26), on a mobile link, may want a cursor next to it.
- A session of a Servo that is not connected stays in the counts.
- The numbers of the measure are in this spec and in ADR 0008; a
  `BenchmarkFold` in `fold_test.go` measures the fold again, and
  `make check` does not run it.
- The cut of `title` and `lastStep` to one line of 100 Unicode scalars.
- The Swift fold stays a pure function; only Go folds in place.
- A notification shows the text of the question. macOS hides its preview
  on a locked screen by the person's setting.
- The ids of the notified questions in `UserDefaults`, not in the core:
  only this app notifies.
- The start at login is told by the Apple event that opens the app, and
  the hand check proves it at a real login.

## Left to the builder

- The look of the row and of the tray, inside the words above.
- The wait before a new connect, and how the window shows that the core
  does not answer.
- The names of the Swift types and files in the app.

## How we know it works

- The case files: a new hand case with a long prompt of several lines,
  a `\r\n`, `\n` at the start, and non-ASCII text, and a question of a
  session that ends. Go and Swift give its overview. The other cases
  are recorded again with `-record-cases`, and the hand cases get the
  new fields by hand.
- A Go test of the copy: copy the overview, fold more entries into the
  type, and the encoding of the copy does not change. It replaces the
  check that `Fold` does not change its input (`fold_test.go:36-47`).
- A Go test of the core: a client with `overview` gets the overview in
  the welcome, equal to the fold of `core.db`, `stored` equal to the
  last entry, and then the entries from the next number on, with no
  gap, also while entries come during its hello. A `toolResult` among
  them shows a lost entry that changes no session.
- `swift test`: the cut into lines, with a line of exactly 16 MiB, a
  longer one, a line that comes in many pieces, and a line with a raw
  U+2028.
- The measure again on the branch: `BenchmarkFold`, and the start of
  the core on 100,000 entries and 1,000 sessions, before and after.
- By hand, with `make app`: three scripted sessions, one of them with a
  question, dispatched by a throwaway script in the session's
  scratchpad, not in the repository. Their titles show the JSON of
  their steps, which is fine for this check. The window and the tray
  show their states; one notification for the question; the badge
  shows 1; a restart of the core and of the app gives no second
  notification. A log out and a log in start the app with no window; a
  quit and a start from the Finder open the window.
- `make check`.
