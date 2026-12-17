# The Codex adapter of the Servo: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `start` of the harness `codex` runs the person's
`codex app-server` as a Magos session, with the same events, sends,
questions and stops as a Claude Code session.

**Architecture:** The loop of a harness process moves out of
`claude.go` into `harness.go`, behind a small interface `harness`;
Claude Code and Codex are its two implementations. The question rules
of `askCall` move into `questions.go`, which both use. Codex speaks
JSON-RPC through a small `rpcClient` of `jsonrpc.go`; `codex.go` holds
its state, and `codex_lines.go` maps its items to events. The tests
replay recorded sessions of each harness through the mock of `starter`.

**Tech Stack:** Go (the version of `apps/magos/go.mod`), `encoding/json/v2`
and `jsontext`, the stdlib `uuid`, testify, moq, golangci-lint.

**Spec:** `docs/superpowers/specs/2026-12-17-codex-adapter-design.md`

## Global Constraints

- The command line: `codex app-server --disable memories`. No `--model`.
- `thread/start` params: no `cwd`; `approvalPolicy: "never"`;
  `sandbox: "danger-full-access"`; `developerInstructions`: "When you ask
  the person a question with request_user_input_async, end your turn
  right after it: do not sleep or wait, and do not answer for the
  person. Their answer comes as the next user message."
- `initialize` params: `clientInfo: {"name": "magos", "title": "Magos",
  "version": "dev"}`. Magos has no version yet, so the version is `dev`.
- The Servo's request ids are the integers 1, 2, 3 and on, in the order
  of its writes. No `jsonrpc` field.
- The hooks text: `these hooks of Codex are not trusted: <source paths,
  joined with ", ">: run codex, open /hooks and trust them, then start
  the session again`. A hook fails the check when `enabled` is true and
  `trustStatus` is neither `trusted` nor `managed`.
- The refusal text: `Codex refused the message: <message>`.
- The reply to a request of Codex: a JSON-RPC error, code -32601,
  message `Magos does not handle <method>`.
- The exit text: `<bin> ended with code <n>: <last line of stderr>`, and
  `<bin> is not on the PATH of the login shell`.
- The Recommended mark: the suffix ` (Recommended)` of a label.
- An answer line: `<title>: <answer>`, the answer being the full labels
  as offered, joined with `", "`, or the text of the reply with no
  option; with options and a text, the next line is `Note: <text>`.
- The recordings: `apps/magos/internal/servo/testdata/codex/<version>-<case>.jsonl`;
  `-record-codex` adds `-c model="gpt-6-luna" -c model_reasoning_effort="low"`.
- I-1, I-2, I-8: no new import between the core, the Servo and the
  protocol. I-4: the Servo reads no file of `~/.codex`.
- No change of `packages/protocol`. `emit` never waits; `forward` never
  waits for a session.
- The gate: `PATH=$HOME/go/bin:$PATH make check-magos` at zero issues.
  revive allows 4 parameters and 3 results; `dupl` is at 100 tokens; no
  `//nolint`.
- Commits: `type: sentence`, no `Co-Authored-By:` trailer. Load
  `craft:go-conventions` before the first Go edit.

## Review Focus

1. A send or a reply before the first `turn/start` (while `hooks/list`
   waits): it must go out after the prompt, in order. Pinned in Task 6
   (`early-send-by-hand`).
2. A sub-agent that never ends: a stop must end the session as
   cancelled, with no `turnEnded` out. Pinned in Task 6
   (`collab-by-hand`).
3. A turn that ends with `status: "failed"`: the person must see the
   error text before the end of the turn. Pinned in Task 6
   (`failed-turn-by-hand`).
4. A request of Codex that the adapter does not handle (an MCP
   elicitation): it must get the error reply, and the session goes on.
   Pinned in Task 6 (`failed-turn-by-hand`).
5. A recording with the person's data: the host name, `codexHome`, an
   installation id, a plan. Pinned in Task 8
   (`TestPrivateTextOfCodex`).

---

### Task 1: Move the loop of a harness process into harness.go

A move with no change of behaviour: each test of the Servo passes with
no change but the renames below.

**Files:**
- Create: `apps/magos/internal/servo/harness.go`
- Modify: `apps/magos/internal/servo/claude.go` (all of `claude`,
  `claudeRun`, `end`, `write`, `writer`, `exitText` leave it)
- Modify: `apps/magos/internal/servo/sessions.go:155-170` (`runHarness`)

**Interfaces:**
- Produces, in `harness.go`:

```go
// harness is the part of a session that differs from harness to harness.
// runProcess calls it from one goroutine, so it needs no lock.
type harness interface {
	// command gives the binary and the arguments of the session m.
	command(m protocol.Start) (bin string, args []string)
	// begin writes the first lines of the session m.
	begin(r *harnessRun, m protocol.Start)
	// line handles a line of stdout. It reports false when the session
	// ended: an event did not fit, or the harness emitted failed(why).
	line(r *harnessRun, b []byte) bool
	// inbox handles the sends and the replies of the inbox, in order.
	inbox(r *harnessRun, msgs []protocol.Message)
	// interrupt writes what interrupts the turn, at a stop.
	interrupt(r *harnessRun)
}

type harnessRun struct {
	s   *servo
	sid uuid.UUID
	bin string
	p   harnessProc
	h   harness
	in  chan []byte
}

func (s *servo) runProcess(ctx context.Context, ses *session, m protocol.Start, h harness)
func (r *harnessRun) emit(body protocol.EventBody) bool // r.s.emit(r.sid, body)
func (r *harnessRun) write(b []byte, err error)
func (r *harnessRun) writer()
func (r *harnessRun) end(lines <-chan []byte, lastErr <-chan string, wait time.Duration)
func exitText(bin string, err error, last string) string
```

- Produces, in `claude.go`: `type claudeHarness struct { events
  claudeEvents; calls map[string]*askCall }` with the five methods, and
  `callOf`.
- `quitWait` and `inLines` move to `harness.go`.

- [ ] **Step 1: Move the code.** `runProcess` is today's `claude` with
  `m.Session` as `sid`, `h.command(m)` for the start, `h.begin` in place
  of `r.write(userLine(m.Prompt))`, `h.line`, `h.inbox`, and
  `r.h.interrupt(r)` in `end` in place of `r.write(interruptLine())`.
  Each "claude" in a text of the loop becomes `r.bin` (the `what` of
  `readLines`, "write to", "close the stdin of", "kill", "ended",
  `exitText`, "is not on the PATH of the login shell").
- [ ] **Step 2:** `runHarness` becomes a switch on `m.Harness`: `claude`
  calls `s.runProcess(ctx, ses, m, &claudeHarness{calls:
  map[string]*askCall{}})`; `script` and the error stay as they are.
- [ ] **Step 3: Run the tests.** `go -C apps/magos test -race -count=1 ./internal/servo`.
  Expected: PASS, with no test file changed.
- [ ] **Step 4: Run the gate.** `PATH=$HOME/go/bin:$PATH make check-magos`. Expected: PASS.
- [ ] **Step 5: Commit** `refactor: move the loop of a harness process out of claude.go`.

### Task 2: Move the question rules into questions.go

A move with no change of behaviour: `TestAskCall*` pass unchanged.

**Files:**
- Create: `apps/magos/internal/servo/questions.go`,
  `apps/magos/internal/servo/questions_test.go`
- Modify: `apps/magos/internal/servo/claude_lines.go:152-265`

**Interfaces:**
- Produces:

```go
// askedQuestion is a question that a harness asked, with its options as
// the harness gave them.
type askedQuestion struct {
	header, text string
	options      []askedOption
	multiple     bool
}

type askedOption struct{ label, description string }

// questionCall holds the questions of one call of a harness, their ids
// and their replies.
type questionCall struct {
	questions []askedQuestion
	ids       []uuid.UUID
	replies   map[uuid.UUID]protocol.Reply
}

func newQuestionCall(callID string, qs []askedQuestion) (*questionCall, []protocol.Question)
func (c *questionCall) answer(r protocol.Reply) bool
// answerOf gives the answer to question i and its note: the full labels
// of the chosen options joined with ", ", else the text of the reply; the
// note is the text of a reply that also has options, else "".
func (c *questionCall) answerOf(i int) (answer, note string)
```

- `askCall` becomes `{ requestID string; input map[string]jsontext.Value;
  *questionCall }`; `newAskCall`, `answer` and `response` keep their
  signatures.

- [ ] **Step 1: Write the failing test** `TestQuestionCall` in
  `questions_test.go`: two questions, the first with options
  `"hello (Recommended)"` and `"hi"`, the second with none. Assert:
  the events have `Choice{Options: [{Label: "hello", Recommended: true},
  {Label: "hi"}], FreeText: true}` and `FreeText{}`, `CallID` the given
  id; `answer` gives false after one reply and true after both; with the
  reply `{Options: [0, 7], Text: "twice"}` to the first,
  `answerOf(0) == ("hello (Recommended)", "twice")`; with the reply
  `{Text: "Ivy"}` to the second, `answerOf(1) == ("Ivy", "")`.
- [ ] **Step 2: Run it.** `go -C apps/magos test -run TestQuestionCall ./internal/servo`. Expected: FAIL, `newQuestionCall` undefined.
- [ ] **Step 3: Move** the event building of `newAskCall` and all of
  `answer`, with its `[WARN]` line for an index out of the options, into
  `questions.go`; `response` reads `answerOf`.
- [ ] **Step 4: Run the tests.** `go -C apps/magos test -race -count=1 ./internal/servo`. Expected: PASS.
- [ ] **Step 5: Commit** `refactor: share the question rules of the harnesses`.

### Task 3: Replay the recordings of any harness

**Files:**
- Create: `apps/magos/internal/servo/cases_test.go` (the generic part of
  `claude_cases_test.go`: `driver`, `kindOf`, `eventLine`, `runCase`,
  `caseFile(s)`, `replayCase`, `play`, `exitError`, `sameLine`,
  `recordCase`, `scrub`, `recorder`, `lineWriter`, `privateText`,
  `accountKeys`, `TestRecordingsHoldNoPrivateText`,
  `TestPrivateTextOnALoneSurrogate`). `recordCase` runs
  `<harness> --version`, and the fake of each harness is the variable
  `MAGOS_FAKE_<HARNESS>` (Task 7).
- Modify: `apps/magos/internal/servo/claude_cases_test.go` (keeps the
  flag, the cases and `TestClaudeCases`)
- Modify: `apps/magos/internal/servo/claude_test.go:22-28`

**Interfaces:**
- Produces:

```go
// recordedCase is a recorded session: the prompt of its start and the
// forwards that its drive sends. A case with no prompt is written by hand.
type recordedCase struct {
	name, prompt string
	drive        func(d *driver)
}

// harnessCases are the recorded sessions of one harness.
type harnessCases struct {
	harness string                        // the name of a start, and the binary
	dir     string                        // testdata/<harness>
	cases   []recordedCase
	args    func(sid uuid.UUID) []string  // the arguments of the adapter
	model   []string                      // the arguments a recording adds
	filter  func() lineFilter             // nil: a recording keeps each line
}

// lineFilter gives the line to keep for a line with its prefix, or false.
type lineFilter func(line string) (string, bool)

func testCases(t *testing.T, h harnessCases, record bool)
func (p *peer) startHarness(harness, prompt string, repository *string) protocol.Start
// versionOf gives the first field of out that starts with a digit.
func versionOf(out string) string
```

- `claudeRecordings` is the `harnessCases` of Claude Code: `args`
  appends `"--session-id", sid.String()` to `claudeArgs`, `model` is
  `{"--model", "haiku"}`. `TestClaudeCases` calls
  `testCases(t, claudeRecordings, *recordClaude)`. `startClaude` calls
  `startHarness("claude", …)`. `TestRecordingsHoldNoPrivateText` reads
  each folder of `testdata`.

- [ ] **Step 1: Write the failing test** `TestVersionOf`:
  `versionOf("2.1.2 (Claude Code)\n") == "2.1.2"` and
  `versionOf("codex-cli 0.178.0\n") == "0.178.0"`.
- [ ] **Step 2: Run it.** Expected: FAIL, `versionOf` undefined.
- [ ] **Step 3: Move and generalize** as the Interfaces block says.
  `recorder` takes the `harnessCases`: it appends `model` to the
  arguments and passes each whole line through `filter`. The messages of
  `sameLine` and of `replayCase` say "the harness", not "Claude Code".
- [ ] **Step 4: Run the tests.** `go -C apps/magos test -race -count=1 ./internal/servo`. Expected: PASS, the recordings of `testdata/claude` unchanged.
- [ ] **Step 5: Commit** `test: replay the recorded sessions of any harness`.

### Task 4: A JSON-RPC client for harnesses

**Files:**
- Create: `apps/magos/internal/servo/jsonrpc.go`, `apps/magos/internal/servo/jsonrpc_test.go`
- Modify: `apps/magos/internal/servo/claude_lines.go:303-310`
  (`marshalLine` says "write a line for a harness")

**Interfaces:**
- Produces:

```go
// rpcLine is a line of JSON-RPC 2.0 with no jsonrpc field: a request
// (id and method), a notification (method) or a response (id).
type rpcLine struct {
	ID     jsontext.Value `json:"id,omitzero"`
	Method string         `json:"method,omitzero"`
	Params jsontext.Value `json:"params,omitzero"`
	Result jsontext.Value `json:"result,omitzero"`
	Error  *rpcError      `json:"error,omitzero"`
}

type rpcError struct {
	Code    int64  `json:"code"`
	Message string `json:"message"`
}

// rpcClient gives the requests of the Servo the ids 1, 2, 3 and on, and
// keeps the method of each one that waits for its response.
type rpcClient struct {
	next    int64
	pending map[int64]string
}

func parseRPC(b []byte) (rpcLine, error)
func (c *rpcClient) request(method string, params any) ([]byte, error)
// response gives the method of the request that l answers, and forgets
// it; false when l answers no request of c.
func (c *rpcClient) response(l rpcLine) (string, bool)
func rpcNotification(method string, params any) ([]byte, error)
func rpcErrorReply(id jsontext.Value, message string) ([]byte, error)
```

- [ ] **Step 1: Write the failing test** `TestRPCClient`: two requests
  give `{"id":1,"method":"initialize","params":{"a":1}}` and
  `{"id":2,"method":"thread/start","params":{}}` (equal as JSON);
  `response` of `{"id":2,"result":{}}` gives `("thread/start", true)`,
  then false for the same line; `response` of `{"id":"x","method":"m"}`
  gives false. `rpcErrorReply(jsontext.Value("7"), "no")` gives
  `{"id":7,"error":{"code":-32601,"message":"no"}}`.
  `rpcNotification("initialized", nil)` gives `{"method":"initialized"}`.
- [ ] **Step 2: Run it.** Expected: FAIL, undefined.
- [ ] **Step 3: Implement** in `jsonrpc.go`, with `marshalLine` and
  `lenient` of `claude_lines.go`.
- [ ] **Step 4: Run it.** Expected: PASS.
- [ ] **Step 5: Commit** `feat: add a JSON-RPC client for the harnesses of the Servo`.

### Task 5: Map the items of Codex to events

**Files:**
- Create: `apps/magos/internal/servo/codex_lines.go`, `apps/magos/internal/servo/codex_lines_test.go`

**Interfaces:**
- Consumes: `askedQuestion`, `questionCall`, `answerOf` (Task 2).
- Produces:

```go
// codexParams is the part of the params of a notification that the
// adapter reads.
type codexParams struct {
	ThreadID string         `json:"threadId"`
	Turn     codexTurn      `json:"turn"`
	Item     jsontext.Value `json:"item"`
	Status   struct{ Type string `json:"type"` } `json:"status"`
}

type codexTurn struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Error  *struct{ Message string `json:"message"` } `json:"error"`
}

// codexItem is the part of an item that the adapter reads.
type codexItem struct { /* type, id, text, questions, command,
	commandActions[].command, aggregatedOutput, exitCode, status,
	changes[].path, server, tool, result.content[].text, error.message,
	query, kind, agentPath, agentThreadId */ }

func parseItem(raw jsontext.Value) (codexItem, error)
// stepCall gives the toolCall of a step at its item/started, with the
// item as its input; false for an item that is no step.
func stepCall(it codexItem, raw jsontext.Value) (protocol.ToolCall, bool)
// stepResult gives the toolResult of a step at its item/completed.
func stepResult(it codexItem) (protocol.ToolResult, bool)
// askedOf gives the questions of an agentMessage, and nil for none.
func askedOf(it codexItem) []askedQuestion
// answerText gives the user message that answers c.
func answerText(c *questionCall) string
```

- `stepCall` and `stepResult` cover `commandExecution`, `fileChange`,
  `mcpToolCall`, `webSearch` and `collabAgentToolCall`, with the name,
  `arg`, `output` and `isError` of the step table of the spec.
  `subAgentActivity` is not a step here: Task 6 handles it.

- [ ] **Step 1: Write the failing tests**, on items copied from the
  probe outputs of the spec, as JSON in the test:
  - `TestCodexSteps`, table-driven, one row per kind: a
    `commandExecution` with one `commandActions` entry `echo hi` gives
    `ToolCall{Name: "Shell", Arg: "echo hi"}`, and with two entries the
    `command`; its result with `exitCode: 1` gives `IsError: true` and
    the `aggregatedOutput`; a `fileChange` gives `Edit` and the first
    path; an `mcpToolCall` of server `s` and tool `t` gives `s/t` and
    the text of its result, and with an `error` its message and
    `IsError`; a `webSearch` gives `WebSearch` and its `query`; a
    `collabAgentToolCall` with `tool: "spawnAgent"` gives `Agent` and
    `spawnAgent`, and `status: "failed"` gives `IsError`; an
    `agentMessage` gives false. Each `CallID` is the item id, each
    `Input` the raw item.
  - `TestCodexQuestions`: an `agentMessage` with `questions: [{"title":
    "Which greeting?", "options": ["hello (Recommended)", "hi"]},
    {"title": "Name?", "options": []}]` gives two asked questions;
    after the replies `{Options: [0], Text: "twice"}` and
    `{Text: "Ivy"}`, `answerText` gives
    `"Which greeting?: hello (Recommended)\nNote: twice\nName?: Ivy"`.
- [ ] **Step 2: Run them.** Expected: FAIL, undefined.
- [ ] **Step 3: Implement** in `codex_lines.go`.
- [ ] **Step 4: Run them.** Expected: PASS.
- [ ] **Step 5: Commit** `feat: map the items of Codex to the events of a session`.

### Task 6: Run a Codex session

**Files:**
- Create: `apps/magos/internal/servo/codex.go`,
  `apps/magos/internal/servo/codex_cases_test.go`,
  `apps/magos/internal/servo/testdata/codex/0.178.0-<case>.jsonl` for
  each case by hand below
- Modify: `apps/magos/internal/servo/sessions.go` (`anytime:
  m.Harness != "script"`; the comment of `anytime`; `runHarness` gets
  `codex`)

**Interfaces:**
- Consumes: Tasks 1, 2, 4, 5.
- Produces:

```go
var codexArgs = []string{"app-server", "--disable", "memories"}

// codexHarness is the state of a Codex session.
type codexHarness struct {
	rpc           rpcClient
	prompt        string
	thread, model string
	ready         bool              // the turn/start of the prompt is written
	queued        []string          // texts that wait for ready
	turn          string            // the active turn of the main thread, or ""
	held          bool              // a turnEnded waits for the sub-agents
	threads       map[string]bool   // other threads that are active
	agents        map[string]bool   // sub-agents of subAgentActivity that work
	resulted      map[string]bool   // sub-agents whose Agent step has its result
	asks          map[string]*questionCall // open messages, by item id
}

func newCodexHarness() *codexHarness
var recordCodex = flag.Bool("record-codex", false, "TestCodexCases records each case again with the real codex, on gpt-6-luna")
// codexRecordings: harness "codex", dir "testdata/codex", args codexArgs,
// model {"-c", `model="gpt-6-luna"`, "-c", `model_reasoning_effort="low"`},
// filter nil until Task 8.
var codexRecordings harnessCases
func TestCodexCases(t *testing.T) // testCases(t, codexRecordings, *recordCodex)
```

- The order of the start, by the response of each request:
  `begin` writes `initialize`; its response writes `initialized` and
  `thread/start`; that response sets `thread` and `model` and writes
  `hooks/list {threadId}`; that response checks the hooks, logs each
  entry's `errors` as `[WARN]`, writes `turn/start` of the prompt, sets
  `ready`, and writes each queued text as a `turn/start`. An `error` in
  one of these three responses emits `failed(<its message>)` and
  reports false.
- A `turn/start` response with an `error` emits
  `AgentText{"Codex refused the message: <message>"}`, and `TurnEnded`
  when `turn == ""` and not `held`.
- `turn/started` of the main thread: `turn = id`, `held = false`, emits
  `Started{Harness: "codex", Model: model}`. `turn/completed` of the main
  thread: `turn = ""`; with `status: "failed"`, first `AgentText` of the
  error message; then `TurnEnded`, or `held = true` while `threads` or
  `agents` is not empty. After each line, a `held` with both sets empty
  emits `TurnEnded`.
- `thread/status/changed` of another thread: `active` joins `threads`,
  any other status leaves it. `item/completed` of a `subAgentActivity`
  of the main thread: `started` emits `ToolCall{CallID: agentThreadId,
  Name: "Agent", Arg: agentPath}` and joins `agents`; `interacted`
  joins; `completed` and `interrupted` leave, and the first of them
  emits `ToolResult{IsError: kind == "interrupted"}`.
- `item/completed` of an `agentMessage` of the main thread: questions
  emit their `Question` events and open the call; else a text that is
  not empty emits `AgentText`. `item/started` and `item/completed` of a
  step emit `stepCall` and `stepResult`.
- A request of Codex gets `rpcErrorReply(id, "Magos does not handle " +
  method)`. Lines of other threads give no event.
- `inbox`: a `Send` gives its text; a `Reply` to an open call answers
  it, and the call with each reply gives `answerText` and closes; a
  reply to no open call logs `[INFO] reply <id> changes nothing`. Each
  text goes as `turn/start {threadId, input: [{type: "text", text}]}`,
  or into `queued` before `ready`.
- `interrupt` writes `turn/interrupt {threadId, turnId}` when `turn` is
  not "", and nothing else.

- [ ] **Step 1: Write the cases by hand** in `codex_cases_test.go` and
  their files, each with its `in:`, `out:`, `err:`, `exit:` and
  `event:` lines, as the files of `testdata/claude` show:
  - `exit-by-hand`: the response of `initialize`, then `err: boom` and
    `exit: 3`; event `ended{failed, "codex ended with code 3: boom"}`.
  - `start-error-by-hand`: `thread/start` gets
    `{"id":2,"error":{"code":-32600,"message":"bad"}}`; event
    `ended{failed, "bad"}`.
  - `untrusted-hook-by-hand`: `hooks/list` gives one enabled hook with
    `trustStatus: "untrusted"` and `sourcePath: "~/h.json"`, and one
    disabled; event `ended{failed, "these hooks of Codex are not
    trusted: ~/h.json: run codex, open /hooks and trust them, then
    start the session again"}`; no `turn/start` out.
  - `early-send-by-hand`: the drive sends "two" at once; `turn/start`
    of the prompt (id 4) comes before `turn/start` of "two" (id 5).
  - `refused-by-hand`: `turn/start` of a send between turns gets an
    error: events `text` "Codex refused the message: busy" and
    `turnEnded`; then a send in a turn gets an error: `text` only.
  - `failed-turn-by-hand`: an elicitation request of Codex gets the
    error reply; then `turn/completed` with `status: "failed"` and
    `error.message: "limit"`: events `text` "limit", then `turnEnded`.
  - `collab-by-hand`: `collabAgentToolCall` started and completed, a
    `thread/status/changed` of thread `c` to `active`; the main
    `turn/completed` gives no `turnEnded`; a stop then ends the session
    as cancelled, with `turn/interrupt` not written.
  - `sub-agent-by-hand`: `subAgentActivity` `started` (event
    `toolCall` Agent), the main `turn/completed`, the child's status to
    `idle`, then `completed`: events `toolResult`, then `turnEnded`, in
    that order; a later `completed` of the same agent gives nothing.
- [ ] **Step 2: Run them.** `go -C apps/magos test -run TestCodexCases ./internal/servo`. Expected: FAIL, `codexHarness` undefined.
- [ ] **Step 3: Implement** `codex.go` and the change of `sessions.go`.
- [ ] **Step 4: Run the tests.** `go -C apps/magos test -race -count=1 ./internal/servo`. Expected: PASS.
- [ ] **Step 5: Commit** `feat: run Codex sessions through codex app-server`.

### Task 7: The real start of codex, on a fake

**Files:**
- Create: `apps/magos/internal/servo/fake_codex_test.go`, `apps/magos/internal/servo/codex_test.go`
- Modify: `apps/magos/internal/servo/fake_claude_test.go` (`TestMain`
  also runs `fakeCodexMain` when `MAGOS_FAKE_CODEX` is set; `fakeClaude`
  calls a new `fakeHarness(t, bin, mode string) func(*servo)`)

**Interfaces:**
- Produces: `fakeCodexMain(mode string) int` with the modes `chat`
  (answers `initialize`, `thread/start` with `{"thread":{"id":"t"},
  "model":"fake"}`, `hooks/list` with `{"data":[]}`, and each
  `turn/start` with its response, `turn/started`, an `agentMessage`
  "echo: <text>" and `turn/completed`) and `deaf`; it writes
  `fake.json` as the fake claude does.

- [ ] **Step 1: Write the failing tests** in `codex_test.go`:
  - `TestCodexStarts`: on `chat`, a start of `codex` with "Hello." gives
    `Started{codex, fake}`, `AgentText{"echo: Hello."}`, `TurnEnded`;
    `fake.json` has `Args == codexArgs`, `Dir` the folder of the
    session, `Session` the session id.
  - `TestCodexStopEndsTheProcess`: on `deaf` with `stopWait` 300 ms, a
    stop ends the session as cancelled, and `gone(t, pid)`.
  - `TestServoStopEndsCodex`: as `TestServoStopEndsClaude`, on `chat`:
    the stop of the Servo leaves no `codex` process (`gone(t, pid)`).
- [ ] **Step 2: Run them.** Expected: FAIL, `fakeCodexMain` undefined.
- [ ] **Step 3: Implement** the fake.
- [ ] **Step 4: Run them.** Expected: PASS.
- [ ] **Step 5: Commit** `test: start codex as a real process on a fake`.

### Task 8: Record the Codex sessions

**Files:**
- Modify: `apps/magos/internal/servo/codex_cases_test.go` (the recorded
  cases, and `codexFilter` as the `filter` of `codexRecordings`)
- Modify: `apps/magos/internal/servo/cases_test.go` (`privateText`)
- Create: `apps/magos/internal/servo/testdata/codex/<version>-<case>.jsonl`
  for each recorded case

**Interfaces:**
- Produces: `codexFilter() lineFilter`. It keeps each `out:` line; drops
  each `err:` line, which holds the person's config; and keeps an `in:`
  line only when it is a response to a request of the Servo, a request
  of Codex, `turn/started`, `turn/completed`, `thread/status/changed`,
  or an `item/started` or `item/completed` of `agentMessage`,
  `commandExecution`, `fileChange`, `mcpToolCall`, `webSearch`,
  `collabAgentToolCall` or `subAgentActivity`. It rewrites the result of
  `initialize` to `{}`, of `thread/start` to `{"thread":{"id":…},"model":…}`,
  and of `hooks/list` to the `enabled`, `trustStatus` and `sourcePath`
  of each hook; it tracks the method of
  each `out:` request by its id to know which response is which.
- `privateText` also finds the keys `codexHome`, `installationId`,
  `hostName` and `planType`, and the host name of `os.Hostname()`.
  `accountKeys` already finds each key with `account`, `organization`,
  `email` or `user_id`, as the fields of `account/updated`.

- [ ] **Step 1: Write the failing test** `TestPrivateTextOfCodex`:
  `privateText` finds `{"codexHome":"x"}`, `{"installationId":"x"}`,
  `{"planType":"pro"}` and the host name; and `TestCodexFilter`: the
  response of `initialize` becomes `{"id":1,"result":{}}`, a
  `remoteControl/status/changed` and an `err:` line are dropped, an
  `item/completed` of a `reasoning` is dropped, and of an
  `agentMessage` is kept as it is.
- [ ] **Step 2: Run them.** Expected: FAIL.
- [ ] **Step 3: Implement**, and add the recorded cases, each on
  `gpt-6-luna`, with the drives:
  - `question`: "Ask me with your question tool which greeting I
    prefer, with the options hello and hi, and put \" (Recommended)\" at
    the end of the label of hello. Then say my answer and follow my
    note." — until `question`, until `turnEnded`, reply `[0]` "say it
    twice", until `turnEnded`, stop.
  - `two-questions`: "Ask me two questions at once with your question
    tool: my color, with the options red and blue, and my fruit, with
    the options apple and pear. Then repeat my answers." — two
    questions, `turnEnded`, replies `[1]` and `[0]`, `turnEnded`, stop.
  - `send-during-command`: "Run `sleep 3` in the shell, then say
    done." — until `toolCall`, send "Also end your reply with the word
    banana.", until `turnEnded`, stop.
  - `stop-during-command`: "Run `sleep 30` in the shell, then say
    done." — until `toolCall`, stop.
  - `turn-then-send`: "Say hi in one word." — until `turnEnded`, send
    "Now say bye in one word.", until `turnEnded`, stop.
  - `sub-agent`: "Spawn one sub-agent with spawn_agent: it runs `sleep
    20; echo child-done` in the shell and reports the output. Do not wait
    for it: end your turn at once with the word started." — until
    `turnEnded`, stop.
- [ ] **Step 4: Record.** `go -C apps/magos test -count=1 -timeout 20m -run TestCodexCases ./internal/servo -record-codex`.
  Read each new file: no path of the person, no text of the person's
  hooks or config. Check that `sub-agent` has the `toolResult` of the
  Agent step before its `turnEnded`, that `question` ends its turn after
  the question, and that `stop-during-command` ends as cancelled and
  `turn-then-send` as done. When `gpt-6-luna` does not do what a prompt
  asks, change the prompt, not the adapter.
- [ ] **Step 5: Run the tests.** `go -C apps/magos test -race -count=1 ./internal/servo`. Expected: PASS.
- [ ] **Step 6: Commit** `test: record Codex sessions for the adapter`.

### Task 9: The docs

**Files:**
- Modify: `docs/adr/0012-how-the-servo-starts-a-harness-session.md`,
  `docs/adr/0001-one-go-program-and-native-apps.md`,
  `docs/ARCHITECTURE.md`, `docs/pdr/0005-extensions.md`,
  `docs/pdr/0018-thread.md`, `README.md`, `apps/magos/AGENTS.md`,
  `apps/magos/internal/servo/servo.go:1-5`

- [ ] **Step 1: Load `craft:architecture`** and read `adrs.md` (*A
  changed ADR*). Write each change of the *Docs* section of the spec:
  ADR 0012 with its *Updates* lines, its new title without "isolated",
  the shared loop in *Decision* with the old option in *Options
  considered*, its Codex part, `turnEnded` for both, and
  `-record-codex`; ADR 0001 *Recorded sessions for the tests*; the
  index line and the codemap of `docs/ARCHITECTURE.md`; the *Checked*
  lines of PDR 0005 and PDR 0018 (load `craft:product` first);
  *Works now* and *Next* of `README.md` (load `craft:readme` first);
  the record command of `apps/magos/AGENTS.md`; the package comment.
- [ ] **Step 2: Run the gate.** `PATH=$HOME/go/bin:$PATH make check`. Expected: PASS.
- [ ] **Step 3: Commit** `docs: describe the Codex adapter of the Servo`.

### Task 10: The walk

- [ ] **Step 1:** Run the core and a Servo from this branch, as
  `apps/magos/AGENTS.md` says, and the Mac app on them. Start a real
  Codex session, with no repository and in a checkout from the list.
  See its steps, answer a question, send during a turn, stop it during
  a command (cancelled) and after a turn (done). Check that no `codex`
  process is left after each stop.
- [ ] **Step 2:** Write what the walk showed in the pull request.
- [ ] **Step 3:** The acceptance in the thread (#11, *Added on
  2026-12-04*) runs in the change of #11 or #15 that merges second:
  when #15 has merged before this pull request, run it in the walk;
  else the pull request says that #15 runs it.
