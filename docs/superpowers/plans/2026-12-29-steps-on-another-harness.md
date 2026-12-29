# Steps on Another Harness Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The agent of a task starts steps on Claude Code or Codex through
tools of Magos, gets their last texts as messages, and names its task; the
person sees each step as one line of the talk (#41).

**Architecture:** `magos mcp` is an MCP server on stdio that the Servo gives to
the first session of a task. Each tool call dials the core in the new role
`session` and sends one command. The core stores the end of a step's turn and
the message to the agent in one transaction, and forwards the message as any
other. The app draws the steps from the log that it has already.

**Tech Stack:** Go 1.27, `github.com/modelcontextprotocol/go-sdk` v1.9.1,
SQLite, Swift 6.4, SwiftUI on macOS 27, Swift Testing.

**Spec:** `docs/superpowers/specs/2026-12-29-steps-on-another-harness-design.md`.
The mockup is the first row of
https://claude.ai/artifact/Er3eiAS1PaWLugGKW4KKi4 (`TalkSteps`,
`TalkStepOpen`, `TalkStepFailed`, `TalkStepsEnd`): read it before Task 9.

## Global Constraints

- Paths: `C/` is `apps/magos/internal/core/`, `S/` is
  `apps/magos/internal/servo/`, `P/` is `packages/protocol/`, `M/` is
  `apps/mac/Sources/Magos/`, `T/` is `apps/mac/Tests/MagosTests/`.
- The protocol stays v1: each new field is optional.
- `internal/core` and `internal/servo` import nothing of each other (I-1, I-2).
- No code names a service, a skill set, a kind of step or a model (I-10, I-11,
  PDR 0027). The harness names `claude` and `codex` stand only in the Servo.
- Nothing of the `account` in the answer of Claude Code is kept, logged, given
  to the agent or recorded in `testdata` (I-4).
- The instructions of the server are the text in *The tools* of the spec, word
  for word: this wording was tested, and another one failed.
- Load `craft:go-conventions` before the first `.go` edit, and
  `swiftui-specialist`, `swiftui-whats-new-27` and `swift-concurrency` before
  the first Swift edit.
- A Swift file is at most 300 lines. `SessionStore.swift` has 299 and
  `MainView.swift` 281.
- UI copy, code, comments and commits are English. Commits: `type: sentence`,
  no `Co-Authored-By:`.
- Go test: `go -C apps/magos test -race -count=1 -run <name> ./internal/<pkg>`.
  Swift test: `DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer swift
  test --package-path <apps/mac or packages/protocol> --filter <name>`. Before a
  commit: `golangci-lint fmt` in `apps/magos`, `swift format --in-place
  --recursive` on the touched package.
- The running Magos of this Mac is not touched. A check by hand uses its own
  data folders, and `make app` runs only in this worktree.

## Review Focus

- The model gives `""` for `model` or `effort`: it counts as none, not as an
  empty flag (Task 6).
- A brief over the size of a message: the call fails with the reason, and the
  link stays usable (Task 6).
- A model named `--dangerous`: it is a value and never a flag of the CLI
  (Task 4).
- A step whose name has a line break or 100 characters: its row stays one line,
  and the state at its end stays visible (Task 9).
- The page of a step is open while its task is read again after a lost link: the
  talk stays, with no jump to an empty page (Task 8).

---

### Task 1: The protocol, and both folds

**Files:**
- Modify: `P/schema.json`, `P/samples.jsonl`,
  `apps/magos/internal/protocol/fold.go`,
  `P/Sources/MagosProtocol/Fold.swift`
- Create: `P/cases/hand-steps-and-name.json`
- Generated: `go -C apps/magos generate ./...`

**Interfaces — produces:**

| Type | Change |
| --- | --- |
| `Role` | `session` (`protocol.RoleSession`) |
| `Hello` | `session: uuid?` |
| `Dispatch`, `Dispatched`, `Start` | `model: string?`, `effort: string?` |
| `Sent`, `Send` | `step: uuid?`: the session of the step that the message is from |
| `NameTask` | new, `{id: uuid, task: uuid, name: string}`, message `nameTask` |
| `TaskNamed` | new, `{command: uuid, name: string}`, event `taskNamed` |

- [ ] **Step 1: Write the case.** `hand-steps-and-name.json`, in the form of
  `hand-task-paused.json`, one task with the agent A and the step B, both
  dispatched with the prompts "#41" and "Read the change". Its entries, and what
  the overview must show:
  1. `taskNamed` "#41 First name" on A, then "#41 Steps on another harness": the
     `title` of A is the second one, and B keeps "Read the change".
  2. A `turnEnded`, then `taskPaused`, `paused` A, then `sent` with `step: B` on
     A: A is `working` with `paused: true` and `taskPaused: true`.
  3. B `ended` as `failed`: B is `failed`, and A does not change.
- [ ] **Step 2: Change the schema, generate, and add a sample** to
  `samples.jsonl` for a hello of the role `session`, a `nameTask`, a `dispatch`
  with `model` and `effort`, a `send` with `step`, and an entry `taskNamed`.
- [ ] **Step 3: Run the case.** `go -C apps/magos test ./internal/protocol` and
  the Swift tests of `packages/protocol`. Expected: both fail on the title and on
  `paused`.
- [ ] **Step 4: Change both folds.** `TaskNamed` sets `Title`, with no cut: the
  core limits it. `Sent` clears `Paused` only when `Step` is nil. The comment
  says why: a message of a step wakes nobody.
- [ ] **Step 5: Run both again.** Expected: PASS.
- [ ] **Step 6: Commit** `feat(protocol): add the role of a session, the model
  of a step and the name of a task`.

### Task 2: The core takes commands of a session

**Files:**
- Create: `C/steps.go`, `C/steps_test.go`
- Modify: `C/conn.go:78` (the role), `C/commands.go` (`check`, `forwardOf`),
  `C/store.go` (`commandOf`: `TaskNamed`), `C/store_tasks.go`,
  `C/servos.go` (`refusal`: only the core makes a `TaskNamed`)

**Interfaces:**
- Consumes: Task 1; `stepOf`, `taskSteps`, `run`, `repeated`, `refused`.
- Produces:
  - `func (c *core) serveSession(k *conn, r *protocol.Reader, h protocol.Hello)`:
    a welcome with the version and the id of the core only, then one command
    after another.
  - `func (c *core) agentOf(caller uuid.UUID) (protocol.Session, string, error)`:
    the first session of its task, or why it may give no command.
  - `func (s *store) cancelled(session uuid.UUID) (bool, error)`: the log holds a
    `cancelRequested` of it.

The order in one command, under `c.mu`: `repeated` first, so a resend gets its
first result also when the task was paused since; then `agentOf`; then the
checks below; then `run`. Each other message is skipped with a `[WARN]`.

| Command | Refused, with these words |
| --- | --- |
| each | "the session is not the agent of a task"; "the session is <status>"; "the task finishes" after its cancel |
| `dispatch` | the words of `stepOf`; `unavailable` and "the Servo is not connected" when it is away |
| `send` | "the step is not a step of this task", also for the agent itself; "the task is paused"; "the step waits for an answer of the person" |
| `nameTask` | the words of `cleanName`; "the session is not the agent of a task" for another task |

A dispatch of a session keeps only its harness, prompt, step, model and effort;
the core sets the task. `nameTask` stores its entry with no Servo and is never
forwarded, as `forward` reads `*e.Servo`. `check` copies `Model` and `Effort`
into `Dispatched`, also for a client, and `forwardOf` into `Start`.

- [ ] **Step 1: Write the failing tests**, with the peers of `core_test.go` and
  a new helper `func agent(t *testing.T, sock string, session uuid.UUID) *peer`,
  which sends the hello:

  ```go
  func TestSession_startsAStepOfItsOwnTask(t *testing.T)    // names another task: gets its own
  func TestSession_startCarriesTheModelAndTheEffort(t *testing.T) // Start{Model, Effort}
  func TestSession_sameIDStartsOneStep(t *testing.T)        // done, then alreadyDone with the same session
  func TestSession_refused(t *testing.T)                    // one row for each cell of the table above
  func TestSession_resendInAPausedTask(t *testing.T)        // alreadyDone, not refused
  func TestSession_dispatchWaitsForTheServo(t *testing.T)   // unavailable, no entry; the same id is done later
  func TestSession_namesItsTask(t *testing.T)               // title in the overview; 101 characters refused
  func TestSession_getsNoEntries(t *testing.T)              // only the welcome and results come
  func TestSession_otherCommandsAreSkipped(t *testing.T)    // cancel, pauseTask, addWorkspace: no entry
  ```

- [ ] **Step 2: Run them.** Expected: FAIL, the core closes the connection with
  `its hello has the role "session"`.
- [ ] **Step 3: Implement** `steps.go` and the five changes.
- [ ] **Step 4: Run** `go -C apps/magos test -race -count=1 ./internal/core`.
  Expected: PASS.
- [ ] **Step 5: Commit** `feat(core): take a step, a message and a name from the
  agent of a task`.

### Task 3: The end of a step's turn reaches the agent

**Files:**
- Modify: `C/steps.go`, `C/steps_test.go`, `C/store.go`, `C/store_tasks.go`,
  `C/servos.go` (`take`, `finishReplay`), `C/commands.go` (`forwardOf`: `Step`)

**Interfaces:**
- Consumes: `agentOf`'s rules of an ended or a finishing agent.
- Produces:
  - `func (c *core) report(session uuid.UUID, body protocol.EventBody) (*protocol.LogEntry, error)`:
    the `Sent{Command: new id, Text, Step: &session}` for the agent, or nil. It
    runs before the event is stored.
  - `func (s *store) addEvent(e protocol.LogEntry, servoSeq int64, report *protocol.LogEntry) ([]protocol.LogEntry, error)`:
    one transaction. It gives no entry for a copy, and then stores no report.
  - `func (s *store) lastText(session uuid.UUID) (string, error)`: the last
    `text` after the last `turnEnded` that the log holds, or "".
  - `const maxReportText = 256 << 10`.

`report` gives nil for the agent itself, a session with no task, an agent that
ended or finishes, a `turnEnded` while the step has an open question, and an
`ended` that is not `failed`. `take` calls `stopAt("afterStore")` between the
store and the forward. `finishReplay` stores each `sessionLost` with its report
by `addEntries`; the forward of it goes with `waitingFor`.

The texts, with the name of the step or else its title, its id and its harness:

```
The step "Review" (id 019…, codex) ended its turn. Its last text:

<text>
```

```
The step "Review" (id 019…, codex) ended its turn with no text.
The step "Review" (id 019…, codex) failed: <reason>
The step "Review" (id 019…, codex) failed: its session was lost
```

A text over `maxReportText` is cut at a rune border, and
`\n\n[Magos cut <n> bytes]` follows.

- [ ] **Step 1: Write the failing tests:**

  ```go
  func TestReport_theLastTextOfTheTurn(t *testing.T)      // Send{Step} to the Servo, the exact words
  func TestReport_noText(t *testing.T)
  func TestReport_secondEndTakesOnlyNewerText(t *testing.T)
  func TestReport_aMessageInTheTurnHidesNoText(t *testing.T) // text, sent to the step, turnEnded: the text goes
  func TestReport_longTextIsCut(t *testing.T)             // 300 KiB of "é": valid UTF-8, turnEnded stored
  func TestReport_openQuestionHoldsIt(t *testing.T)       // none; after answer, text, turnEnded: one
  func TestReport_failedAndLost(t *testing.T)
  func TestReport_none(t *testing.T)                      // done, cancelled, the agent's own end, an ended agent, a finishing agent
  func TestReport_aCopyOfTheEventReportsOnce(t *testing.T)
  func TestReport_survivesAStopAfterTheStore(t *testing.T) // Config.TestStop "afterStore": the log holds both, and the next core forwards it
  func TestReport_inAPauseWaitsForTheWayOn(t *testing.T)  // continueTask sends Continue to the agent
  ```

- [ ] **Step 2: Run them.** Expected: FAIL, no `Send` comes.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run the package.** Expected: PASS.
- [ ] **Step 5: Commit** `feat(core): give the agent the last text of a step`.

### Task 4: The Servo starts a step

**Files:**
- Modify: `S/claude.go`, `S/claude_lines.go` (the `status` of an MCP server),
  `S/codex.go`, `S/sessions.go` (`runHarness`, `hand`), `S/pause.go`,
  `S/resume.go`, `S/servo.go` (`self string`, from `os.Executable()` in `Run`)
- Test: `S/claude_test.go`, `S/codex_test.go`, `S/pause_test.go`

**Interfaces:**
- Consumes: `Start.Model`, `Start.Effort`, `Send.Step`.
- Produces: `func leads(m protocol.Start) bool` (its task is its own id) and
  `func isStep(m protocol.Start) bool` (it has a task with another id). A start
  of an older build has no task and is neither.

| Session | Claude Code gets | Codex gets |
| --- | --- | --- |
| each | `--model=<m>`, `--effort=<e>` when given, at a start and at a resume | `model` in `thread/start` and `thread/resume`, `effort` in each `turn/start` |
| `leads` | `--mcp-config` with the JSON below | nothing |
| `isStep` | `--disallowedTools=AskUserQuestion` | `stepInstructions` before `codexInstructions` |

```json
{"mcpServers":{"magos":{"type":"stdio","command":"<self>","args":["mcp","--core","<cfg.Core>","--session","<id>"],"alwaysLoad":true}}}
```

```go
// stepInstructions
"You work on a step for another agent, which reads your last message. The person does not read along: " +
	"do not ask them with request_user_input_async. When you need an answer, end your turn with the question."
```

`hand` wakes a paused run only for a send with no `Step`; the fact is kept as
now. The two texts before the messages of a resume change, as a step sends them
too: `sentText` is "Before the restart these messages came for you. Some of them
can be in your history already:" and `sentWhilePausedText` "These messages came
for you. Some of them can be in your history already:". The first init line of a
session that `leads` logs a `[WARN]` when no server `magos` has the status
`connected`, and the session goes on.

- [ ] **Step 1: Write the failing tests:** `TestClaudeStepArgs` and
  `TestCodexStepParams`, a table over leads or step, with and without a model
  and an effort, start and resume; a row has the model `--dangerous`.
  `TestSendOfAStepWakesNoPausedRun`: pause, `Send{Step}`, no process starts;
  `Continue`, and the first message holds the text and
  `sentWhilePausedText`. `TestClaudeWithNoMagosServerGoesOn`: one `[WARN]`, and
  the turn ends. `TestClaudeStartsIsolated` stays as it is: its start has no
  task.
- [ ] **Step 2: Run them.** Expected: FAIL.
- [ ] **Step 3: Implement.** The adapters keep the start in a field, so
  `command` keeps its signature.
- [ ] **Step 4: Run** `./internal/servo`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(servo): start a step with its model, and give the
  agent the server of Magos`.

### Task 5: The list of the harnesses

**Files:**
- Create: `S/models.go`, `S/models_test.go`, `S/testdata/models/claude.jsonl`,
  `S/testdata/models/codex.jsonl`
- Modify: `S/fake_claude_test.go`, `S/fake_codex_test.go`: a mode `models` that
  answers from the recording, and a mode `mute` that answers nothing

**Interfaces — produces:**

```go
type harnessInfo struct {
	Harness   string      `json:"harness"`
	Installed bool        `json:"installed"`
	SignedIn  bool        `json:"signedIn"`
	Models    []modelInfo `json:"models"`
	Problem   string      `json:"problem,omitempty"` // why the models are missing
}
type modelInfo struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Efforts     []string `json:"efforts"`
}
func listHarnesses(ctx context.Context, env []string, wait time.Duration) []harnessInfo // claude, then codex
```

- Both at once, each within `wait` (10 s). The CLI runs in a new empty folder
  that goes afterwards, in its own process group, with stdin open until its
  answer, and then ends as `runCommand` ends its group.
- Claude Code: `claudeArgs`, `--settings` of `claudeSettings(nil)` and
  `--no-session-persistence`, then the line
  `{"type":"control_request","request_id":"1","request":{"subtype":"initialize"}}`.
  From `response.response.models`: `value`, `displayName`, `description`,
  `supportedEffortLevels`. The struct that decodes it has no other field.
- Codex: `codexArgs`, `initialize`, `initialized`, `model/list`. From `data`,
  with no `hidden` one: `model`, `displayName`, `description`, and the
  `reasoningEffort` of each `supportedReasoningEfforts`.
- The sign-in: `claude auth status` and `codex login status` through
  `runCommand`, the exit code only.

- [ ] **Step 1: Record** both answers once with the real CLIs. Write only the
  `models` array of Claude Code and the `data` array of Codex into `testdata`,
  one line each, so that `TestRecordingsHoldNoPrivateText`, which takes
  `testdata/*/*.jsonl`, reads them. Read both files too.
- [ ] **Step 2: Write the failing tests:** `TestListHarnesses` against the
  recordings; one CLI not on the `PATH` (`installed` false, the other one
  listed); a sign-in with exit 1; `mute` with a wait of 200 ms, which gives
  `Problem` "claude did not answer in 200ms" and leaves no process; an answer
  whose `account` holds `private@example.com`, which is neither in the result
  nor in the log.
- [ ] **Step 3: Run them.** Expected: FAIL. **Step 4: Implement. Step 5: Run.**
  Expected: PASS.
- [ ] **Step 6: Commit** `feat(servo): ask each harness for its models`.

### Task 6: `magos mcp`

**Files:**
- Create: `S/mcp.go` (the server and its four tools), `S/mcp_link.go` (one
  command to the core), `S/mcp_test.go`, `apps/magos/steps_test.go`
- Modify: `S/link.go` (`checkCore` becomes a function), `apps/magos/main.go`,
  `apps/magos/main_test.go`, `apps/magos/go.mod`

**Interfaces:**
- Consumes: `listHarnesses`, `harnessEnv`, the role `session`.
- Produces:
  - `func checkCore(nc net.Conn, sock string, uid int) error`
  - `type MCPConfig struct { Core string; Session uuid.UUID }`
  - `func RunMCP(ctx context.Context, cfg MCPConfig, in io.ReadCloser, out io.WriteCloser) error`
  - `func (l coreLink) do(ctx context.Context, id uuid.UUID, m protocol.Message) (protocol.CommandResult, error)`
- The command: `mcp --core <socket> --session <id>`, both needed. It takes no
  data folder, no lock and no log file; stdout belongs to MCP, and the log goes
  to stderr. The usage text gets the line `mcp    Serve the tools of an agent
  on stdio.`

`do` tries for up to 30 s, 250 ms apart, with the same message: again after a
failed dial, a broken link and `unavailable`. It stops at once for a core of
another user, a `versionMismatch` and each other outcome. `refused` is the error
of the tool with the reason of the core and no words before it. After 30 s the
error is the last reason, or "the core does not answer".

| Tool | Input | Output |
| --- | --- | --- |
| `harnesses` | none | `{"harnesses": [harnessInfo]}` |
| `start_step` | `name`, `brief`, `harness`; `model`, `effort` optional | `{"step": "<id>"}` |
| `message_step` | `step`, `text` | "Sent." |
| `name_task` | `name` | "Named." |

`""` for `model` or `effort` counts as none. The descriptions of the tools and
of their fields say what the table of the spec says; the instructions are its
quote.

- [ ] **Step 1: Add the library:** `go -C apps/magos get
  github.com/modelcontextprotocol/go-sdk@v1.9.1`.
- [ ] **Step 2: Write the failing tests** in `S/mcp_test.go`, with
  `mcp.NewInMemoryTransports()` and the `fakeCore`:

  ```go
  func TestMCP_toolsAndInstructions(t *testing.T)     // four names; the instructions hold "`codex exec`"
  func TestMCP_startStep(t *testing.T)                // the hello and the Dispatch; "" gives a nil model
  func TestMCP_refusedIsTheErrorOfTheCall(t *testing.T) // IsError, the text "the task is paused"
  func TestMCP_brokenLinkSendsTheSameID(t *testing.T) // the core closes before the result: two dispatches, one id
  func TestMCP_unavailableIsTriedAgain(t *testing.T)
  func TestMCP_coreOfAnotherUser(t *testing.T)        // no command is sent, no second dial
  func TestMCP_tooLongBriefSaysSo(t *testing.T)       // an error; the next call works
  func TestMCP_stepThatIsNoID(t *testing.T)
  ```

  In `main_test.go`: `mcp` with no flag gives the exit code 2, and inside a
  Magos session it runs.
- [ ] **Step 3: Run them.** Expected: FAIL. **Step 4: Implement. Step 5: Run.**
  Expected: PASS.
- [ ] **Step 6: Write the test of the processes**, `TestStepsThroughMCP` in
  `apps/magos/steps_test.go`: the real core and Servo with the harness of the
  scripts, `magos mcp` through `mcp.CommandTransport`, and the fake CLIs on the
  `PATH`. `harnesses` lists both. The first session waits;
  `start_step` starts a script that says "Two findings." and ends its turn; the
  log holds the `sent` of the first session with that text and `step`;
  `message_step` reaches the step, whose next text comes too; `name_task` changes
  the title. Then the core is killed and started again
  while a `start_step` waits, and the log holds one more step, not two.
- [ ] **Step 7: Run it 10 times** with `-count=10 -race`. Expected: PASS.
- [ ] **Step 8: Commit** `feat: serve the tools of an agent with magos mcp`.

### Task 7: The state of a task comes from its agent

**Files:**
- Modify: `P/Sources/MagosProtocol/TaskSummary.swift`, its tests lines 65-84;
  `M/Characters/AgentStatus.swift`, `M/Sessions/SessionDisplay.swift`,
  `M/Sessions/SessionStore.swift` (`note`)
- Test: `T/AgentStatusTests.swift`, `T/SeenRepliesTests.swift`,
  `T/TaskListTests.swift`

**Interfaces — produces**, in `MagosProtocol`:
- `Session.isStep: Bool` (`task != nil && task != id`)
- `TaskSummary.agent: Session` (`steps[0]`)
- `TaskSummary.openQuestions: [Question]`: of the agent first, then of each step,
  none of a session that ended
- `TaskSummary.state`: paused as now; `waiting` with an open question;
  `working` when any session works; else the status of the agent

- [ ] **Step 1: Write the failing tests.** The two tests of the last step
  change: `aFailedStepLeavesTheStateOfTheAgent` (agent waits, step failed or
  lost: `waiting`) and `anEndedTaskHasTheStatusOfItsAgent` (agent failed, step
  done: `failed`). New: `aStepAtRestLeavesTheAgentFree` (`AgentStatus`: the agent
  works, a step waits with no question: `working`; a step failed last, the agent
  is done: `idle`); `theEndOfAStepIsNoReply` (a `turnEnded` of a step after the
  mark: `asks` stays false; of the agent: true); `theStepNamesTheStateWhileItWorks`
  ("Review · working"; with the step at rest and the agent in a question:
  "Waiting for you").
- [ ] **Step 2: Run them.** Expected: FAIL. **Step 3: Implement.** In
  `AgentStatus.of`, a step counts only while it works or waits with a question.
  In `note`, the session must be no step. **Step 4: Run both packages.**
  Expected: PASS.
- [ ] **Step 5: Commit** `feat(mac): take the state of a task from its agent`.

### Task 8: The talk knows its steps

**Files:**
- Modify: `M/Talk/Talk.swift`, `M/Talk/TalkStore.swift`
- Test: `T/TalkTests.swift`, `T/TalkStoreTests.swift`

**Interfaces — produces:**
- `Talk.Body.step(UUID)`: a `dispatched` of another session whose `task` is the
  session of this talk
- `Talk.asked: Int?` and `Talk.rested: Int?`: the time of the last message to
  the session, and of its last `turnEnded` after it (nil while a turn runs)
- `TalkStore.steps: [UUID: Talk]`: the talks of the other sessions of the open
  task

A `sent` with a `step` makes no row and closes no row of actions. `TalkStore`
gives each entry of the task to `talk`, whose `last` is then the last number of
the task, and to the talk of its session. `take` accepts an entry of the task,
of a session in `steps`, and a `dispatched` with this `task`. `open` of another
task empties `steps`; a reload keeps both.

- [ ] **Step 1: Write the failing tests:** `aStepIsARowWhereItStarted` (text,
  dispatched of B, text: `[.text, .step(B), .text]`); `twoStepsAreTwoRows`;
  `theMessageOfAStepIsNoRow` (between two calls: one row of two actions);
  `aSecondMessageStartsTheTimeAgain` (`asked` moves, `rested` is nil);
  `theTalkOfAStepFollowsLive` (read, then a live text of B);
  `aStepThatStartsLiveGetsATalk`; `aReloadKeepsTheTalkOfAStep`;
  `anotherTaskHasNoStepsOfTheFirst`.
- [ ] **Step 2: Run them.** Expected: FAIL. **Step 3: Implement. Step 4: Run.**
  Expected: PASS.
- [ ] **Step 5: Commit** `feat(mac): fold the steps of a task into its talk`.

### Task 9: The line of a step, and its page

**Files:**
- Create: `M/Talk/StepRow.swift` (the line and `stepWords`),
  `M/Talk/StepPage.swift`, `T/StepRowTests.swift`
- Modify: `M/Talk/TalkRows.swift`, `M/Talk/TaskPage.swift`,
  `M/Window/WindowPlaces.swift` (`Page.step(UUID)`),
  `M/Window/MainView.swift` (`page`), `M/Window/AgentInspector.swift` when its
  switch needs it

**Interfaces — produces:**
- `func stepWords(_ session: Session, _ talk: Talk?, now: Int) -> String`

  | State | Words |
  | --- | --- |
  | open question | `Waiting for you` |
  | paused | `Paused` |
  | works | `Working · 4 min`, from `asked`, at least 1 min |
  | waits | `Replied · 12 min`, from `asked` to `rested` |
  | ended | `Done`, `Failed`, `Cancelled`, `Lost` |

- `StepPage(session: Session, store: SessionStore)`: its `TalkRows`, and a line of
  its own at the foot with `stepWords`, the harness and the model. No field. It
  opens the talk of its task. `StateLine` of `TaskPage.swift` takes a task, so it
  does not fit.

The row is a `NavigationLink(value: Page.step(id))` in the plain style: the name,
then the harness and the model in the secondary grey, and `stepWords` at the
end, which never truncates; the name truncates first. A step that works has the
mini spinner in the slot where the others have their symbol. The model is the
one of the session, and until `started` none. Look: the artboards.

- [ ] **Step 1: Write the failing tests** of `stepWords`, one for each row of the
  table; a name with a line break shows its first line; a step with no name
  shows its title.
- [ ] **Step 2: Run them.** Expected: FAIL. **Step 3: Implement. Step 4: Run.**
  Expected: PASS.
- [ ] **Step 5: Look at it.** Render the talk with three steps, one that works,
  one that replied and one that failed, and the page of a step, offscreen in a
  temporary test, light and dark, at the widths 560 and 900. Compare with the
  artboards, and remove the test.
- [ ] **Step 6: Commit** `feat(mac): show each step of a task as a line that
  opens its talk`.

### Task 10: The question of a step, and an agent that ended

**Files:**
- Modify: `M/Talk/FieldAction.swift`, `M/Talk/TaskField.swift`,
  `M/Talk/TaskPage.swift`
- Test: `T/FieldActionTests.swift`, `T/TaskFieldTests.swift`,
  `T/FinishTests.swift`

`FieldAction.of` and `TaskField` read `task.openQuestions` in place of
`steps[0].questions`. `of`, in this order: nil while the task finishes;
`.answer` with an open question; then, when the agent ended: `.goOn` for a paused
task and `.pause` for one that works, both only when linked, else nil; then as
now. `TaskPage` shows the foot of the field while `of` gives an action. With an
agent that ended and no question, only the button stands there, at the right,
and no field. `finish` stays as it is: it cancels the agent first.

- [ ] **Step 1: Write the failing tests:** `theQuestionOfAStepIsAnswered` (the
  card shows it, and the `Answer` names its question);
  `theQuestionOfTheAgentComesFirst`; `aStepOutlivesItsAgent` (agent failed, step
  works: `.pause`, no message field; with a question: `.answer`; at rest: nil);
  `theFinishCancelsTheAgentFirst`.
- [ ] **Step 2: Run them.** Expected: FAIL. **Step 3: Implement. Step 4: Run all
  Swift tests.** Expected: PASS.
- [ ] **Step 5: Commit** `feat(mac): answer the question of a step on the page
  of its task`.

### Task 11: The records

**Files:** as *Records* of the spec lists them. Load `craft:product` before the
PDRs and `craft:architecture` (`adrs.md`) before the ADRs.

- [ ] **Step 1:** ADR 0022, "The agent of a task reaches the core through an MCP
  server, and a step answers with a message": the options and the drops of
  *Approaches*, the role, the one transaction, the case that nothing guards, the
  way for #21.
- [ ] **Step 2:** ADR 0003, 0011, 0012, 0015, 0018 and 0019, each with its line
  under *Updates*; PDR 0006 (with the *Checked* line of #58), 0018 and 0029.
- [ ] **Step 3:** `docs/ARCHITECTURE.md`: `steps.go`, `mcp.go`, `mcp_link.go`,
  `models.go`, `StepRow.swift`, `StepPage.swift`, and *Inside a harness
  session*. `apps/magos/AGENTS.md`: how to record the lists of the models again.
- [ ] **Step 4:** A `haiku` subagent looks for each other passage that the change
  makes false. Fix those.
- [ ] **Step 5: Commit** `docs: record how the agent of a task runs its steps`.

### Task 12: By hand, on the real harnesses

A core, a Servo and an app of this worktree, on data folders of their own.

- [ ] **Step 1:** A task on Claude Code that is told to start two steps at once,
  one on each harness: both lines show, both texts reach the agent, each page
  opens its own talk.
- [ ] **Step 2:** A step with the model `nosuchmodel`; a pause in the turn of a
  step, and the way on; a `kill -9` of the core and then of the Servo in the
  turn of a step. After each one, the agent has the text of the step, and no
  step runs twice.
- [ ] **Step 3:** A task that starts from an issue number gets its name.
- [ ] **Step 4:** Run `make check`. Expected: PASS. Then go to
  `craft:review-loop`.

The trial on a real issue comes after the merge: it needs the running Magos of
this Mac to be replaced, and the owner says when. Its rules, for a pass and for a
fail, are in *The trial, and done when* of the spec; write down the version of
craft that ran.
