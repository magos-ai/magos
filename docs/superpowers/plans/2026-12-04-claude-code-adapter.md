# The Claude Code adapter of the Servo: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `start` of the harness `claude` runs the person's own `claude -p`, isolated, in the folder of the session or a listed checkout, and turns its stream into the events of the protocol, with questions, sends at any time and stops.

**Architecture:** New files in the package `internal/servo`, beside the script. The session gets an inbox of forwards. The start of a process is the interface `starter`, with a mock from moq. Recorded sessions drive the replay tests, and a fake `claude`, the test binary run again, drives the tests of a real process.

**Tech Stack:** Go 1.27.4 (stdlib `uuid`, `encoding/json/v2`, `os/exec`), testify, moq v0.8.1 as a `go tool`, golangci-lint.

**Spec:** `docs/superpowers/specs/2026-12-04-claude-code-adapter-design.md`

## Global Constraints

- The commands run from the root of the worktree. Put `$HOME/go/bin` first on `PATH` for golangci-lint: `PATH=$HOME/go/bin:$PATH make check-magos`.
- I-1, I-2 and I-8 keep their imports: `internal/servo` imports no package of the core.
- I-4: Magos never reads, stores or passes the login of a harness; the Servo reads no file of `~/.claude` in this work.
- I-5: the CLI is the person's own, unmodified, on the person's login.
- Protocol v1: a new field is optional, and an older peer skips it (ADR 0003, ADR 0008).
- `forward` runs on the goroutine that reads, and `emit` never waits (`sessions.go:39`, `link.go:215`).
- The gate of ADR 0010: golangci-lint at zero issues, `-race`, and a check that `go generate` changes no file. A false finding leaves through its narrowest exclusion in `apps/magos/.golangci.yml`, with its reason in a comment, never through `//nolint`.
- The log is the standard `log`, with `[INFO]`, `[WARN]` or `[ERROR]` first in the text.
- A comment of a helper says what it does; a reason that concerns its callers goes at the callers.
- A recording in the repository holds no home path, no name of a private repository, and no account id.
- A session of the harness `script` behaves as before: its tests pass with no change.
- Commit messages: `type(scope): sentence`, at most 5 bullets, no `Co-Authored-By:`.

## Review Focus

1. A login shell that prints to stdout, or that is fish, where `"$PATH"` is a list: the script runs `/usr/bin/printenv PATH` between two marks, so each shell gives the exported `PATH` (Task 4).
2. A login `PATH` with an empty entry, as `PATH=$PATH:`: empty entries are dropped, and the rest must be absolute (Task 4).
3. A `checkouts` file written on another system: CRLF ends, a name in another case, a path with a space (Task 3).
4. A send or a reply after `claude` ended by itself: it changes nothing, with a log line, and nothing writes to a closed stdin (Task 6).
5. A reply to a question whose call Claude Code took back with `control_cancel_request`: it changes nothing, with a log line (Task 5).

---

### Task 1: `Start` carries the repository

**Files:**
- Modify: `packages/protocol/schema.json:27`
- Generated: `apps/magos/internal/protocol/protocol.go`, the Swift types of `packages/protocol` (by `go generate`)
- Modify: `packages/protocol/samples.jsonl` (one new line)
- Modify: `apps/magos/internal/core/commands.go:241`
- Test: `apps/magos/internal/core/workspaces_test.go:270`, `:303`

**Interfaces:**
- Produces: `protocol.Start{..., Repository *string}` (`json:"repository,omitzero"`).

- [ ] **Step 1: Add the field.** In `schema.json`, `"Start"` gets `"repository": "string?"` as its last field. Run `go -C apps/magos generate ./...`. Add to `samples.jsonl` a line `{"t":"start",...,"harness":"claude","prompt":"Fix the build.","repository":"magos-ai/magos"}` with an `id` and a `session` that no other line uses.

- [ ] **Step 2: Write the failing tests.** In `TestDispatchScope` (`workspaces_test.go:186`), compute the lowered repository before line 270, and expect it in the start:

```go
same(t, sv.next(), protocol.Start{ID: d.ID, Session: *r.Session, Harness: "script", Prompt: "[]", Repository: wantRepo})
```

where `wantRepo` is `nil` with no repository, and else `new(strings.ToLower(*d.Repository))`. In `TestDispatchAfterTheGrant` (`:303`), expect `Repository: &repo`.

- [ ] **Step 3: Run them.** `go -C apps/magos test -count=1 -run 'TestDispatch' ./internal/core`. Expected: FAIL, the start has no `repository`.

- [ ] **Step 4: Copy the field.** In `forwardOf`, `protocol.Start{..., Repository: b.Repository}`.

- [ ] **Step 5: Run the module's tests.** `go -C apps/magos test -race -count=1 ./...`. Expected: PASS, with the tests of `samples.jsonl`.

- [ ] **Step 6: Commit.** `feat(protocol): give the Servo the repository of a start`

---

### Task 2: The session gets an inbox

A move that the tests of the script prove unchanged.

**Files:**
- Modify: `apps/magos/internal/servo/sessions.go`, `apps/magos/internal/servo/script.go:103-109`

**Interfaces:**
- Produces, in `sessions.go`:

```go
type session struct {
	ended   bool
	anytime bool               // takes a send at any time: the harness claude
	idle    bool               // the last event, past each Taken, is a TurnEnded
	open    map[uuid.UUID]bool // the ids of the open questions
	inbox   []protocol.Message // the sends and replies that the harness has not taken
	got     chan struct{}      // gets a signal when inbox gets a message; holds one
	stop    context.CancelCauseFunc
}

// take gives the messages of the inbox of ses, in order, and empties it.
func (s *servo) take(ses *session) []protocol.Message

// waitsForPerson reports whether ses waits for the person after a turn:
// idle, with no open question.
func (s *servo) waitsForPerson(ses *session) bool
```

- `waits` goes. `follow`: a `Taken` changes nothing; an `Ended` sets `ended`, clears `idle` and `open`; a `TurnEnded` sets `idle`; a `Question` adds its id to `open` and clears `idle`; any other body clears `idle`.
- `awaits(m)`: false when `ended`; a `Send` when `anytime || idle`; a `Reply` when `open[r.Question]`.
- In `forward`, a message that the session awaits joins `inbox`; a `Send` clears `idle`, a `Reply` takes its question out of `open`; then a signal on `got` with `select`/`default`, so `forward` never waits.
- At a `Start`, `forward` makes `open` and sets `anytime: m.Harness == "claude"`.
- The script, after `<-ses.got`, calls `s.take(ses)` and drops what it gives.

- [ ] **Step 1: Make the change** above.
- [ ] **Step 2: Run the tests.** `go -C apps/magos test -race -count=1 ./internal/servo`. Expected: PASS, with no change of a test.
- [ ] **Step 3: Commit.** `refactor(servo): give each session an inbox of its sends and replies`

---

### Task 3: The folder of a session

**Files:**
- Create: `apps/magos/internal/servo/folder.go`
- Modify: `apps/magos/internal/servo/servo.go:79` (`newServo` makes `sessions` too)
- Modify: `apps/magos/main_test.go:510` (`holdsOnly` names `"sessions"`)
- Test: `apps/magos/internal/servo/folder_test.go`

**Interfaces:**
- Produces:

```go
// sessionDir gives the folder of the session sid. With no repository it is
// <Dir>/sessions/<sid>, made with the mode 0700; else it is the checkout of
// the repository in the file <Dir>/checkouts.
func (s *servo) sessionDir(sid uuid.UUID, repository *string) (string, error)

// checkout gives the folder of repository in the file path, whose lines are
// "owner/name /absolute/path". A line that starts with # and an empty line
// are skipped.
func checkout(path, repository string) (string, error)
```

- A line: trim `\r` and spaces at its ends, cut at the first space or tab, trim the path. The name of a line goes through `strings.ToLower` and compares with `repository` as it is: the core lowered it.

- [ ] **Step 1: Write the failing tests** in `folder_test.go`:
  - `TestSessionDirOfItsOwn`: `sessionDir(sid, nil)` gives `filepath.Join(s.cfg.Dir, "sessions", sid.String())`, a folder with the mode `0o700`; an empty repository gives the same.
  - `TestCheckout`, one file for each row, with `dir := filepath.Join(t.TempDir(), "My Code", "magos")` made first:

| The file | `repository` | Want |
| --- | --- | --- |
| `"# mine\r\n\r\nMagos-AI/Magos " + dir + "\r\n"` | `magos-ai/magos` | `dir` |
| `"a/b /x\n"` | `magos-ai/magos` | the error "this Servo has no checkout of magos-ai/magos: add the line \`magos-ai/magos /path/to/checkout\` to \`" + path + "\`" |
| no file | `magos-ai/magos` | the same error |
| `"magos-ai/magos rel/x\n"` | `magos-ai/magos` | the error "the checkout of magos-ai/magos in " + path + " is rel/x: give the absolute path of a folder" |
| `"magos-ai/magos " + file + "\n"`, `file` a file | `magos-ai/magos` | the same error, with `file` |

- [ ] **Step 2: Run them.** `go -C apps/magos test -count=1 -run 'TestSessionDir|TestCheckout' ./internal/servo`. Expected: FAIL, undefined `sessionDir`.
- [ ] **Step 3: Write `folder.go`**, and make `sessions` in `newServo`.
- [ ] **Step 4: Run the module's tests.** `go -C apps/magos test -race -count=1 ./...`. Expected: PASS, with `TestTwoProcesses`.
- [ ] **Step 5: Commit.** `feat(servo): give each session a folder of its own or a listed checkout`

---

### Task 4: The start of a harness process

**Files:**
- Create: `apps/magos/internal/servo/process.go`
- Generated: `apps/magos/internal/servo/starter_moq_test.go`
- Modify: `apps/magos/go.mod`, `apps/magos/go.sum` (`go -C apps/magos get -tool github.com/matryer/moq@latest`)
- Modify: `apps/magos/.golangci.yml` (G204 for `process.go` only)
- Modify: `apps/magos/internal/servo/servo.go` (the fields `start` and `stopWait`)
- Test: `apps/magos/internal/servo/process_test.go`

**Interfaces:**
- Produces:

```go
// harnessProc is a started harness process. wait returns after stdout ends,
// with an error that has ExitCode() for a code other than 0.
type harnessProc struct {
	stdin  io.WriteCloser
	stdout io.Reader
	stderr io.Reader
	wait   func() error
	kill   func() error
}

//go:generate go tool moq -out starter_moq_test.go . starter

// starter starts the process bin of a harness session in dir.
type starter interface {
	start(bin, dir string, args []string, sid uuid.UUID) (harnessProc, error)
}

// execStarter starts a process through os/exec. At its first start it sets
// PATH of this process to the PATH of the login shell.
type execStarter struct {
	shell string
	once  sync.Once
}

// loginPath gives the PATH that the login shell exports, within loginWait.
func loginPath(ctx context.Context, shell string) (string, error)

// harnessEnv gives base without CLAUDECODE, each CLAUDE_* and MAGOS_SESSION,
// and with MAGOS_SESSION=sid.
func harnessEnv(base []string, sid uuid.UUID) []string

// readLines reads r a line at a time and gives each line, with no \n, to
// each, as a new slice that each can keep. A line longer than limit is
// skipped, with a [WARN] line that names what. It returns nil at io.EOF.
func readLines(r io.Reader, limit int, what string, each func(line []byte)) error

const (
	loginWait = 10 * time.Second
	maxLine   = 64 << 20
	pathMark  = "__MAGOS_PATH__"
)
```

- The script of `loginPath`: `/usr/bin/printf __MAGOS_PATH__; /usr/bin/printenv PATH; /usr/bin/printf __MAGOS_PATH__`, run as `shell -l -c <script>`, with no stdin and `cmd.WaitDelay` of 1 s. It takes the text between the two marks, trims the space at its ends, drops empty entries, and fails when an entry is not absolute or none is left.
- `execStarter.start`: at the first call, `loginPath`; on success `os.Setenv("PATH", path)`, on a failure a `[WARN]` line and no change. Then `exec.LookPath(bin)`; its error wraps `exec.ErrNotFound`. Then `exec.Command`, `Dir`, `Env: harnessEnv(os.Environ(), sid)`, three pipes, `Start`. `wait` is `cmd.Wait`, `kill` is `cmd.Process.Kill`.
- `newServo` sets `start: &execStarter{shell: cmp.Or(os.Getenv("SHELL"), "/bin/zsh")}` and `stopWait: 10 * time.Second`.
- `.golangci.yml`: an exclusion of `^G204:` with `path: internal/servo/process\.go$`, and the reason: the Servo starts the CLI of a harness and the login shell of the person, by their names.
- `startServo` and `connected` in the tests take `sets ...func(*servo)`, each called after `newServo` and before `run`, so a test can set `start` and `stopWait`.

- [ ] **Step 1: Write the failing tests** in `process_test.go`. A helper writes a fake shell, `#!/bin/sh` with a body, into `t.TempDir()`, mode 0700.
  - `TestLoginPath`, one fake shell for each row:

| The body of the fake shell | Want |
| --- | --- |
| `echo profile noise; printf '__MAGOS_PATH__/usr/bin:/opt/x bin/bin\n__MAGOS_PATH__'` | `/usr/bin:/opt/x bin/bin` |
| `printf '__MAGOS_PATH__/usr/bin::/bin:__MAGOS_PATH__'` | `/usr/bin:/bin` |
| `printf '__MAGOS_PATH__/usr/bin:bin__MAGOS_PATH__'` | an error |
| `printf 'no marks'` | an error |
| `sleep 30`, with a ctx of 200 ms | an error, within 5 s |

  - `TestHarnessEnv`: from `{"PATH=/a", "CLAUDECODE=1", "CLAUDE_CODE_SESSION_ID=x", "MAGOS_SESSION=old", "HOME=/h"}` it gives `{"PATH=/a", "HOME=/h", "MAGOS_SESSION=" + sid.String()}`.
  - `TestReadLines`: from `"ab\n" + strings.Repeat("x", 20) + "\ncd"` with `limit` 8, `each` gets `ab` and `cd`, and the log has one `[WARN]` line for 20 bytes.
- [ ] **Step 2: Run them.** `go -C apps/magos test -count=1 -run 'TestLoginPath|TestHarnessEnv|TestReadLines' ./internal/servo`. Expected: FAIL, undefined.
- [ ] **Step 3: Write `process.go`,** add moq as a tool, run `go -C apps/magos generate ./...`, and add the lint exclusion.
- [ ] **Step 4: Run the check.** `PATH=$HOME/go/bin:$PATH make check-magos`. Expected: PASS, and `go generate` changes no file.
- [ ] **Step 5: Commit.** `feat(servo): start a harness process on the PATH of the login shell`

---

### Task 5: From a line of Claude Code to events and back

Pure functions, with no process.

**Files:**
- Create: `apps/magos/internal/servo/claude_lines.go`
- Test: `apps/magos/internal/servo/claude_lines_test.go`

**Interfaces:**
- Produces:

```go
// claudeLine is the part of a line of stdout of Claude Code that the adapter reads.
type claudeLine struct {
	Type            string  `json:"type"`
	Subtype         string  `json:"subtype"`
	Model           string  `json:"model"`
	ParentToolUseID *string `json:"parent_tool_use_id"`
	Message         struct {
		Content jsontext.Value `json:"content"`
	} `json:"message"`
	RequestID string `json:"request_id"`
	Request   struct {
		Subtype   string         `json:"subtype"`
		ToolName  string         `json:"tool_name"`
		Input     jsontext.Value `json:"input"`
		ToolUseID string         `json:"tool_use_id"`
	} `json:"request"`
}

// claudeEvents turns lines into events. asks holds the ids of the
// AskUserQuestion calls: their tool_use and tool_result give no event.
type claudeEvents struct{ asks map[string]bool }

// events gives the events of l, by the table of the spec.
func (c *claudeEvents) events(l claudeLine) []protocol.EventBody

// toolArg gives the main argument of a call of the tool name.
func toolArg(name string, input jsontext.Value) string

// askCall is an open AskUserQuestion call.
type askCall struct {
	requestID string
	input     map[string]jsontext.Value
	questions []askQuestion
	ids       []uuid.UUID
	replies   map[uuid.UUID]protocol.Reply
}

// newAskCall reads a can_use_tool request of AskUserQuestion, and gives the
// call and its questions, in order.
func newAskCall(l claudeLine) (*askCall, []protocol.Question, error)

// answer keeps r, a reply to a question of c, and reports whether each
// question of c has its reply.
func (c *askCall) answer(r protocol.Reply) bool

// response gives the control_response line that answers c.
func (c *askCall) response() ([]byte, error)

func userLine(text string) ([]byte, error)
func allowLine(requestID string, input jsontext.Value) ([]byte, error)
func errorLine(requestID, why string) ([]byte, error)
func interruptLine() ([]byte, error)
```

- The lines that the adapter writes, each with no `\n`:
  - user: `{"type":"user","message":{"role":"user","content":<text>},"parent_tool_use_id":null,"session_id":""}`
  - allow: `{"type":"control_response","response":{"subtype":"success","request_id":<id>,"response":{"behavior":"allow","updatedInput":<input>}}}`
  - error: `{"type":"control_response","response":{"subtype":"error","request_id":<id>,"error":<why>}}`
  - interrupt: `{"type":"control_request","request_id":<a new UUIDv7>,"request":{"subtype":"interrupt"}}`
- `toolArg`: `command` for Bash, `file_path` for Read, Write, Edit and NotebookEdit, `pattern` for Glob and Grep, `url` for WebFetch, `query` for WebSearch, `description` for Agent, `skill` for Skill; else `""`.

- [ ] **Step 1: Write the failing tests** in `claude_lines_test.go`.
  - `TestClaudeEvents`, a table of one line and its events:
    - `{"type":"system","subtype":"init","model":"claude-haiku-5-5"}` gives `Started{Harness: "claude", Model: "claude-haiku-5-5"}`.
    - an `assistant` line with a `text` block "Hi." and a `tool_use` block `{"id":"t1","name":"Bash","input":{"command":"ls -la"}}` gives `AgentText{Text: "Hi."}` and `ToolCall{CallID: "t1", Name: "Bash", Arg: "ls -la", Input: `{"command":"ls -la"}`}`.
    - a `user` line with a `tool_result` `{"tool_use_id":"t1","content":"a.txt","is_error":true}` gives `ToolResult{CallID: "t1", Output: "a.txt", IsError: true}`; with `content` `[{"type":"text","text":"a"},{"type":"image"},{"type":"text","text":"b"}]` the output is `"a\nb"`.
    - the same `assistant` line with `"parent_tool_use_id":"t0"` gives none.
    - a `tool_use` of `AskUserQuestion` with the id `q1` gives none, and then a `tool_result` of `q1` gives none.
    - `{"type":"result","subtype":"success"}` gives `TurnEnded{}`; `rate_limit_event` and `{"type":"system","subtype":"task_started"}` give none.
  - `TestToolArg`: each name above with its key, and `Task` with `{"command":"x"}` gives `""`.
  - `TestAskCall`: the request of a call `q1` with two questions:
    1. `{"question":"Greeting?","header":"Greet","options":[{"label":"hello (Recommended)","description":"Warm."},{"label":"hi","description":""}],"multiSelect":false}`
    2. `{"question":"Which?","header":"Pick","options":[{"label":"a","description":""},{"label":"b","description":""}],"multiSelect":true}`

    The first question event: `Question{Header: "Greet", Text: "Greeting?", Form: Choice{Options: []Option{{Label: "hello", Description: "Warm.", Recommended: true}, {Label: "hi"}}, FreeText: true}, CallID: new("q1")}`, with a new id. The second has `Multiple: true`. `answer` of the first, `Options: []int64{0}, Text: new("twice")`, reports false; of the second, `Options: []int64{0, 1, 7}`, reports true, and logs the index 7 as skipped. `response()` equals, as JSON values:

```json
{"type":"control_response","response":{"subtype":"success","request_id":"r1","response":{"behavior":"allow","updatedInput":{
  "questions":[...the two questions as they came...],
  "answers":{"Greeting?":"hello (Recommended)","Which?":"a, b"},
  "annotations":{"Greeting?":{"notes":"twice"}}}}}}
```

  - `TestAskCallTextOnly`: a question with no options gives the form `FreeText{}`, and the reply text is its answer, with no `annotations`.
  - `TestAskCallForeignReply`: a reply to a question that is not of the call reports false and keeps nothing.
  - `TestControlLines`: `userLine("Hi.")`, `allowLine("r1", {"command":"ls"})`, `errorLine("r1", "no")` equal the shapes above; `interruptLine()` has a `request_id` that parses as a UUID.
- [ ] **Step 2: Run them.** `go -C apps/magos test -count=1 -run 'TestClaudeEvents|TestToolArg|TestAskCall|TestControlLines' ./internal/servo`. Expected: FAIL, undefined.
- [ ] **Step 3: Write `claude_lines.go`.** Decode with `encoding/json/v2`. ` (Recommended)` comes off the label of the event only; `answers` keeps the label as it came.
- [ ] **Step 4: Run them.** Expected: PASS.
- [ ] **Step 5: Commit.** `feat(servo): read the stream of Claude Code and write its answers`

---

### Task 6: The adapter runs a session

**Files:**
- Create: `apps/magos/internal/servo/claude.go`
- Modify: `apps/magos/internal/servo/sessions.go:114-125` (`runHarness`)
- Create: `apps/magos/internal/servo/fake_claude_test.go` (`TestMain` and the fake `claude`)
- Test: `apps/magos/internal/servo/claude_test.go`

**Interfaces:**
- Consumes: `take`, `waitsForPerson` (Task 2); `sessionDir` (Task 3); `starter`, `readLines`, `maxLine`, `stopWait` (Task 4); everything of Task 5.
- Produces:

```go
// claudeArgs are the arguments of each Claude Code session, before --session-id.
var claudeArgs = []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
	"--setting-sources", "project", "--strict-mcp-config", "--settings", `{"autoMemoryEnabled":false}`,
	"--permission-mode", "bypassPermissions", "--permission-prompt-tool", "stdio", "--permission-prompts", "host"}

// quitWait is the longest wait for a process to end when the Servo stops.
const quitWait = 5 * time.Second

// claude runs the Claude Code session of m until it ends.
func (s *servo) claude(ctx context.Context, sid uuid.UUID, ses *session, m protocol.Start)
```

- `runHarness`: `claude` for the harness `claude`; the script for `script` when `cfg.Script`; else the failure of today.
- The flow of `claude`, in order:
  1. `sessionDir`; an error ends the session as failed with its text.
  2. The harness log opens as the script opens it.
  3. `s.start.start("claude", dir, append(claudeArgs, "--session-id", sid.String()), sid)`. An error that wraps `exec.ErrNotFound` ends it as failed with "claude is not on the PATH of the login shell"; another, with "start claude: " and the error.
  4. The first line is `userLine(m.Prompt)`.
  5. A goroutine reads stdout through `io.TeeReader` into the harness log with `readLines(..., maxLine, ...)` and passes each line on a channel, which it closes at the end. A second goroutine keeps the last line of stderr that is not empty.
  6. One loop selects on the channel of lines, on `ses.got` and on `ctx.Done()`. Only the loop writes to stdin, each line with its `\n`.
     - A line that is not JSON makes a `[WARN]` line. A `can_use_tool` of `AskUserQuestion` makes a call and emits its questions. A `can_use_tool` of another tool gets `allowLine` with its input. A `control_request` of another subtype gets `errorLine` with "Magos does not handle <subtype>". A `control_cancel_request` drops its call. Each other line emits its `events`.
     - A message of `take`: a send writes `userLine`. A reply goes to the call that holds its question, and when `answer` reports true, the loop writes `response()` and drops the call; a reply that no call holds makes an `[INFO]` line "changes nothing".
     - An `emit` that reports false ends the process as at a stop of the Servo, and the loop returns.
  7. At `ctx.Done()`: `done := s.waitsForPerson(ses)`, read under `s.mu`, before anything else. Write `interruptLine()`, close stdin, and drain the channel of lines until it closes. When the wait passes first, call `kill`. The wait is `stopWait` at a stop of the session, and `min(stopWait, quitWait)` when the Servo stops. Then the end of the stderr goroutine, and `wait`. A stop of the session emits `Ended{done}` when `done`, else `Ended{cancelled, "stopped"}`; a stop of the Servo emits nothing.
  8. The channel closes with no stop: wait for the stderr goroutine to end, then `wait` (`os/exec` closes the pipes at `Wait`), then `Ended{failed, "claude ended with code <n>: <the last line of stderr>"}`, with no `: ` and no text when stderr was empty.
- The fake `claude`: `TestMain` runs it when `MAGOS_FAKE_CLAUDE` is set, with that value as its mode. In each mode it first writes `fake.json` into its folder: its args, its folder, `MAGOS_SESSION`, whether `CLAUDECODE` is set, and its pid.
  - `chat` reads stdin a line at a time and appends each line to `stdin.txt`. A user line gets `{"type":"system","subtype":"init","model":"fake"}`, then an `assistant` text "echo: <content>" and a `result`. When the content holds "slow", the user line gets the `init` and a `tool_use` of Bash with the id `slow`, and no `result`. An `interrupt` gets `{"type":"result","subtype":"error_during_execution"}`. At EOF it appends the line `EOF` to `stdin.txt` and exits with 0.
  - `deaf` reads nothing and sleeps for an hour.
  - `exit3` writes "first\nboom\n" to stderr and exits with 3.
- A test helper `fakeClaude(t, mode) func(*servo)` makes a folder with a link `claude` to `os.Args[0]` and a fake shell that prints that folder and `/usr/bin:/bin` between the marks. It calls `t.Setenv("MAGOS_FAKE_CLAUDE", mode)` and `t.Setenv("PATH", os.Getenv("PATH"))`, so the change of PATH ends with the test. It gives a setter of `s.start`.

- [ ] **Step 1: Write the failing tests** in `claude_test.go`. Each test that starts a process checks that the pid of `fake.json` is gone at its end: `syscall.Kill(pid, 0)` gives `ESRCH`.
  - `TestClaudeStartsIsolated` (`chat`, with `t.Setenv("CLAUDECODE", "1")`): the start with the prompt "Hello." gives `Taken`, `Started{claude, fake}`, `AgentText{"echo: Hello."}` and `TurnEnded`. In `fake.json`: the args are `append(claudeArgs, "--session-id", sid)`; the folder, through `filepath.EvalSymlinks`, is `<Dir>/sessions/<sid>`; `MAGOS_SESSION` is `sid`; and `CLAUDECODE` is not set.
  - `TestClaudeTakesASendAtAnyTime` (`chat`): "slow" gives `ToolCall{CallID: "slow"}`. A send "Hello." then gives its `Taken`, `Started`, `AgentText{"echo: Hello."}` and `TurnEnded`.
  - `TestClaudeStopAfterATurnIsDone` (`chat`): "Hello." up to `TurnEnded`, then a stop gives its `Taken` and `Ended{done}`, and the last line of `stdin.txt` is `EOF`.
  - `TestClaudeStopDuringATurnCancels` (`chat`): "slow" up to `ToolCall`, then a stop gives `Ended{cancelled, "stopped"}`. The last two lines of `stdin.txt` are a `control_request` with the subtype `interrupt`, then `EOF`: the end of stdin reached the process, so no kill ended it.
  - `TestClaudeKilledAfterTheWait` (`deaf`, `stopWait` 300 ms): a stop gives `Ended{cancelled, "stopped"}`.
  - `TestClaudeEndsWithACode` (`exit3`): `Ended{failed, "claude ended with code 3: boom"}`. A send after it is taken, and the log has the line "changes nothing" for it.
  - `TestClaudeNotFound`: the fake shell prints an empty folder. Want `Ended{failed, "claude is not on the PATH of the login shell"}`.
  - `TestClaudeNoCheckout`: a start with the repository `a/b` and no file `checkouts`. Want `Ended{failed}` with the text of Task 3.
  - `TestServoStopEndsClaude` (`chat`): "Hello." up to `TurnEnded`, then the `stop` of `startServo`. The pid is gone.
- [ ] **Step 2: Run them.** `go -C apps/magos test -count=1 -run 'TestClaude|TestServoStopEndsClaude' ./internal/servo`. Expected: FAIL, undefined `claude`.
- [ ] **Step 3: Write `claude.go`** and change `runHarness`.
- [ ] **Step 4: Run the check.** `PATH=$HOME/go/bin:$PATH make check-magos`. Expected: PASS, with each test of the script.
- [ ] **Step 5: Commit.** `feat(servo): run Claude Code sessions, isolated, with questions, sends and stops`

---

### Task 7: Recorded sessions

**Files:**
- Create: `apps/magos/internal/servo/claude_cases_test.go`
- Create: `apps/magos/internal/servo/testdata/claude/<version>-<case>.jsonl`, one file for each case, written by the record mode, and `<version>-exit-by-hand.jsonl`, written by hand

**Interfaces:**
- Consumes: the `starter` mock `starterMock` (Task 4); `claude` (Task 6).
- Produces: a recording format. Each line has one prefix: `in: ` for a line from Claude Code; `out: ` for a line to it; `err: ` for a line of stderr; `exit: <code>` for the last line of a case by hand; `event: ` for the JSON of an event body that the Servo emitted, `Taken` left out, and a question with the id `uuid.Nil()`.

- The cases, each a `claudeCase{name, prompt string; drive func(*driver)}`. The driver reads the events of its session, keeps each body except `Taken`, and has `until(kind string) protocol.EventBody`, `send(text)`, `reply(q, options, text)` and `stop()`:

| name | prompt (to Claude Haiku 5.5) | drive |
| --- | --- | --- |
| `question` | Use AskUserQuestion once: which greeting do I prefer, the options hello and hi, with hello marked "(Recommended)" at the end of its label. Then say my answer and follow my note. | until `question`, reply `[0]` with "say it twice", until `turnEnded`, stop |
| `two-questions` | Use AskUserQuestion once with two questions: my colour (red, blue), and my fruits (apple, pear, plum) as a multiSelect. Then repeat my answers. | until `question` twice, reply `[1]`, reply `[0, 2]`, until `turnEnded`, stop |
| `send-during-bash` | Run `sleep 3` with the Bash tool, then say done. | until `toolCall`, send "Also end your reply with the word banana.", until `turnEnded`, stop |
| `send-during-question` | Use AskUserQuestion once: tea or coffee. Then say my answer. | until `question`, send "Hello.", reply `[0]`, until `turnEnded`, stop |
| `stop-during-bash` | Run `sleep 30` with the Bash tool, then say done. | until `toolCall`, stop |
| `turn-then-send` | Say hi in one word. | until `turnEnded`, send "Now say bye in one word.", until `turnEnded`, stop |
| `sub-agent` | Use the Agent tool: a sub-agent runs `echo hi` and tells you its output. Then tell me that output. | until `turnEnded`, stop |
| `background` | Start `ping -c 4 127.0.0.1` with the Bash tool with run_in_background set to true, end your turn at once with the word started, and when it finishes, say its packet loss. | until `turnEnded` twice, stop |
| `exit-by-hand` | (by hand: an `init` line, `err: boom`, `exit: 1`) | until `ended` |

- **Replay** (`TestClaudeCases`): for each case, it finds exactly one file in `testdata/claude` whose name, after its first `-`, is `<name>.jsonl`: the version holds no `-`, and a glob `*-question.jsonl` would also match `send-during-question`. A `starterMock` gives a fake process that plays the file in order. It writes each `in:` line to stdout, and each `err:` line to stderr. At each `out:` line it reads one line of stdin and compares the two as JSON values, with the `request_id` of a `control_request` taken as equal. At the end it reads stdin to EOF, closes stdout, and `wait` gives the code of `exit:`, or nil. The case runs its `drive`, and the bodies that it kept equal the `event:` lines of the file, in order. The mock also checks that `bin` is `claude` and that the args are `claudeArgs` with `--session-id`.
- **Record** (`-record-claude`, a flag of the package): the same cases with `execStarter`, wrapped so that each line of stdout, stdin and stderr goes into the file with its prefix, and with `--model haiku` added to the args. The record mode sets nothing from the environment of a Claude Code session: `harnessEnv` drops it. The file name takes the version of `claude --version`, its first field. Before the write, a scrub replaces the home folder with `~`, the temp folder of the test (after `filepath.EvalSymlinks` too) with `<tmp>`, and the session id with `00000000-0000-7000-8000-000000000000`. It keeps each other byte.
- **The check** (`TestRecordingsHoldNoPrivateText`): no file in `testdata/claude` holds `/Users/`, `/home/`, `/var/folders/` or `/private/var/`, a match of `[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+\.[A-Za-z.]+`, or a JSON key that holds `account`, `organization`, `email` or `user_id`. `/tmp/` is not checked: it is shared, and a path there, as the messaging socket of Claude Code, names no person.

- [ ] **Step 1: Write `claude_cases_test.go`** with the replay, the record mode, the check and the case by hand. Copy the first line of the case by hand from a recording, the `init` line, after its scrub.
- [ ] **Step 2: Record.** `go -C apps/magos test -count=1 -timeout 20m -run TestClaudeCases ./internal/servo -record-claude`. Expected: 8 files in `testdata/claude`. On this Mac, `claude` is the owner's own, and the run uses the owner's plan.
- [ ] **Step 3: Read each recording.**
  - Each question has the mark Recommended where the prompt asked for it.
  - The `out:` answer keeps the label `hello (Recommended)`.
  - The case `send-during-question` shows whether an `init` came while the question was open. If an `init` came, write it down for the summary: the fold makes such a session `working`.
  - `background` has two `turnEnded` events.
  - No text names a private repository, and no field holds an id of the person's account: read the keys of each kind of line once.
- [ ] **Step 4: Run the replay and the check.** `go -C apps/magos test -race -count=1 -run 'TestClaudeCases|TestRecordings' ./internal/servo`. Expected: PASS.
- [ ] **Step 5: Commit.** `test(servo): replay recorded Claude Code sessions`

---

### Task 8: A session never reaches the live core

**Files:**
- Modify: `apps/magos/main.go` (`run`, after the parse of the flags)
- Test: `apps/magos/main_test.go`

**Interfaces:**
- With `MAGOS_SESSION` set, `magos serve` with no `--data` stops with exit code 2. So does `magos servo` with no `--data` or no `--core`. The text: `"magos <command>" runs inside a Magos session, so it takes no default folder.` and, on the next line, `Give --data <folder>.` for the core, or `Give --data <folder> and --core <socket>.` for the Servo.

- [ ] **Step 1: Write the failing test** `TestSessionTakesNoDefaultFolder`:
  - With `MAGOS_SESSION=s1`, `startRole(t, env, "serve")`, `startRole(t, env, "servo")` and `startRole(t, env, "servo", "--data", d)` exit with 2, and their text is as above.
  - `startRole(t, env, "serve", "--data", d)` prints "The core runs." first.
- [ ] **Step 2: Run it.** `go -C apps/magos test -count=1 -run TestSessionTakesNoDefaultFolder .`. Expected: FAIL.
- [ ] **Step 3: Add the check** to `run`, before `defaults`.
- [ ] **Step 4: Run it.** Expected: PASS.
- [ ] **Step 5: Commit.** `feat: keep a Magos session off the default folders of the live core`

---

### Task 9: The docs

**Files:**
- Modify: `docs/ARCHITECTURE.md`. The Servo runs Claude Code. The codemap of `internal/servo` gets its new files. The data folder of the Servo gets `sessions` and `checkouts`. The guard of `MAGOS_SESSION` is a bullet of its own in *Cross-cutting concerns*, beside *Command output*.
- Modify: `README.md`: *Works now* gets Claude Code sessions, and *Next* loses them.
- Modify: `apps/magos/AGENTS.md`: the command that records, its cost (the owner's plan, about 8 sessions on Haiku), and moq (`go generate` writes the mock).
- Modify: `docs/pdr/0005-extensions.md`, the line of M1 for Claude Code. A session is isolated: the repository's own setup loads, and the person's does not. #94 gives a session what Magos picks.
- Modify: `docs/pdr/0018-thread.md`, under *Checked*: the steps of a sub-agent stay out of the thread, a turn can start with no message, and a stop after a turn ends a session as done.
- Modify: `docs/adr/0011-the-libraries-of-the-go-program.md`. moq joins, with its cost: `go generate` of each `make check` builds and runs moq. moq type-checks the package, and a new Go can need a new moq. Follow *A changed ADR* of `craft:architecture`.
- Create: `docs/adr/0012-how-the-servo-starts-a-harness-session.md`, by the template of `craft:architecture`, with the contents that the spec gives under *Docs*.

- [ ] **Step 1: Write the docs.**
- [ ] **Step 2: Check the docs** against the branch. Send one subagent with the diff of the branch: it returns each false passage of the docs as `file:line`. Fix each one.
- [ ] **Step 3: Commit.** `docs: describe the Claude Code sessions of the Servo, and record ADR 0012`

---

### Task 10: The whole check

- [ ] **Step 1:** `PATH=$HOME/go/bin:$PATH make check`. Expected: PASS. It runs the check of each project: the Go module, the Swift package with the new field, and the theme.
- [ ] **Step 2:** `git status --short`. Expected: nothing.
- [ ] **Step 3: The walk** of *How we know it works*, on this Mac, before the pull request.
  - Run the core and the Servo of this worktree, each with a folder in `/tmp`, by the commands of `apps/magos/AGENTS.md`.
  - Speak to the socket of the core with `nc -U`, with the lines of `packages/protocol/samples.jsonl` as models: an app `hello`, then `addWorkspace`, `addProject`, `addGrant` and `dispatch`.
  - Walk a session with no repository: its steps, a question with its answer, a send during a turn, a stop during a turn (cancelled), and a stop after a turn (done).
  - Walk a session with a repository from `checkouts`, and one with a repository that is not in it.
  - From a session, ask for a `codex exec` call, as craft makes for a review, and check that it gets its answer (#13).
  - Check `ps` after each stop: no `claude` of the walk is left, and after the stop during `sleep 30`, no `sleep` of it.
- [ ] **Step 4: The acceptance in the thread** (#10, *Added on 2026-12-04*). `gh pr list --repo magos-ai/magos --state merged --search "15 in:body"` shows whether #15 has merged. When it has, run the acceptance in the app before the pull request. When it has not, the pull request says that the change of #15 runs it.
