# Task with steps Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A task holds steps, each one harness session, that share one folder; the person can pause a task and go on in the same sessions.

**Architecture:** The core stores no task: both folds give each session its task, and a client groups them. The Servo makes one git worktree for each task and keeps a row for it in `servo.db`. A pause stops a harness as a stop of the Servo does and keeps its run, and going on uses the resume of ADR 0018.

**Tech Stack:** Go (the version of `apps/magos/go.mod`), SQLite, git 2.36 or later, Swift 6.4 and SwiftUI. No new dependency.

**Spec:** `docs/superpowers/specs/2026-12-25-task-with-steps-design.md`

## Global Constraints

- The protocol stays v1: each new field is optional, and each new message or body is skipped by an older peer.
- No Go code outside the tests names a skill set (I-11). No code reads the name of a step.
- `keepTaskDays`: 7 by default, 0 means always, 0 to 365.
- The name of a step: at most 100 characters.
- git runs with `GIT_TERMINAL_PROMPT=0`, `GIT_ALLOW_PROTOCOL=<s.gitProtocols>`, and a limit of 2 minutes (the clone keeps none, as today).
- Never `git worktree remove --force`, and never `RemoveAll` on `sessions/<task id>`.
- Files stay under 300 lines where they are new. A new job goes into a new file.
- After a change of `schema.json`: `go -C apps/magos generate ./...`. Before a commit: `cd apps/magos && golangci-lint fmt && golangci-lint run`, or `swift format --in-place --recursive` on the Swift package.
- Load `craft:go-conventions` before the first Go edit, and `swiftui-specialist` before the first SwiftUI edit.

## Review Focus

1. The person pauses, goes on, and pauses again before the old harness is gone: one harness at most runs, and the last command wins (Task 6).
2. A repository with no commit: the step fails with "the repository has no commit yet: push a first commit" (Task 4).
3. `servo.db` is lost and the folder of a task holds uncommitted work: the next step runs in it, and nothing is deleted (Task 4).
4. A step starts in the same moment as the removal of its folder: it runs in the whole folder, or fails with the text of the removal (Task 5).
5. The setting changes to Always while the Servo is away: no folder goes before the Servo has the new value (Task 5).

---

### Task 1: The protocol and both folds

**Files:**
- Modify: `packages/protocol/schema.json`, `samples.jsonl`; generated: `apps/magos/internal/protocol/protocol.go`, `packages/protocol/Sources/MagosProtocol/Protocol.swift`
- Modify: `apps/magos/internal/protocol/fold.go`, `packages/protocol/Sources/MagosProtocol/Fold.swift`
- Create: `packages/protocol/cases/hand-task-with-two-steps.json`, `packages/protocol/cases/hand-task-paused.json`

**Interfaces — Produces** (schema form):

```text
Dispatch    + task uuid?, step string?
Dispatched  + task uuid?, step string?
Start       + task uuid?
Session     + task uuid?, step string?, project uuid?, connector string?, repository string?,
              paused bool?, taskPaused bool?
Hello       + tasks bool?
Welcome     + settings Settings?, pausedSessions [uuid]?, pausedTasks [uuid]?
Settings        {keepTaskDays int}
PauseTask       {id uuid, task uuid}          ContinueTask  {id uuid, task uuid}
ReadTask        {id uuid, task uuid, after int}
TaskEntry       {id uuid, entry LogEntry}
ChangeSettings  {id uuid, settings Settings}
PausedTasks     {tasks [uuid]}
Pause           {id uuid, session uuid}       Continue      {id uuid, session uuid}
bodies: TaskPaused {command uuid}, TaskContinued {command uuid}, Paused {command uuid}, Continued {command uuid}
```

`Message` tags: `pauseTask`, `continueTask`, `readTask`, `taskEntry`, `changeSettings`, `settings`, `pausedTasks`, `pause`, `continue`. `EventBody` tags: `taskPaused`, `taskContinued`, `paused`, `continued`.

`paused` and `taskPaused` are `true` or absent, never `false`, so that both folds give the same JSON.

- [ ] **Step 1:** Write the two case files in the form of `hand-turn-and-message.json`. `hand-task-with-two-steps`: a session with no `task`; a first step whose `task` is its own id, with `step: "Code"`, a project, a connector and a repository; a second step with the same `task`, `step: "Review"`, that ends `failed`. `hand-task-paused`: two steps at work; `taskPaused` in the first session; `paused` in both; `sent` in the second, which clears its `paused` and keeps `taskPaused`; `paused` again; `answered` of an open question of the first, which keeps `paused`; `taskContinued`; `continued` of the first; `ended` of the second, which clears `paused`.
- [ ] **Step 2:** Add one line for each new message and body to `samples.jsonl`. Run `go -C apps/magos test ./internal/protocol`. Expected: FAIL, unknown tags and fields.
- [ ] **Step 3:** Change the schema and generate. Fold in both languages: `Dispatched` copies the five fields; `TaskPaused` sets `taskPaused`, `TaskContinued` clears it; `Paused` sets `paused`; `Continued`, `Sent` and `Ended` clear it. When the generator refuses `continue` as a name of Swift, it writes it in backticks: fix the generator, not the tag.
- [ ] **Step 4:** Run `go -C apps/magos test ./internal/protocol` and `swift test --package-path packages/protocol`. Expected: PASS. Fix each initializer of `Session`, `Dispatch`, `Hello` and `Welcome` that the Swift build of `apps/mac` names, with `nil`.
- [ ] **Step 5:** Commit: `feat: give the protocol tasks, steps and a pause`

### Task 2: The core takes a step, a pause and a way on

**Files:**
- Create: `apps/magos/internal/core/tasks.go`, `apps/magos/internal/core/tasks_test.go`
- Modify: `commands.go` (`command`, `check`, `forwardOf`, `track`), `store.go` (`add`), `core.go` (`addEntry`), `servos.go` (`servoConn`, `helloServo`, `refusal`)

**Interfaces — Produces:**

```go
// tasks.go
func (c *core) stepOf(d protocol.Dispatch) (protocol.Dispatch, string)      // fills place, repository and Servo from the task, or gives the refusal
func (c *core) taskSteps(task uuid.UUID) ([]protocol.Session, string)       // the steps in order, or the refusal
func (c *core) pauseTask(k *conn, m protocol.PauseTask) error
func (c *core) continueTask(k *conn, m protocol.ContinueTask) error
func (c *core) pausedOf(servo uuid.UUID) (sessions, tasks []uuid.UUID)      // never nil
// store.go
func (s *store) addAll(es []protocol.LogEntry) ([]protocol.LogEntry, error) // one transaction; a dropped entry is an error
// core.go
func (c *core) addEntries(es []protocol.LogEntry) ([]protocol.LogEntry, error)
```

`servoConn` gets `tasks bool`, from `Hello.Tasks`.

Refusals, word for word:

| When | Reason |
|---|---|
| no session of that task | `the task does not exist` |
| its session has no `Dispatched.task` | `the task is from an older build` |
| a dispatch to a paused task | `the task is paused` |
| another place or repository | `the task is in another place` / `the task works on another repository` |
| another Servo | `the files of the task are on another Servo` |
| the Servo of the dispatch or of a step to pause has no `tasks` | `update the Servo` |
| a step name above 100 characters | through `cleanText(…, 100, "the name of the step")` |

- [ ] **Step 1:** Write the tests, on `dispatchOne`, `do`, `show` and `finalLog` of the package. The test helper `servo` gives `Tasks: true` in its hello from now on.
  - `TestFirstStepNamesItsTask`: the `Dispatched` and the `Start` hold `task` = the session.
  - `TestSecondStepTakesTheTask`: a dispatch with only `task`, `harness` and `prompt` gets the place, the repository and the Servo of the first step.
  - `TestStepRefused`: a table, one row for each refusal above. A dispatch with no `task` to a Servo with no `tasks` is refused too.
  - `TestPauseTask`: with 0, 1 and 2 live steps, the log gains `taskPaused` and one `paused` for each live step; the Servo gets one `pause` for each; a resend gives `alreadyDone` and stores nothing.
  - `TestPauseAgainAfterAMessage`: pause, `Send` to one step, pause: one new `paused`, for that step.
  - `TestContinueTask`: `taskContinued`, one `continued` for each paused step; a task that is not paused gives `alreadyDone`.
  - `TestPauseIsWhole`: with a second `paused` that the unique index drops, the log holds none of the entries.
  - `TestPauseWaitsForTheServo`: with the Servo away, the pause is `done`; the next welcome has `pausedSessions` and `pausedTasks`, then `pause` comes.
  - `TestServoCannotPause`: an event `paused` of a Servo is refused, as `TestRefusedEventsAreAckedNotStored` does.
- [ ] **Step 2:** Run `go -C apps/magos test ./internal/core -run 'Step|Pause|Continue'`. Expected: FAIL.
- [ ] **Step 3:** Implement. `store.add` and `addAll` share one function that inserts an entry in a transaction; the switch for `command` gets the four new bodies. The entries of a pause: `TaskPaused` has the id of the command and no Servo, each `Paused` has `uuid.NewV7()`. `command` sends `PauseTask` and `ContinueTask` to their functions before `run`, whose single entry does not fit. `track` puts `Paused` and `Continued` into `pending`. After each change of the paused tasks, the Servo of the task gets `PausedTasks` with its whole list, when it has `tasks`.
- [ ] **Step 4:** Run `go -C apps/magos test -race ./internal/core`. Expected: PASS.
- [ ] **Step 5:** Commit: `feat: take steps of a task in the core, and pause a task`

### Task 3: The setting, and the read of one task

**Files:**
- Create: `apps/magos/internal/core/migrations/0008_tasks.sql`, `core/store_tasks.go`, `core/settings.go`, `core/read_task.go`, with `_test.go` for the last two
- Modify: `core/workspaces.go` (`manage`), `core/clients.go` (`serveClient`, `helloClient`), `core/servos.go` (`helloServo`)

**Interfaces — Produces:**

```go
func (s *store) settings() (protocol.Settings, error)
func (s *store) setSettings(v protocol.Settings) error
func (s *store) ofSessions(sessions []uuid.UUID, after, until int64, limit int) ([]protocol.LogEntry, error)
func (c *core) changeSettings(m protocol.ChangeSettings) (protocol.Outcome, string, error)
func (c *core) readTask(k *conn, m protocol.ReadTask)
```

```sql
CREATE INDEX log_session ON log (session, seq);
CREATE TABLE settings (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	keep_task_days INTEGER NOT NULL DEFAULT 7 CHECK (keep_task_days BETWEEN 0 AND 365)
);
INSERT INTO settings (id) VALUES (1);
```

- [ ] **Step 1:** Tests: `TestSettings` (7 at first; 0 and 365 are taken; -1 and 366 give `keep the tasks for 0 to 365 days`; the welcome of an overview client and of a Servo have it; a connected Servo gets `settings` after a change; it stays after a new start of the core). `TestReadTask` (the entries of two steps and of no other session, in order, above `after`, then `done`; an old session reads by its own id; an unknown id gives `the task does not exist`). `TestReadTaskEndsAtItsRequest` (1,200 entries, and one more while the client does not read: the result comes, and the late entry comes only in the stream).
- [ ] **Step 2:** Run `go -C apps/magos test ./internal/core -run 'Settings|ReadTask'`. Expected: FAIL.
- [ ] **Step 3:** Implement. `readTask` takes the sessions and `store.last()` under `c.mu`, then runs in `c.wg.Go`, reads pages of `pageSize` and writes with `k.put`. An error of the store closes the connection, as in `manage`.
- [ ] **Step 4:** Run `go -C apps/magos test -race ./internal/core`. Expected: PASS.
- [ ] **Step 5:** Commit: `feat: keep the days of finished tasks, and read the entries of one task`

### Task 4: One folder for each task

**Files:**
- Create: `apps/magos/internal/servo/migrations/0002_tasks.sql`, `servo/store_tasks.go`, `servo/worktree.go`, `servo/worktree_test.go`
- Modify: `servo/folder.go`, `servo/extensions.go` (`lockSource` → `lockKey`), `servo/servo.go` (`makeDataFolders`), `servo/link.go` (`hello`), `servo/store.go` (`statements`, `reset`)

**Interfaces — Produces:**

```sql
CREATE TABLE tasks (
	task TEXT PRIMARY KEY,
	connector TEXT NOT NULL,           -- '' for a task with no repository
	repository TEXT NOT NULL,
	ended INTEGER NOT NULL,            -- when its last session ended, or its folder was made, in ms
	removed INTEGER NOT NULL DEFAULT 0 -- the days of the setting that removed its folder
);
```

```go
type taskRow struct { task uuid.UUID; connector, repository string; ended, removed int64 }
func (st *servoStore) task(id uuid.UUID) (taskRow, bool, error)
func (st *servoStore) saveTask(r taskRow) error
func removedText(days int64) string // "Magos removed the folder of this task, as no step ran in it for 7 days"; "1 day"
func (s *servo) lockKey(ctx context.Context, key string) (func(), error)      // keys "mirror:", "task:", "clone:"
func (s *servo) taskDir(ctx context.Context, m protocol.Start) (string, error)
func (s *servo) makeWorktree(ctx context.Context, m protocol.Start, dir string) error
func (s *servo) repoGit(ctx context.Context, dir string, args ...string) (string, error) // trimmed stdout, or the last line of stderr
```

- [ ] **Step 1:** Tests in `worktree_test.go`, on `gitSource` and `cloneServo`: 
  - `TestTasksShareNoFile` (and the mode of the folder is 0700), `TestSecondStepSeesTheFile` (uncommitted);
  - `TestTaskStartsFromTheNewestCommit` (a push to the source after the clone; `HEAD` is detached, and `origin/main` is new);
  - `TestTaskAfterABranchBecameAFolder` (the clone knows `feat`; the source has `feat/x` in its place);
  - `TestTaskSwitchesToTheDefaultBranch`;
  - `TestTaskKeepsTheFilters` (a smudge filter in the config of the clone runs);
  - `TestTaskOfAnEmptyRepository`: `the repository has no commit yet: push a first commit`;
  - `TestFailedFetchFailsTheStep`, and then a new step works once the source is back;
  - `TestFolderWithNoRowStays`: make a task, write a file, delete the row; the next step sees the file, and the row is back;
  - `TestGoneFolderFails`: `the folder <dir> of the task is gone`, with `re` nil and not nil;
  - `TestStartRemovesTemporaryFolders`: `sessions/.clone-x` goes at the start of a Servo;
  - `TestOldRunKeepsTheClone`: a `Start` with no `Task` runs in the clone, and the `HEAD` of the clone is not detached while that run is in `servo.db`.
- [ ] **Step 2:** Run `go -C apps/magos test ./internal/servo -run 'Task|Folder|Step|OldRun'`. Expected: FAIL.
- [ ] **Step 3:** Implement `taskDir`, under `lockKey("task:"+id)`: a row with `removed > 0` gives `removedText(row.removed)`, which this task adds to `store_tasks.go`; a row whose folder is gone gives the error above; a row gives the folder; no row makes the folder, unless it is there, and writes the row. `makeWorktree`: `cloneDir`; `lockKey("clone:"+connector+"/"+repository)`; `git ls-remote --symref origin HEAD`; `git fetch --quiet --no-tags --no-recurse-submodules origin +refs/heads/<b>:refs/remotes/origin/<b>`, or `HEAD` when the remote gives no `ref:` line; `git rev-parse FETCH_HEAD^{commit}`; `git switch --quiet --detach` in the clone, only when no run with no `Task` in `servo.db` has this connector and repository, and whose failure is only a line of the log; `git worktree add --quiet --detach <sessions>/.clone-<uuid> <commit>`; `git worktree move`; `os.Chmod` 0700. A failure removes the temporary folder only. `sessionDir` and `checkFolder` go through `taskDir` when `m.Task` is set. The `Ended` of a session sets `ended` of its task in the same transaction, and `reset` sets it for each task with a run. `hello` gives `Tasks: true`. `removeClones` runs on `sessions` too.
- [ ] **Step 4:** Run `go -C apps/magos test -race ./internal/servo`. Expected: PASS.
- [ ] **Step 5:** Commit: `feat: give each task a git worktree of its own`

### Task 5: The removal of a finished folder

**Files:**
- Create: `apps/magos/internal/servo/sweep.go`, `servo/sweep_test.go`
- Modify: `servo/store_tasks.go`, `servo/link.go` (`serve`, `welcome`), `servo/servo.go` (fields)

**Interfaces — Consumes:** `taskRow`, `saveTask`, `lockKey`, `repoGit`. **Produces:**

```go
func (st *servoStore) finished(before int64) ([]taskRow, error) // a repository, not removed, ended <= before, no run
func (s *servo) sweeper(ctx context.Context)                    // one for each connection, from its welcome to its end
func (s *servo) sweep(ctx context.Context)
func (s *servo) removable(ctx context.Context, dir string) (string, error) // "" or why the folder stays
```

Fields under `s.mu`: `keepDays *int64` (nil until a core sends it: no removal), `pausedTasks []uuid.UUID`; and `sweepNow chan struct{}` of one place. `sweepEvery` is 1 hour, lower in the tests.

- [ ] **Step 1:** Tests. `TestSweepRemoves`: the folder is gone, the branch and its commit are in the clone, and the next step ends as failed with `removedText(7)`. `TestSweepKeeps`, a table: a run that waits; a last session that ended 1 minute less than the days ago; a paused task; no repository; a changed file; an untracked file with `status.showUntrackedFiles=no` in the config; a nested worktree of the same, and of another, repository under an ignored path; a commit on a detached `HEAD`; `keepDays` 0; `keepDays` nil. `TestSweepIgnoresClones`: a clone, and a file `.git` whose git folder has no `commondir`, under an ignored path do not keep the folder. `TestSweepWaitsForTheCore`: after a disconnect and an old `ended`, nothing goes; after the welcome with `keepDays` 0, nothing goes. `TestSweepAndAStart`: a start that takes the lock first keeps the folder, and one that comes second fails with `removedText`. `TestRefusedRemovalClearsTheMark`: git refuses, the log gets one line, and the next step runs in the folder. `TestSweepAfterAChange`: on a live connection, `settings` with fewer days removes a folder with no wait for the hour, and `pausedTasks` keeps one.
- [ ] **Step 2:** Run `go -C apps/magos test ./internal/servo -run Sweep`. Expected: FAIL.
- [ ] **Step 3:** Implement. `welcome` takes `Settings`, `PausedTasks` and, for Task 6, `PausedSessions`; `serve` takes the messages `settings` and `pausedTasks`; each one signals `sweepNow`. For each row of `finished`, under the lock of the task: read the row and its runs again; `removable`; `saveTask` with `removed`; `git -c status.showUntrackedFiles=normal worktree remove <dir>` in the clone, under the lock of the clone, with a context that the end of the connection does not end; when it fails and the folder is there, `removed` goes back to 0, and the log gets one line. `removable`, the cheap checks first: `git -c status.showUntrackedFiles=normal status --porcelain`; `git symbolic-ref -q HEAD`, else `git for-each-ref --contains HEAD --count=1 refs/heads refs/remotes`; then `filepath.WalkDir` for files `.git` below the top whose `gitdir:` folder holds `commondir`, or is gone: then nobody can tell, and the folder stays.
- [ ] **Step 4:** Run `go -C apps/magos test -race ./internal/servo -run 'Sweep|Task'`. Expected: PASS.
- [ ] **Step 5:** Commit: `feat: remove the folder of a finished task after the days of the setting`

### Task 6: The pause in the Servo

**Files:**
- Create: `apps/magos/internal/servo/pause.go`, `servo/pause_test.go`
- Modify: `servo/sessions.go` (`session`, `forward`), `servo/resume.go` (`resumeLoaded`, `prepareResume`), `servo/facts.go` (`resumption`), `servo/store.go` (`runRow`), `servo/link.go` (`serve`, `welcome`)

**Interfaces — Produces:**

```go
// run gets paused bool, runRow `json:"paused,omitzero"`; session gets done chan struct{}, closed when its last runner ended
var errPaused = errors.New("paused")
func (s *servo) pause(ses *session)                      // under s.mu, after the write
func (s *servo) goOn(ctx context.Context, ses *session)  // under s.mu: chains a new runner after ses.done
func (s *servo) prepareResume(ses *session, why resumeCause) (*resumption, bool)
func (st *factState) resumption(why resumeCause) *resumption
type resumeCause int // afterRestart, afterPause
```

Texts, word for word: `pausedTurnText` = "The person paused this session, and your last turn was cut. Files can have changed since then. Before you do a step again, check what you already did, such as a commit, a push, a pull request or a comment. Then go on with the task." and `sentWhilePausedText` = "The person sent these messages. Some of them can be in your history already:".

- [ ] **Step 1:** Tests in `pause_test.go`, on `restart`, `savedRun` and `newHarness`, each for Claude Code and for Codex where the harness matters:
  - `TestPauseEndsTheHarness`: the process is gone, no `ended` comes, `taken` comes, and the hello still lists the session;
  - `TestContinueACutTurn`: the first message is `pausedTurnText`, in the same harness session;
  - `TestContinueAfterATurn`: it waits, with no message;
  - `TestContinueWithAnOpenQuestion`, and with an answer that came during the pause;
  - `TestPauseDuringTheClone`: going on starts the harness with its prompt;
  - `TestSendWakesAPausedRun`: `sentWhilePausedText` and the text; with a cut turn, `pausedTurnText` first;
  - `TestReplyWakesNothing`;
  - `TestPauseContinuePause`: with a harness that takes 300 ms to end, no two processes run at once, and the run ends paused;
  - `TestThreeQuickPausesDoNotEndTheRun`;
  - `TestPausedRunStaysAfterARestart`, and `TestWelcomePausesBeforeTheResume`: a run in `pausedSessions` starts no process;
  - `TestSecondStepResumesInTheFolder`: a restart of the Servo during the second step of a task with a repository; the harness resumes in the folder of the task, and the uncommitted file of the first step is there;
  - `TestStopOfAPausedRun`: `done` when it waited, else `cancelled`, also after a restart of the Servo between the pause and the stop.
- [ ] **Step 2:** Run `go -C apps/magos test ./internal/servo -run 'Pause|Continue|Reply|WelcomePauses'`. Expected: FAIL.
- [ ] **Step 3:** Implement. `Pause`: `paused = true`, `dirty`, `number(taken)`, then `ses.stop(errPaused)`; `endAtStop` and `stopped` emit nothing for a cause other than `errStopped`, as today. `goOn`: takes the old `done`, puts a new one in its place, and in a goroutine waits for the old one; then, under `s.mu`, it returns when the run is paused, has ended or `ctx` is over; else it runs `prepareResume(ses, afterPause)`, gives the session its new `stop`, and resumes. A `Send` that a paused run awaits, a `Continue` and a `Stop` set `paused = false` in the transaction of their `taken`, and call `goOn`; a stop then ends through the `stopSeq` of `prepareResume`. The quick count stays as it is for `afterPause`. `welcome` marks the runs of `pausedSessions` before `resumeLoaded`, which skips paused runs.
- [ ] **Step 4:** Run `go -C apps/magos test -race -count=3 ./internal/servo -run 'Pause|Continue|Resume|Restart|Stop'` and then `make check-magos`. Expected: PASS.
- [ ] **Step 5:** Commit: `feat: pause a session and go on in it`

### Task 7: The app shows tasks

**Files:**
- Create: `packages/protocol/Sources/MagosProtocol/TaskSummary.swift`, `packages/protocol/Tests/MagosProtocolTests/TaskSummaryTests.swift`, `apps/mac/Sources/Magos/Sessions/TaskList.swift`, `apps/mac/Tests/MagosTests/TaskListTests.swift`
- Rename: `Sessions/SessionRow.swift` → `Sessions/TaskRow.swift`
- Modify: `Sessions/SessionDisplay.swift`, `Sessions/SessionStore.swift`, `Window/AgentInspector.swift`, `Window/MainView.swift`, `Window/WindowPlaces.swift`, `Window/AgentPane.swift` (`TaskPage`), `Tray/TrayMenu.swift`, `Characters/AgentStatus.swift`, `Notifications/Notices.swift`

**Interfaces — Produces:**

```swift
public enum TaskState: Equatable, Sendable { case paused, status(Status) }
public struct TaskSummary: Identifiable, Equatable, Sendable {
  public let id: UUID            // the first session
  public let steps: [Session]    // in the order of their start
  public var state: TaskState { get }
  public var isOpen: Bool { get }     // a step has not ended, or the task is paused
  public var endedAt: Int? { get }    // the latest end, nil while open
}
public func taskSummaries(_ sessions: [Session]) -> [TaskSummary] // the newest first
struct TaskList: Equatable {     // apps/mac
  let open: [TaskSummary]
  let finished, older: [TaskSummary]   // the last one that ended first
  init(_ tasks: [TaskSummary], keepDays: Int, now: Date)
}
```

- [ ] **Step 1:** Tests. `TaskSummaryTests`: one test for each line of the status table of the spec, plus: a session with no `task` is a task of one step; a paused task with a step that a message woke shows that step's status. `TaskListTests`: the order waiting, failed, working, paused; an open task of 90 days ago is in `open`; a task that ended 6 days and 23 hours ago is in `finished`, 7 days and 1 minute ago in `older`; `keepDays` 0 leaves `older` empty; of two finished tasks, the one that ended last comes first, also when it started first. `AgentStatusTests`, `NoticesTests`, `SessionStoreTests`: a paused session counts neither as waiting nor as working, and its question posts nothing; after `continued` the question does not post again.
- [ ] **Step 2:** Run `swift test --package-path packages/protocol` and `swift test --package-path apps/mac --filter 'TaskList|AgentStatus|Notices|SessionStore'`. Expected: FAIL.
- [ ] **Step 3:** Implement. The inspector gets `tasks: TaskList`, with the sections "Tasks" and "Finished", and the row "Show All Finished Tasks" while `older` is not empty and not shown; the choice is view state of the agent's panel. The row shows `Review · failed`, the name of the last step before the state. The state words get "paused", as "working" beside it in the tray, and "Paused" in the row. `.task(id)` holds the id of the task: a request with the id of a session opens `session.task ?? session.id`. `TaskPage` shows the title and the state of the task, and the fields of its last step. The tray lists the open tasks, with "No open tasks." for none.
- [ ] **Step 4:** Run both test commands in full. Expected: PASS.
- [ ] **Step 5:** Commit: `feat: show tasks with their steps in the panel and the tray`

### Task 8: The setting in the app

**Files:**
- Create: `apps/mac/Sources/Magos/Settings/TasksPane.swift`, `apps/mac/Tests/MagosTests/TasksPaneTests.swift`
- Modify: `Settings/AppSettings.swift`, `Sessions/SessionStore.swift` (`keepTaskDays: Int?`), `Helper/CoreLink.swift` (`take`), `MagosApp.swift`

**Interfaces — Produces:** `SessionStore.keepTaskDays: Int?`, nil before a welcome and with a core that sends none; the panel then uses 7. `func keepChoices(_ days: Int) -> [(days: Int, title: String)]`.

- [ ] **Step 1:** Tests: `keepChoices(7)` gives `1 day`, `7 days`, `30 days`, `Always` for 1, 7, 30, 0; `keepChoices(14)` has `14 days` too, in its order. With `FakeCore`: a choice sends `changeSettings`; `refused` puts the old value back and shows the reason; the store changes only after `done`.
- [ ] **Step 2:** Run `swift test --package-path apps/mac --filter TasksPane`. Expected: FAIL.
- [ ] **Step 3:** Implement the pane with the texts of the spec, "Keep finished tasks at hand:", "Then a task leaves the panel, and its folder is removed. Its talk stays." and "Magos keeps a folder with uncommitted changes.". With no link: "No link to the core." With a linked core and no value: "The core is older than the app."
- [ ] **Step 4:** Run `make check-mac`. Expected: PASS.
- [ ] **Step 5:** Commit: `feat: set how long finished tasks stay at hand`

### Task 9: The documents, the check and the acceptance

**Files:**
- Create: `docs/adr/0019-tasks-and-steps.md`, `docs/pdr/0029-task-with-steps.md`
- Modify: ADR 0008, 0012, 0018; PDR 0006, 0026; `docs/PRODUCT.md` (its index), `docs/ARCHITECTURE.md` (codemap, data folder, I-11), `apps/magos/AGENTS.md` and `apps/mac/README.md` where they are false, issue #142

- [ ] **Step 1:** Load `craft:architecture` (`adrs.md`) and `craft:product` (`store.md`). Write what *The documents* of the spec lists.
- [ ] **Step 2:** Run the invariants with `invariants.sh`, then `PATH=$HOME/go/bin:$PATH make check`. Expected: PASS, with I-11.
- [ ] **Step 3:** Run *Acceptance* of the spec with the real harnesses, on a scratch core and Servo under the scratchpad, with a throwaway repository, driven by a small script that speaks the protocol, and with a debug build of the app on that core through `MAGOS_CORE_DATA`. The restart of the spec restarts the core, the Servo and that app. Keep each transcript line that proves a point.
- [ ] **Step 4:** Show the owner the panel, the tray and the pane Tasks in the built app, with made-up data through `MAGOS_CORE_DATA`.
- [ ] **Step 5:** Commit: `docs: record tasks, their folder and the pause`. Then `craft:review-loop`, `make signoff` after the last push, and the pull request.
