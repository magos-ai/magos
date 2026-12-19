# Resume the runs of a Servo after a restart Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** After a restart of the Servo, for any cause, each session that
had not ended resumes in the state it had, and the link of the Servo
stays up at each connect (#14).

**Architecture:** The Servo keeps its events with no ack and the state
of each run in its own SQLite file `servo.db`. At its start it kills
the old harness by a record of its process id and start time, lists
its runs as live in the hello, and after the first welcome resumes
each run with `claude --resume` or `thread/resume`. The core changes
only two bugs: it sends the forwards that waited in turns, and one
check of a body serves the core and the Servo.

**Tech Stack:** Go (`apps/magos/go.mod`), `modernc.org/sqlite`,
`golang.org/x/sys/unix`, `encoding/json/v2`.

**Spec:** `docs/superpowers/specs/2026-12-18-resume-runs-design.md`.
Read it before each task: this plan argues from it.

## Global Constraints

- Before the first edit of a `.go` file, load `craft:go-conventions`.
- No change of the control protocol or its schema; no change of the
  fold, the overview or the app.
- I-1, I-2, I-8: `internal/sqlite` imports neither `internal/core` nor
  `internal/servo`; `internal/protocol` imports neither.
- `servo.db`, `servo.db-wal` and `servo.db-shm` have the mode 0600
  (ADR 0015).
- SQLite only through `modernc.org/sqlite`, with no cgo (ADR 0005).
- The message of a cut turn, word for word: "Magos restarted this
  session, and your last turn was cut. Before you do a step again,
  check what you already did, such as a commit, a push, a pull request
  or a comment. Then go on with the task."
- The line before the texts of the person, word for word: "Before the
  restart the person sent these messages. Some of them can be in your
  history already:". The line and each text are joined with a blank
  line ("\n\n").
- The end of a crash loop: `failed` with the text "Magos restarted
  this session 3 times within a minute each, and stopped it".
- A quick resume is one within 60 s of the last resume of the same
  run; at 3 quick resumes of a cut turn the run does not resume.
- A harness that a signal ended waits up to `quitWait` (5 s) for the
  stop of the Servo.
- A write to `servo.db` that fails stops the Servo with the error. A
  `servo.db` that does not open stops its start.
- The lint: no `//nolint`; a false finding goes to `.golangci.yml`. The
  `if err = f(); err != nil` form goes on two lines
  (`apps/magos/AGENTS.md`).
- Comments and commit messages in English, in the style of the code
  around them. No `Co-Authored-By:`.
- The check: `PATH=$HOME/go/bin:$PATH make check-magos` from the root
  of the repository.

## Review Focus

- A Servo that restarts again while its resumes start: the second
  start must kill the resumed harness by its new record, so a run
  never has two harness processes (Task 7:
  `TestRestartDuringAResumeLeavesOneHarness`).
- A run whose folder is gone, as when the person deleted
  `sessions/<id>` or the clone: the resume fails once as `failed`, its
  row goes, and the next start does not try again (Task 7:
  `TestResumeWithNoFolderFails`).
- Three runs that resume at once: each gets its own harness, and the
  numbers of their events run on with no gap and no copy (Task 7:
  `TestThreeRunsResume`).
- A data folder of an older `magos`, with no `servo.db`: the first
  start makes it and runs as before (Task 5:
  `TestFirstStartMakesTheStore`).
- The numbers after a restart: a new event gets a number past each
  number on disk and past `stored` of the welcome (Task 5:
  `TestNumbersRunOnAfterARestart`).

---

### Task 1: Measure real resumes (the gate of *Rests on*)

No code of the repository changes in this task. Its result decides
whether the rest of the plan runs.

**Files:** scripts and notes in the session's scratchpad only.

- [ ] **Step 1: Measure Claude Code.** Write a throwaway script that
  runs `claude` with the arguments of `claudeArgs` and the settings of
  `claudeSettings(nil)`, `--model haiku`, `--session-id <uuid>`, in a
  new temp folder, with the prompt "Run `sleep 20` with the Bash tool,
  then say done." as a stream-json user message. When a `tool_use` of
  Bash comes, send SIGKILL to the group. Then run `claude` with
  `--resume <uuid>` in place of `--session-id`, and write the message
  of a cut turn (*Global Constraints*) as a user message. Count it a
  pass when a `result` line comes with no error and the agent says
  done. Run it 5 times.
- [ ] **Step 2: Measure Codex.** The same with `codex app-server
  --disable memories`, `gpt-6-luna` at low effort: `initialize`,
  `initialized`, `thread/start` with the parameters of
  `codex.go:96-98`, `turn/start` with the prompt; at
  `item/started` of a command, SIGKILL; then a new process:
  `initialize`, `initialized`, `thread/resume` with the thread id, the
  same three parameters and `excludeTurns: true`, then `turn/start`
  with the message of a cut turn. A pass: `turn/completed` with the
  status `completed`. Run it 5 times.
- [ ] **Step 3: Record the facts for Tasks 6 and 7.** Keep in the
  scratchpad, for each harness: the first lines of a resumed process
  (does an idle `claude --resume` print anything before its first
  message; does it print a `tool_result` for an old call), the result
  of `thread/resume` (does it give `model`), one run with a question
  open at the kill, answered by a user message, and one resume of an
  idle session, with a send after it.
- [ ] **Step 4: Decide.** At 4 or 5 passes of 5 for each harness, go on
  to Task 2. Below 4 for a harness, stop the plan and give the owner the
  counts and the failing lines.

The spec puts the recordings in the first task. A recorded case needs a
Servo that restarts, so this task measures and keeps the raw lines, and
Task 8 records the cases through the adapters.

### Task 2: Move the open and the migrations of SQLite into `internal/sqlite`

A move with no change of behaviour: its own commit, before the
feature.

**Files:**
- Create: `apps/magos/internal/sqlite/sqlite.go`
- Modify: `apps/magos/internal/core/store.go:23-171`

**Interfaces:**
- Produces: `func Open(path string, migrations fs.FS) (*sql.DB, error)`
  in package `sqlite`. It opens `path` with the pragmas of
  `store.go:40-41`, one connection, runs the `NNNN_name.sql` files at
  the root of `migrations` with `checkNumbers` and `PRAGMA
  user_version`, and gives `path`, `path-wal` and `path-shm` the mode
  0600. Its error texts name `filepath.Base(path)`, so the core's texts
  stay as they are ("core.db is version %d, and this magos knows %d:
  run a newer magos").

- [ ] **Step 1: Move the code.** `checkNumbers`, `migrate`,
  `runMigration`, the DSN and the chmod loop go to `sqlite.go`.
  `openStore` calls `sqlite.Open(filepath.Join(dir, "core.db"),
  sub)`, where `sub` is `fs.Sub(migrationFiles, "migrations")`, and
  keeps `init` for the id of the core.
- [ ] **Step 2: Run the tests of the core.**
  Run: `go -C apps/magos test -race -count=1 ./internal/core`
  Expected: PASS, with no test changed.
- [ ] **Step 3: Commit.**
  `refactor: move the open and the migrations of SQLite into internal/sqlite`

### Task 3: One check of a body, which the Servo and the core both use

**Files:**
- Modify: `apps/magos/internal/protocol/line.go`
- Modify: `apps/magos/internal/servo/fit.go:46-58`
- Modify: `apps/magos/internal/core/store.go:196-206`
- Test: `apps/magos/internal/servo/sessions_test.go` (beside
  `TestEventThatDoesNotEncodeEndsItsSession`)

**Interfaces:**
- Produces: `func MarshalBody(b EventBody) ([]byte, error)` in package
  `protocol`: `Marshal`, then `Unmarshal` into an `EventBody`; an error
  of either is its error.

- [ ] **Step 1: Write the failing test** `TestEventThatDoesNotDecodeEndsItsSession`:
  a session emits `protocol.Question{ID: uuid.NewV7(), Header: "h",
  Text: "t"}` with a nil `Form`. Assert that the next event of the
  session is `Ended` with `Outcome == protocol.EndingFailed`, and that
  no `Question` is in the queue.
- [ ] **Step 2: Run it.**
  Run: `go -C apps/magos test -race -count=1 -run TestEventThatDoesNotDecodeEndsItsSession ./internal/servo`
  Expected: FAIL: the question is queued.
- [ ] **Step 3: Implement `MarshalBody`**, and call it in `fitTexts`
  in place of `protocol.Marshal`, and in `store.add` in place of its
  `Marshal` and `Unmarshal` pair, with `errUnreadable` as today.
- [ ] **Step 4: Run the tests of the protocol, the Servo and the core.**
  Run: `go -C apps/magos test -race -count=1 ./internal/protocol ./internal/servo ./internal/core`
  Expected: PASS.
- [ ] **Step 5: Commit.**
  `fix: end a session whose event does not decode, so the core keeps the link of its Servo`

### Task 4: The core sends the forwards that waited in turns

**Files:**
- Modify: `apps/magos/internal/core/servos.go:194-225` (`finishReplay`)
- Modify: `apps/magos/internal/core/servos.go:30` (`servoConn`)
- Modify: `apps/magos/internal/core/commands.go:245-249` (`forward`)
- Test: `apps/magos/internal/core/core_test.go`

**Interfaces:**
- Produces: `servoConn.drained bool`: true once the forwards that
  waited at the replay have all gone; `forward` sends a send, a reply
  or a stop at once only when it is true.
- Produces: `func (c *core) drain(sc *servoConn, waiting []protocol.LogEntry)`,
  a goroutine that `finishReplay` starts.

- [ ] **Step 1: Write the failing test** `TestManyWaitingForwardsReachTheServo`:
  a session of a Servo that is away gets 100 sends. The Servo connects
  with the session live. Assert that the Servo reads 100 `Send`
  messages, in the order of the log, each once, and that its
  connection stays open after them.
- [ ] **Step 2: Run it.**
  Run: `go -C apps/magos test -race -count=1 -run TestManyWaitingForwardsReachTheServo ./internal/core`
  Expected: FAIL: the connection closes ("its queue of 64 messages is
  full").
- [ ] **Step 3: Implement.** `finishReplay` sets `replayed`, collects
  `waiting` as today, and starts `drain` in place of the `send` loop.
  `drain` puts each forward with `sc.put`, outside `c.mu`. Then, under
  `c.mu`, it looks in `pending` for the forwards of this Servo with a
  higher seq than the last one it put; it puts those too, and sets
  `drained` only when none is left. A connection that closes ends
  `drain`. Delete the `ponytail:` comment of `finishReplay`.
  `drained` is the spec's "the replay counts as not ended" for the
  forwards only: `replayed` stays as it is, so `event` does not call
  `finishReplay` again while `drain` runs.
- [ ] **Step 4: Run the tests of the core.**
  Run: `go -C apps/magos test -race -count=1 ./internal/core`
  Expected: PASS.
- [ ] **Step 5: Commit.**
  `fix: send the forwards that waited for a Servo in turns, so its connection stays open`

### Task 5: The store of the Servo, and the queue on disk

**Files:**
- Create: `apps/magos/internal/servo/store.go`
- Create: `apps/magos/internal/servo/migrations/0001_runs.sql`
- Create: `apps/magos/internal/servo/runs.go` (the types of a run)
- Modify: `apps/magos/internal/servo/servo.go` (`servo`, `newServo`,
  `Run`)
- Modify: `apps/magos/internal/servo/link.go` (`welcome`, `drop`,
  `number`, `run`)
- Modify: `apps/magos/internal/servo/sessions.go` (`session`,
  `forward`, `follow`, `awaits`, `waitsForPerson`)
- Modify: `apps/magos/internal/servo/harness.go:213-220` (`busy`)
- Test: `apps/magos/internal/servo/store_test.go`,
  `apps/magos/internal/servo/servo_test.go`

**Interfaces:**
- Produces, in `runs.go`:

  ```go
  // runState is the state of a run that a resume needs. Its JSON is the
  // column state of the table runs.
  type runState struct {
  	Own     bool         `json:"own"`     // the harness has its own session
  	Idle    bool         `json:"idle"`
  	Stopped bool         `json:"stopped"` // a stop was taken
  	Asked   []askedEntry `json:"asked"`   // each question that is open, or whose reply is not read yet
  	Texts   []keptText   `json:"texts"`   // the prompt and the sends that a turn has not read
  	Step    int          `json:"step"`    // the script of the tests: the next step
  }

  type askedEntry struct {
  	Question protocol.Question `json:"question"`
  	Reply    *protocol.Reply   `json:"reply,omitzero"`
  	Wrote    bool              `json:"wrote"`
  }

  type keptText struct {
  	ID    uuid.UUID `json:"id"` // the id of the start or of the send
  	Text  string    `json:"text"`
  	Wrote bool      `json:"wrote"`
  }

  // run is one row of the table runs.
  type run struct {
  	start  protocol.Start
  	hid    string // the session id of Claude Code, the thread id of Codex
  	state  runState
  	pid    int
  	since  string // the start time of the process pid, as procStart gives it
  	quick  int    // the count of quick resumes
  	resume int64  // the time of the last resume, in Unix ms
  }
  ```

- Produces, in `store.go`, the type `servoStore` with:
  - `func openServoStore(dir string) (*servoStore, error)`:
    `<dir>/servo.db` through `sqlite.Open`.
  - `func (st *servoStore) load() (saved, error)`, where
    `saved{last int64; core uuid.UUID; queue []protocol.Event; runs []run}`.
  - `func (st *servoStore) numbered(ev protocol.Event, r *run) error`:
    one transaction that inserts `ev` into `queue`, sets `last`, and
    when `r` is not nil writes its row, or deletes it when `ev.Body` is
    an `Ended`.
  - `func (st *servoStore) saveRun(r run) error`: writes a row with no
    event.
  - `func (st *servoStore) dropTo(seq int64) error`.
  - `func (st *servoStore) welcomed(core uuid.UUID) error` and
    `func (st *servoStore) reset(core uuid.UUID) error` (deletes the
    runs and the queue, sets `last` to 0 and the core).
- Produces: `session.run run` in place of `idle` and `open`, and
  `func (s *servo) fail(err error)`, which logs `[ERROR]` and ends
  `Run` with `err`.
- The tables: `queue(seq INTEGER PRIMARY KEY, event TEXT NOT NULL)`,
  `runs(session TEXT PRIMARY KEY, run TEXT NOT NULL)` with `run` as
  JSON, and `numbers(id INTEGER PRIMARY KEY CHECK (id = 1), last
  INTEGER NOT NULL, core TEXT)`. An event is one line of the protocol.

- [ ] **Step 1: Write the failing tests of the store** in
  `store_test.go`: `TestStoreKeepsAnEventAndItsRun` (after
  `numbered` and a reopen, `load` gives the event, `last` and the row),
  `TestStoreEndedDeletesTheRun`, `TestStoreDropTo` (an ack of 2 of 3
  keeps the third), `TestStoreReset`, and
  `TestStoreFilesArePrivate` (each of the three files has the mode
  0600).
- [ ] **Step 2: Run them.**
  Run: `go -C apps/magos test -race -count=1 -run TestStore ./internal/servo`
  Expected: FAIL: `openServoStore` is not defined.
- [ ] **Step 3: Implement `runs.go`, `store.go` and the migration.**
- [ ] **Step 4: Run them.** Expected: PASS.
- [ ] **Step 5: Write the failing tests of the Servo** in
  `servo_test.go`:
  - `TestQueueSurvivesARestart`: a Servo emits 3 events, the fake core
    acks 1, and the Servo stops; a new Servo on the same `Dir` sends
    the other 2 after the welcome.
  - `TestNumbersRunOnAfterARestart`: after a restart with `last` 5 on
    disk and a welcome with `Stored` 3, the next number is 6; with
    `Stored` 8, it is 9.
  - `TestFirstStartMakesTheStore`: a `Dir` with no `servo.db` starts,
    and holds `servo.db` after it.
  - `TestTakenAndItsReplyGoTogether`: after a reply forward, a reopen
    of the store shows the `taken` and the reply in the row of its run.
  - `TestFailedWriteStopsTheServo`: with the store closed under it, the
    next `number` makes `Run` return an error.
  - `TestWelcomeOfAnotherCoreDropsTheRuns`: a scripted session waits at
    its turn; the next welcome names another core. Assert that the
    session's harness stops with no event, the store holds no run and
    no event, and the next hello has no live session and no `last`.
- [ ] **Step 6: Run them.** Expected: FAIL.
- [ ] **Step 7: Implement the Servo side.**
  - `newServo` opens the store and loads `last`, the core id and the
    queue; an error stops the start. The runs are not loaded yet
    (Task 7).
  - `number` makes the event, follows it into `ses.run.state`, and
    calls `numbered`; an error calls `s.fail`.
  - `follow` keeps `Idle`, `Asked` and `Texts` as the spec says: a
    `turnEnded` sets `Idle` and drops each text and each answered
    entry with `Wrote`; a `question` adds an entry.
  - `forward` changes the session first, then numbers its `taken`: a
    start adds its row with its prompt as a `keptText` with the start
    id; a send adds a `keptText`; a reply sets `Reply` on its entry; a
    stop sets `Stopped`.
  - `awaits` and `waitsForPerson` read `Asked` (an entry with no
    reply is open).
  - `drop` calls `dropTo`.
  - `welcome` with another core id than the stored one: stop each
    harness that runs with no event, `reset`, log `[WARN]` with the
    count of the runs and of the events that it drops, and close the
    connection; with no stored id, `welcomed`. The first welcome sets
    `next` to `max(last, stored) + 1`.
- [ ] **Step 8: Run the tests of the Servo.**
  Run: `go -C apps/magos test -race -count=1 ./internal/servo`
  Expected: PASS.
- [ ] **Step 9: Commit.**
  `feat: keep the events of the Servo with no ack, and the state of its runs, in servo.db`

### Task 6: The adapters resume a harness session

**Files:**
- Create: `apps/magos/internal/servo/resume.go`
- Modify: `apps/magos/internal/servo/harness.go:35-61` (the interface,
  `harnessRun`)
- Modify: `apps/magos/internal/servo/claude.go` (`command`, `begin`,
  `line`, `inbox`)
- Modify: `apps/magos/internal/servo/codex.go` (`command`, `begin`,
  `response`, `refused`, `startTurn`, `queued`)
- Modify: `apps/magos/internal/servo/codex_lines.go:176-186` and
  `questions.go` (move `answerText`)
- Test: `apps/magos/internal/servo/claude_test.go`,
  `apps/magos/internal/servo/codex_test.go`,
  `apps/magos/internal/servo/resume_test.go`

**Interfaces:**
- Consumes: `runState`, `askedEntry`, `keptText` (Task 5).
- Produces:
  - `type resumption struct { calls []*questionCall; text string; ids []uuid.UUID }`:
    the open calls with the replies that the state holds, the first
    message ("" for none), and the ids of the texts in it.
  - `func resumeOf(st runState) *resumption`: the message of a cut
    turn when `!st.Idle` and no entry is open, then each text of
    `st.Texts`, and the answer (`answerText`) of each call whose
    entries all have their replies, after their line (*Global
    Constraints*); the calls from the entries of a call with an open
    entry, grouped by `Question.CallID`. The full label of an option is its label, with
    " (Recommended)" when the option is marked.
  - The harness interface:
    `command(m protocol.Start, dir string, items sessionItems, hid string, re *resumption) ([]string, error)`
    and `begin(r *harnessRun, m protocol.Start, re *resumption)`;
    `re` is nil at a start.
  - `func (r *harnessRun) wrote(ids ...uuid.UUID)`: sets `Wrote` on
    each text and each entry of those ids (a start, a send, or a
    question), and saves the row.
  - `func (r *harnessRun) own(hid string)`: sets `run.hid` and
    `state.Own`, and saves the row.
  - `harnessProc.pid int`.

- [ ] **Step 1: Write the failing tests.**
  - `TestResumeOf` (table): idle with no text gives nil text; a cut
    turn gives the message of a cut turn; a cut turn with a send gives
    the message, the line and the send; an open question with no
    later send gives no text and one call; an open question and a
    later send give the line and the send, with no message of a cut
    turn, and one call; a call with 1 reply of 2 keeps that reply; a
    Codex run with `Own` and only its prompt in `Texts` gives the
    message of a cut turn, the line and the prompt.
  - `TestClaudeResumeArgs`: `command` with `re` gives `--resume
    <hid>` and no `--session-id`; with no `re`, `--session-id <hid>`.
  - `TestClaudeResumedAnswerIsAUserMessage`: with the fake claude, a
    resumed call whose last reply comes writes `userLine(answerText)`,
    not a `control_response`, and calls `wrote` with the question
    ids.
  - `TestClaudeOwnAtFirstInit`: the first init calls `own(hid)`.
  - `TestCodexResumeRequests`: with the fake codex, after
    `initialize` the Servo writes `thread/resume` with the thread id,
    `approvalPolicy`, `sandbox`, `developerInstructions` and
    `excludeTurns: true`, then `hooks/list`, then a `turn/start` with
    `re.text`, and no `thread/start`.
  - `TestCodexResumeRefusedFails`: an error on `thread/resume` ends
    the session as `failed`.
  - `TestClaudeResumeRefusedFails`: a fake claude that exits with the
    code 1 and "No conversation found" on stderr, at `--resume`, ends
    the session as `failed` with that line in its text.
  - `TestCodexWroteAtTurnStart`: a send that waits for the end of a
    turn gets `wrote` only when its `turn/start` is written.
  - `TestTextLeavesAtTheEndOfTheTurnThatGotIt`: with the fake claude, a
    send during a turn leaves `Texts` at the `turnEnded` of that turn;
    a send that comes after a `turnEnded` but before its write stays;
    the answer of a call leaves at the `turnEnded` after its
    `control_response`.
- [ ] **Step 2: Run them.**
  Run: `go -C apps/magos test -race -count=1 -run 'TestResumeOf|TestClaude|TestCodex' ./internal/servo`
  Expected: FAIL.
- [ ] **Step 3: Implement.** Claude: `--resume` in place of
  `--session-id`; `begin` writes `re.text` when it is not ""; the
  calls of `re` go into `c.calls` with the request id "", and a call
  with that id answers with `userLine(answerText(call))`. Codex:
  `queued` holds `keptText`s; `thread/resume` in place of
  `thread/start` when `re` is not nil; its result gives the model
  (Task 1 step 3); `own` at the result of either. Both call `wrote` at
  each write of a text, and `begin` at a start calls `wrote(m.ID)`
  with the prompt. Follow the lines that Task 1 recorded: a
  `tool_result` of an old `AskUserQuestion` gives no event.
- [ ] **Step 4: Run the tests of the Servo, with the cases.**
  Run: `go -C apps/magos test -race -count=1 ./internal/servo`
  Expected: PASS, the recorded cases too.
- [ ] **Step 5: Commit.**
  `feat: let the adapters of Claude Code and Codex resume a session of their harness`

### Task 7: The Servo resumes its runs at its start

**Files:**
- Create: `apps/magos/internal/servo/procstart_darwin.go`,
  `apps/magos/internal/servo/procstart_linux.go`
- Modify: `apps/magos/internal/servo/resume.go`
- Modify: `apps/magos/internal/servo/process.go` (`pid`)
- Modify: `apps/magos/internal/servo/harness.go` (`runProcess`,
  `groupStop`)
- Modify: `apps/magos/internal/servo/command.go:29-41` (the stop of a
  command through `groupStop`)
- Modify: `apps/magos/internal/servo/sessions.go` (`runHarness`)
- Modify: `apps/magos/internal/servo/script.go` (`script`)
- Modify: `apps/magos/internal/servo/servo.go`, `link.go` (load the
  runs, the hello, the first welcome)
- Modify: `apps/magos/main_test.go` (`TestTwoProcesses`)
- Test: `apps/magos/internal/servo/resume_test.go`,
  `apps/magos/internal/servo/procstart_test.go`

**Interfaces:**
- Consumes: Tasks 5 and 6.
- Produces:
  - `func procStart(pid int) (string, error)`: on macOS
    `P_starttime` of `unix.SysctlKinfoProc("kern.proc.pid", pid)` as
    `"<sec>.<usec>"`; on Linux the boot id of
    `/proc/sys/kernel/random/boot_id` and field 22 of
    `/proc/<pid>/stat`, as `"<boot id>:<ticks>"`. A process that does
    not exist gives `""` and no error.
  - `groupStop` takes `kill func(syscall.Signal) error`, `what string`
    and `termWait`, in place of `*harnessRun`.
  - `func (s *servo) killOld(r run)`: stops the group of `r.pid` when
    `procStart(r.pid) == r.since`, through `signalGroup`, and returns
    once signal 0 to the group fails.
  - `func (s *servo) resume(ctx context.Context, ses *session, r run)`:
    the resume of one run; #143 will call it too.
  - `func endedBySignal(err error) bool` in `harness.go`.
  - Constants `quickResume = 60 * time.Second` and
    `maxQuickResumes = 3`.

- [ ] **Step 1: Write the failing tests.**
  - `TestProcStart`: the start time of a child of the test is not
    "", stays the same at a second read, and differs from that of
    another child.
  - `TestKillOldKillsOnlyItsProcess`: a `sleep 60` with its record
    dies, and `killOld` returns after it is gone; a `sleep 60` whose
    record has another start time lives.
  - `TestIdleRunWaitsAfterARestart`: a scripted run at its turn, a
    restart, then a send ends it as done.
  - `TestCutTurnGetsTheMessage`: with the fake claude, a run that is
    not idle resumes with `--resume` and the message of a cut turn as
    its first stdin line.
  - `TestOpenQuestionStaysOpen`: a run with an open question resumes
    with no message; the reply reaches the harness as a user message.
  - `TestTakenStopEndsWithNoResume`: a run with `Stopped` ends as a
    stop ends it, and starts no process.
  - `TestRunWithNoSessionStartsAgain`: a Claude Code run with no
    `Own` starts with `--session-id` of a new id, which its row keeps,
    and its prompt.
  - `TestCrashLoopEnds`: a cut turn resumed 3 times within 60 s ends
    as `failed` with the text of *Global Constraints*; an idle run
    lives through 4 restarts.
  - `TestHarnessEndedBySignalResumes`: a harness that SIGTERM ends 1 s
    before the stop of the Servo emits no event, and resumes at the
    next start; with no stop of the Servo, it ends as `failed` after
    the wait. The wait is a field of `servo`, 5 s, as `stopWait` is,
    and shorter in this test.
  - `TestResumeMakesTheTreesAgain`: a Claude Code run with a skill
    resumes with a new tree of the skill in `extensions/sessions`, which
    the start of the Servo emptied, and its `--add-dir`.
  - The tests of *Review Focus*: `TestRestartDuringAResumeLeavesOneHarness`,
    `TestResumeWithNoFolderFails`, `TestThreeRunsResume`.
- [ ] **Step 2: Run them.**
  Run: `go -C apps/magos test -race -count=1 -run 'TestProcStart|TestKillOld|Resume|Restart|TestCrashLoop|TestCutTurn|TestOpenQuestion|TestTakenStop|TestRunWithNo|TestIdleRun|TestThreeRuns' ./internal/servo`
  Expected: FAIL.
- [ ] **Step 3: Implement.**
  - `newServo` loads the runs, kills each old group with `killOld`,
    and makes a `session` of each run before the first dial. The hello
    lists them as live.
  - The first welcome starts `resume` for each run in a goroutine of
    `s.running`.
  - `resume`: a `Stopped` run ends as a stop; a run with no `Own`
    starts as at a start, Claude Code with a new `hid`; a cut turn
    within `quickResume` of `r.resume` adds one to `quick`, else sets
    it to 1, and at `maxQuickResumes` ends the run; then
    `runProcess` with `resumeOf(r.state)`, which makes the trees of
    the items again through `itemsOf`, as at a start.
  - `runProcess` saves `pid` and `since` after the start of a process.
    When stdout ends while the Servo runs and `endedBySignal`, it waits
    up to `quitWait` for `ctx`: a stop of the Servo emits nothing, a
    stop of the session ends it as a stop, and the end of the wait
    ends it as `failed`, as today.
  - `script` resumes from `state.Step`: before it emits the last event
    of step i it sets `Step` to i+1; at a resume after a question step
    it waits for its reply unless the entry has one, and after a turn
    step it waits for a send unless a text is kept.
- [ ] **Step 4: Change `TestTwoProcesses`.**
  - Step 10: S5 is not lost after the restart. A send to S5 ends it,
    and its status is done.
  - A new step after it: the core stops (`MAGOS_TEST_STOP`) while a
    scripted session has a question open and an event with no ack; the
    Servo gets SIGKILL; the Servo and the core start again. The answer
    ends the session as done, and `core.db` holds each event of it
    once.
  - `holdsOnly` of the folder of the Servo adds `servo.db`,
    `servo.db-wal` and `servo.db-shm`.
  - Record `cases/two-processes.json` again as
    `packages/protocol/AGENTS.md` says, when its entries change.
- [ ] **Step 5: Run the check.**
  Run: `PATH=$HOME/go/bin:$PATH make check-magos`
  Expected: PASS.
- [ ] **Step 6: Commit.**
  `feat: resume the runs of the Servo at its start, and kill the harness that a killed Servo left`

### Task 8: Record real resumes as cases

**Files:**
- Modify: `apps/magos/internal/servo/cases_test.go` (the driver, the
  recorder, `play`)
- Modify: `apps/magos/internal/servo/claude_cases_test.go`,
  `apps/magos/internal/servo/codex_cases_test.go`
- Create: the new recordings in `internal/servo/testdata/claude` and
  `internal/servo/testdata/codex`

**Interfaces:**
- Produces: `func (d *driver) restart()`: SIGKILL to the group of the
  harness, the stop of the Servo within 1 s, and a new Servo on the
  same `Dir`. A recording holds a line `restart: ` between the lines
  of the two processes, and `play` gives the next part at each start.

- [ ] **Step 1: Add the cases**, for each harness:
  `resume-during-bash` ("Run `sleep 20` with the Bash tool, then say
  done.": `until("toolCall")`, `restart()`, `until("turnEnded")`,
  `stop()`), `resume-with-question` (a question, `restart()`, the
  reply, `until("turnEnded")`, `stop()`) and `resume-idle`
  (`until("turnEnded")`, `restart()`, a send, `until("turnEnded")`,
  `stop()`).
- [ ] **Step 2: Record them**, as `apps/magos/AGENTS.md` says
  (`-record-claude`, `-record-codex`), and read each recording before
  its commit.
- [ ] **Step 3: Run the cases.**
  Run: `go -C apps/magos test -race -count=1 -run 'TestClaudeCases|TestCodexCases|TestRecordingsHoldNoPrivateText' ./internal/servo`
  Expected: PASS.
- [ ] **Step 4: Commit.**
  `test: record resumes of Claude Code and Codex after a restart of the Servo`

### Task 9: The docs

**Files:**
- Create: `docs/adr/0018-<name>.md` ("The Servo keeps its runs and its
  events with no ack in SQLite, and resumes its runs at its start"),
  by the template of `craft:architecture` (`adrs.md`), with *Known
  limits* of the spec and the widened exception of I-4.
- Create: `docs/pdr/<next number>-<name>.md` ("What a session does
  after a restart"), by `craft:product` (`store.md`), and its line in
  the index of `docs/PRODUCT.md`.
- Modify: `docs/ARCHITECTURE.md` (I-4, the data folder of the Servo at
  about line 183, *Layers*, the codemap, `internal/sqlite`),
  `docs/adr/0003-control-protocol-v1.md` (about lines 91, 206, 232),
  `docs/adr/0005-sqlite-through-modernc.md` (about line 68),
  `docs/adr/0006-the-core-keeps-the-thread-as-it-is.md` (the one
  exception to I-4, with a line under `## Updates`),
  `docs/adr/0012-how-the-servo-starts-a-harness-session.md` (the
  resume and the kill by a record),
  `docs/adr/0015-what-keeps-another-user-out-of-the-core-and-the-servo.md`
  (about line 51), and `apps/magos/AGENTS.md` when a command changed.

- [ ] **Step 1: Write the docs.** A sentence of an accepted ADR that is
  false now is corrected in place, with a line under `## Updates`.
- [ ] **Step 2: Run the check of the repository.**
  Run: `PATH=$HOME/go/bin:$PATH make check`
  Expected: PASS.
- [ ] **Step 3: Commit.**
  `docs: record how the Servo resumes its runs after a restart`
