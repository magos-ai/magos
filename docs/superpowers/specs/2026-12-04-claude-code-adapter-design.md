# The Claude Code adapter of the Servo (#10)

- Date: 2026-12-04
- Issue: #10 Run Claude Code sessions in a granted repository with the
  workspace's plugins, and #13 Give harness sessions the user's login
  environment
- Status: draft

## The start of the feature

**Problem:** The person cannot run a real Claude Code session from
Magos. The Servo has only the scripted harness of the tests, so the
thread of #15 shows no real work, and the goal of M1, from `#N` in a
thread to a merged pull request, cannot start.

**Touches:**

- `apps/magos/internal/servo/sessions.go:114` `runHarness` refuses each
  harness but `script`.
- `apps/magos/internal/servo/script.go:62` `script` is the loop of a
  session: `started`, its steps, a wait for a reply after a question
  and for a send after a turn, and a stop.
- `apps/magos/internal/servo/sessions.go:39` `forward` hands a start, a
  send, a reply or a stop to the session. A send and a reply only wake
  the session (`got`): their text does not reach it.
- `apps/magos/internal/servo/link.go:215` `emit`, and
  `apps/magos/internal/servo/fit.go:27` `fit`, number the events and
  cut the long ones.
- `apps/magos/internal/servo/files.go:34` `logPath`: the harness log of
  a session.
- `packages/protocol/schema.json:27` `Start` has no repository and no
  folder. `Dispatched` (`:41`) has the repository.
- `apps/magos/internal/core/commands.go:237` `forwardOf` makes `Start`
  from `Dispatched`, and drops the repository.
- No MCP server of Magos and no store of plugins exist in the code.

## The product report

The full depth: two readers, Fable and Codex, each with a web search.

**Verdict:** do it another way (Fable) · do it (Codex)

**Why:** 2 of the 11 lines of the done-when of M1 name #10, and #14,
#17, #82, #89 and #90 wait for it. In the owner's 21 Claude Code
sessions on this repository, craft was in 20, other plugins of the
person in 11, MCP servers of the person in 7, and each line that
records a mode says `bypassPermissions` (2,597 lines) (Fable).
Background task notifications started a turn with no message in 15 of
the 21, and the Agent tool ran 199 times in 19 of them (Fable).

**Options:**

1. A thin adapter now, in the cut of M1: a session in a folder that the
   Servo knows, questions, a stop, the session id, an explicit
   permission mode; the acceptance in the thread when #15 lands
   (Fable).
2. The adapter with a repository-free start and a start in a mapped,
   granted checkout, with the workspace's plugin pinned at a commit,
   and one call of a Magos MCP tool (Codex).
3. As the issue was written: the workspace's plugins, Magos's MCP
   server and the granted repository in one change: four features in
   one review (Fable).

**Readers disagree:** the plugins and the MCP tools. Codex: give the
workspace's plugin, pinned at a commit, and prove one call of a Magos
MCP tool. Fable: no plugin store before #38 and no MCP server with no
tool to serve.

**Rests on:** a `claude -p` session with stream-json carries the
person's next step: a tool step, a question with its answer, and a
stop. Cheapest test: one real session through the adapter. A run on
2026-12-04 checked the parts that the readers could not (*Checked*).

**Touches decisions:** PDR 0005 gets a line of M1 for Claude Code, as it
has for Codex. PDR 0009: a session with no repository needs a folder.
PDR 0018: the steps of a sub-agent, and a turn that starts with no
message. ADR 0003: `start` gets a field, and `turnEnded` is not always a
wait for the person.

**Questions:** a lawyer, in Q-1 of `docs/PRODUCT.md` (#32): the page
"Legal and compliance" of Claude Code now speaks of "running Claude
Code in your products" and of the Agent SDK
(https://code.claude.com/docs/en/legal-and-compliance).

**Could not assess:** the hours of work.

## The owner's decisions

On 2026-12-04 the owner decided:

- **The harness is the person's, Magos runs it.** A session runs the
  person's own `claude` on the person's login, but isolated: it gets
  none of the person's plugins, skills, rules, hooks or MCP servers.
  Magos gives it what it needs, so Magos controls the harness in full.
  This was decided in the earlier prototype too.
- **What a session gets comes from the Servo, and Magos picks.** Each
  Servo reports what is on its computer: plugins, skills, MCP servers
  and prompts. Magos picks what each session gets. In M1 the pick is
  what is on in the person's own settings of that harness on that
  computer. When Magos gets a library of its own (#38), the skills of
  the computer stay a source. This is #94, the next work after this
  one.
- **The folder.** A session with no repository starts in a new folder
  of its own, in the data folder of the Servo. A session with a
  repository starts in the person's checkout, from a list "repository
  → folder" in the data folder of the Servo. A repository that is not
  in the list ends the session, with the reason. craft makes its own
  worktree from there.
- **Several repositories at once** come later, with #89: the main one
  where the session starts, and the others beside it, through
  `--add-dir`, each one checked against a grant.
- **The code** goes into the package of the Servo (*Approaches*).
- **What a checkout gives.** A session in a checkout gets what the
  repository gives any agent in it: its `CLAUDE.md` and `AGENTS.md`,
  its skills and its hooks. It does not get the person's auto-memory of
  that checkout: that is a part of the person's own setup, and #94 can
  give it back.
- **How a session ends.** A stop while the session waits for the
  person after a turn ends it as done. A stop during a turn, or while a
  question is open, ends it as cancelled.

The owner did not correct these proposals, made in the same talk:
`bypassPermissions`; a send at any time; the steps of a sub-agent only
in the harness log; `started` again at each turn; the `PATH` of the
login shell, and #13 with this work; recordings with no plugins; two
issues, this one and #94; Magos's MCP server with its first tool.

## Checked

On 2026-12-04, Claude Code 2.1.336, Claude Haiku 5.5, in a new git
folder, on the owner's plan login:

- `--setting-sources project --strict-mcp-config --plugin-dir <dir>`:
  none of the person's 11 plugins, nor the skills of `~/.claude/skills`,
  the rules or the MCP servers, are in the session. The skill of the
  plugin in `<dir>` loads and works, and the plan login works
  (`apiKeySource: none`). The 5 built-in `cc-plugin-*` plugins and the
  built-in skills stay. `--safe-mode` drops the plugin of
  `--plugin-dir` too.
- Under `--permission-mode bypassPermissions`, `AskUserQuestion` stays
  in the tools, and each call comes as a `control_request`
  `can_use_tool`.
- An answer with `annotations: {"<question>": {"notes": "<comment>"}}`
  reaches the model: the tool result reads `"<question>"="<label>"
  notes: <comment>`, and the model did what the note said.
- A user message sent while a turn runs joins that turn: the turn ends
  with one `result`, and its text did what the message asked.
- `control_request` `interrupt` during a Bash call ends the turn with
  the `result` `error_during_execution` and `terminal_reason:
  "aborted_tools"`.
- Each user message starts with a `system` `init` line.
- An image goes in as a content block of a user message,
  `{"type": "image", "source": {"type": "base64", ...}}` (for #90).
- From launchd's `PATH` (`/usr/bin:/bin:/usr/sbin:/sbin`) and an empty
  environment, `/bin/zsh -l -c` finds `claude` (`~/.local/bin`),
  `codex` and `gh`.
- In a folder with a `.claude/settings.json` and `.claude/skills/`,
  under the same flags, the project's `SessionStart` hook runs, its
  skill loads, and a plugin that its `enabledPlugins` turns on loads
  from the person's own install (Fable's probe). The settings of the
  checkout of Magos hold hooks only, no `enabledPlugins`.
- In the owner's checkout of Magos, under the same flags, the person's
  auto-memory of that checkout loads (its `MEMORY.md` was in the
  context). `--settings '{"autoMemoryEnabled":false}'` takes it out, and
  so does `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1`.
- No `CLAUDE.md`, `CLAUDE.local.md` or `.claude/rules` is in a folder
  above the checkout or above the data folder of the Servo, except
  `~/.claude` itself, which the flags keep out.
- In a folder with no git under `~/Library/Application Support`, as
  the folder of a session, under the flags of *The process*: none of
  the person's skills of `~/.claude/skills` loads, only the built-in
  ones and the 5 built-in plugins.
- A background task that ends after its turn starts a new turn by
  itself, with no message: `task_notification`, then a `system`
  `init`, then the turn and its `result`.
- `/exit` is not available in `-p`: it gives the text "/exit isn't
  available in this environment." and the process lives on until its
  stdin closes (Fable's probe). So a session ends only at a stop.

## Intent

The person starts a real Claude Code session from Magos and works with
it as in a terminal: sees its steps, answers its questions, writes to
it while it works, and stops it. The session runs with only what Magos
gives it, in a folder that the Servo chooses.

## Goals

1. `start` of the harness `claude` runs the person's `claude -p` with
   stream-json, isolated, in the folder of the session or the checkout
   of its repository.
2. The text, the tool calls and their results of the main agent become
   events; each end of a turn becomes `turnEnded`, and a turn that
   starts with no message shows the session as working again.
3. Each `AskUserQuestion` becomes a question event for each of its
   questions, with the Recommended mark; the answers go back to Claude
   Code with the full labels and the comment.
4. A send goes to the session at any time. A stop ends the turn, the
   process and the session: as done when the session waits for the
   person after a turn, else as cancelled.
5. Under launchd the Servo finds `claude`, and each session gets the
   `PATH` of the person's login shell. A session that runs `magos`
   does not reach the live core by the default folders (#13).
6. The tests run on recorded sessions, with no `claude` in CI.

## Non-goals

- The extensions of a session, and the person's model, effort and
  language: #94. Until #94 a session has no plugin and runs on the
  defaults of Claude Code.
- Magos's own MCP server: with its first tool.
- A resume after a restart of the Servo or of the computer: #14.
- Several repositories in one session: #89.
- Images in a message: #90.
- A question for a permission (an approval card): `bypassPermissions`
  asks none.
- The steps of a sub-agent in the thread.
- The thread itself, and the harnesses of a Servo in the app: #15, #82.
- A sandbox of a session: #24. With `bypassPermissions` a session can
  do what the person can; the guard of #13 below stops a mistake, not
  a session that wants to reach the core.
- A `claude` that only a shell alias reaches (#13, *Also from earlier
  sessions*).
- The environment of the login shell other than `PATH` (#13 asks for
  the environment): a profile can export `ANTHROPIC_API_KEY`, which
  moves a session from the plan to the API, and I-4 keeps Magos away
  from a login. #13 is corrected to say so.
- The plugins that the settings of a checkout turn on from the person's
  install: 0 in the checkouts of M1; #94 decides them.

## Anti-goals

The work fails, even when it runs, if any of these happens:

- A session loads a plugin, a skill, a hook or an MCP server of the
  person's own setup, or the person's auto-memory. What the repository
  of the session holds, as its `CLAUDE.md`, its skills and its hooks,
  is the repository's, not the person's.
- Claude Code gets an answer with a label that differs from the one
  that it offered, as one with no ` (Recommended)`, or gets the answers
  of one call before each of its questions has a reply.
- A stop of a session, or of the Servo, leaves a `claude` process
  running, or, when Claude Code ends at the interrupt in time, a child
  of its Bash tool. A kill after the wait can leave such a child: Claude
  Code starts each Bash shell in a process group of its own (#24).
- A forward makes the goroutine that reads the core wait.
- A recording in the repository holds a home path, a name of a private
  repository, or an account id.
- A session of the harness `script` behaves otherwise: its tests pass
  with no change.

## Constraints

- I-1, I-2 and I-8 keep their imports. I-4: Magos never reads, stores
  or passes the login of a harness; the Servo reads no file of
  `~/.claude` in this work. I-5: the CLI is the person's own,
  unmodified, on the person's login. I-3: the data folder of the Servo
  gets the folder `sessions` and the file `checkouts`, and still shares
  only the socket with the core.
- Protocol v1: a new field is optional, and an older peer skips it
  (ADR 0003, ADR 0008).
- `forward` runs on the goroutine that reads, and `emit` never waits
  (`sessions.go:39`, `link.go:215`).
- The gate of ADR 0010: golangci-lint at zero issues, `-race`, and a
  check that `go generate` changes no file.
- The test seam of the process start is an interface with a mock from
  moq (the owner, in a comment on #10, and ADR 0011).

## Approaches

- **Files of the Servo package (chosen).** The adapter is
  `internal/servo/claude*.go`, beside the script. `runHarness` picks
  the harness by its name. The session gets one inbox of forwards, with
  their text, which the script reads too. The start of the process is
  an interface, with its mock from moq, and the tests replay
  recordings through it. The parts that Codex (#11) needs too, the
  folder of a session, the start of a process, the reader of lines and
  the login `PATH`, stay out of the `claude*.go` files, so #11 calls
  them. At #11, with two callers, a package of its own is looked at
  again.
- **An interface of a harness now,** with `script` and `claude` as its
  two implementations. Dropped: it rewrites the script with no gain
  today. Codex (#11) is one more name in `runHarness`.
- **A package of its own,** `internal/servo/claude`. Dropped: it needs
  `emit` and the inbox of a session as exported types or callbacks, a
  second API inside the Servo for one caller.


## The design

### The protocol and the core

- `Start` gets `"repository": "string?"` in
  `packages/protocol/schema.json`, and the generated Go and Swift
  types are written again (`packages/protocol/AGENTS.md`).
  `forwardOf` (`commands.go:237`) copies `Dispatched.Repository` into
  it. The core checked the grant at the dispatch (ADR 0009), and the
  name is in lower case (`workspaces.go:151`). `samples.jsonl` gets a
  `start` with a repository.
- No other change of the protocol. A turn that starts with no message
  is `started` again (below): the fold makes the session `working` at
  `started` (`fold.go:81`). `turnEnded` then means "the turn ended",
  not always "the session waits for the person": ADR 0012 says so.

### The folder of a session

- With no repository: `<servo data>/sessions/<session id>/`, made at the
  start, mode 0700. It stays after the session ends: it holds what the
  agent made, and #14 resumes in it. `newServo` makes `sessions` with
  `files` and `logs`, and the test of I-3 (`main_test.go:510`) names
  it.
- With a repository: the file `<servo data>/checkouts`. Each line is
  `<owner>/<name> <absolute path>`, cut at the first space or tab, so
  a path can hold a space; the ends of a line lose their spaces and a
  `\r`; a line that starts with `#` and an empty line are
  skipped. The Servo reads it at each start, so an edit needs no
  restart. The name of a line compares with the name of `start` in
  lower case. The check follows `readID` (`servo.go:93`): an error that
  says what to do.
- The session ends as failed, with a text that says what to do. When
  the file or the line is missing: "this Servo has no checkout of
  owner/name: add the line `owner/name /path/to/checkout` to `<file>`".
  When the path is not absolute or not a folder: "the checkout of
  owner/name in <file> is <path>: give the absolute path of a folder".
- The folder of a session with a repository is not stored: #14 stores
  it, so that a changed line does not move a resumed session.

### The login `PATH` (#13)

- Once, at the first start of a harness process, the Servo runs
  `$SHELL -l -c` with a script that prints `PATH` between two marks,
  with `/bin/zsh` when `SHELL` is empty, and a limit of 10 s. It takes
  the text between the marks, as a profile can print to stdout too,
  drops its empty entries, as a profile that sets `PATH=$PATH:` makes
  one, and keeps it only when each entry left is an absolute path. The
  script runs `/usr/bin/printenv PATH`, so a shell whose `$PATH` is a
  list, as fish, gives the `PATH` that it exports. It then sets
  that `PATH` in its own environment, so the lookup of `claude` and
  each harness process use it. On a failure it logs a `[WARN]` and
  keeps its own `PATH`.
- Once at the first harness, not at the start of the Servo: the Servos
  of the tests start no harness, so they run no login shell.
- A test runs a fake shell that prints a known `PATH` with a line of
  noise before it.
- Only `PATH` comes (*Non-goals*).

### The guard of the live core (#13)

- The Servo sets `MAGOS_SESSION=<session id>` in the environment of
  each harness process.
- `magos serve` and `magos servo` with `MAGOS_SESSION` set take no
  default folder: `--data` must be given, and for the Servo `--core`
  too. Else `magos` stops with an error that says so. So a session in
  the checkout of Magos that runs `magos servo --data <folder>` does
  not connect to the live core as a second Servo, which would make the
  core refuse each dispatch that names no Servo
  (`core/commands.go:166`). ADR 0003 points to #13 for this.
- A test of `main` runs each role with `MAGOS_SESSION` set and no
  folder.

### The process

The command line:

```text
claude -p --input-format stream-json --output-format stream-json --verbose
  --setting-sources project --strict-mcp-config
  --settings {"autoMemoryEnabled":false}
  --permission-mode bypassPermissions
  --permission-prompt-tool stdio --permission-prompts host
  --session-id <session id>
```

- `--session-id` is the id of the Magos session, so #14 resumes it
  with `--resume <id>`, and "open in Terminal" of #14 finds it. Codex
  makes its own id, so #14 adds a field for the id of a harness anyway.
- No `--model`: the default of Claude Code, until #94.
- The environment is the Servo's, with the login `PATH` and
  `MAGOS_SESSION`. The builder removes the variables that Claude Code
  sets for its own children, when the Servo runs inside a Claude Code
  session, as in a recording.
- The first message is the prompt of `start`, as a user message:
  `{"type": "user", "message": {"role": "user", "content": "<prompt>"},
  "parent_tool_use_id": null, "session_id": ""}`.
- Each line of stdout goes into the harness log of the session
  (`files.go:34`) whole, through an `io.TeeReader`. stderr does not:
  the Servo keeps its last lines for the reason of a failure.
- The reader of lines is the Servo's own. The reader of the protocol
  (`protocol/line.go:35`) decodes a message and stops the stream at
  16 MiB, and a line of Claude Code can be longer, as the result of a
  tool that read a big file. The reader takes a line of up to 64 MiB; a
  longer one makes no event, with a `[WARN]`, and the reader goes on at
  the next line.
- The real start needs a narrow exclusion of G204 in
  `apps/magos/.golangci.yml`, with its reason (ADR 0010): today it is
  excluded in the tests only.

### From stdout to events

| A line of stdout | The event |
| --- | --- |
| `system`, `init` | `started{harness: "claude", model}` |
| `assistant`: a `text` block | `text` |
| `assistant`: a `tool_use` block | `toolCall{callId: id, name, arg, input}` |
| `user`: a `tool_result` block | `toolResult{callId: tool_use_id, output, isError}` |
| `control_request`, `can_use_tool`, `AskUserQuestion` | a `question` for each of its questions |
| `control_request`, `can_use_tool`, another tool | none: the Servo allows it with its input |
| `control_cancel_request` of an open call | none (*Questions*) |
| `result` | `turnEnded` |
| a line with `parent_tool_use_id` set | none: a step of a sub-agent |
| any other line | none |

- `started` comes at each `init`, so also at the start of a turn that
  no message started, as after a background task. A session that waits
  shows as working again (*Checked*). A turn cannot start while a question is open:
  the turn waits on that question. A recording of a send while a
  question is open checks it.
- `arg` is the main argument of the tool: `command` for Bash,
  `file_path` for Read, Write, Edit and NotebookEdit, `pattern` for
  Glob and Grep, `url` for WebFetch, `query` for WebSearch,
  `description` for Agent, `skill` for Skill; else empty.
- `input` is the input of the call as JSON text.
- `output` is the content of the result: its text, or its text blocks
  joined with a newline. An image block gives no text: files are #50.
- The `tool_use` and the `tool_result` of `AskUserQuestion` give no
  event: the question events show it, with the `callId` of that call.
  This is what the script gives the thread of #15.
- `thinking` blocks, `rate_limit_event`, `stream_event`, the other
  `system` lines and the `control_response` lines are in the harness
  log only.

### Questions

- Each question of an `AskUserQuestion` call becomes `question{id: a new
  UUIDv7, header, text: question, form: choice, callId: tool_use_id}`.
  The choice: each option with its label, its description and
  `recommended` when its label ends with ` (Recommended)`, which comes
  off the label; `multiple` from `multiSelect`; `freeText: true`, as
  Claude Code takes a free text for each question. A question with no
  options gets the form `text`. The `preview` of an option has no field
  in v1: it stays in the harness log.
- The Servo keeps each open call: its request id, its input, and the
  ids of its questions. A reply to an open question of the session is
  taken; any other reply changes nothing, with a log line, as for the
  script.
- When each question of the call has its reply, the Servo writes one
  `control_response` with `behavior: "allow"` and `updatedInput`: the
  input, with `answers`, and with `annotations` when a reply has a
  comment.
  - The value of `answers` for a question: the full labels of the
    chosen options, with their suffix, joined with `", "`; with no
    option, the text of the reply.
  - With options and a text, the text is the comment:
    `annotations: {"<question>": {"notes": "<text>"}}`.
  - An index out of the options is skipped, with a log line.
- A `control_cancel_request` for an open call drops the call. Its
  questions stay open in the core until the session ends: v1 has no
  event that takes a question back. A later reply to them changes
  nothing, with a log line.

### Sends and stops

- A send goes to stdin as a user message at any time, until the
  session ends. During a turn, Claude Code takes it into that turn. The
  script keeps its rule: a send only after a turn.
- A stop keeps its path: `forward` ends the context of the session with
  the cause `errStopped`, at once. It does not wait for a send or a
  reply in the inbox that is not written yet: the session ends, and
  they go with it.
- At a stop the Servo writes `{"type": "control_request",
  "request_id": "<new id>", "request": {"subtype": "interrupt"}}`,
  closes stdin, and waits for the process to end, at most 10 s; after
  that it kills it. Then `ended`:
  - `done`, when the session waited for the person after a turn: its
    last event was `turnEnded`, and it has no open question;
  - else `cancelled`, with the text "stopped".

  This rule is the adapter's. The script keeps `cancelled` at each
  stop, so its tests pass with no change (`sessions_test.go:238`).
- When the Servo stops, each of its sessions takes the same path, with
  a wait of at most 5 s, and emits nothing, as for the script: the
  session ends with the process, and #14 resumes it.
- When the Servo dies, as at a `kill -9`, stdin of `claude` closes, and
  Claude Code ends at the end of its input (*Checked*).

### How a session ends

- At a stop, as above.
- The process ends with no stop: `ended{failed, "claude ended with code
  <n>: <the last line of stderr>"}`. A `-p` session with an open stdin
  does not end by itself, so code 0 is a failure too.
- `claude` is not found: `ended{failed, "claude is not on the PATH of
  the login shell"}`.

### The session in the Servo

- The `got` signal of `session` becomes an inbox: `forward` puts a
  send or a reply in it, under `s.mu`, and signals; it never waits.
  The harness takes them in order. The script reads the same inbox.
- `session` keeps the ids of its open questions, which `follow` adds
  when a question gets its number. `awaits` takes a reply when its
  question is open; a send when the harness is `claude`, or when the
  script waits after a turn. `follow` also keeps whether the last event
  was `turnEnded`, for the outcome of a stop.

### The test seam

- `starter` starts a process in a folder, with arguments, and gives its stdin, stdout and stderr and a way to wait
  for its end. The real start sets the login `PATH` at its first call
  and builds the environment of the process itself, so that the
  environment holds that `PATH`. It is an unexported field of `servo`, set by `newServo`
  to the start through `os/exec`, so the API of the package does not
  grow (`docs/ARCHITECTURE.md:98`). Its mock comes from moq, through
  `go:generate` and `go tool moq`, which `go.mod` names as a tool.
- The replay tests use the mock: the fake process plays a recording. It
  writes the `in` lines to stdout up to the next `out` line, reads one
  line from stdin, and checks it against that `out` line, as JSON
  values, with the ids that the Servo makes in its place.
- One test runs the real start with a real process: the test binary run
  again as a fake `claude`, as `main_test.go:38` does. It checks the
  stop (the interrupt and the end of stdin reach the process, and it
  ends), the kill after the wait, and the end of a process with a code.

### Recordings

- `apps/magos/internal/servo/testdata/claude/<version>-<case>.jsonl`:
  one line of the stream a line, `in: ` from Claude Code, `out: ` to it,
  as in the samples of #4.
- The cases: a question with options and a comment; one call with two
  questions, one of them `multiSelect`; a send during a Bash call; a
  send while a question is open; a stop during a Bash call; a stop
  after a turn; a turn, then a send; a sub-agent; a background task
  that starts a turn with no message. A failure of the process is a
  case by hand, and its file name says so.
- A test with a flag records them: it runs the real adapter with the
  real `claude`, on Claude Haiku 5.5, in a new folder in the temp
  folder, with no plugin. A scrub replaces the home folder, the temp
  folder and the session id, and keeps each other byte.
- A test in `make check` reads each recording and fails on the home
  folder, a temp folder of the system, or a text in the form of an
  e-mail address.
- The file name holds the version of Claude Code. A new recording comes
  when a release changes a line that the adapter reads, not at each
  release: Claude Code releases about every three days.

## How we know it works

- The tests on the recordings and the test with a real process pass in
  `make check`.
- A walk on the Mac, before the pull request: a real session through
  the core and the Servo shows its steps, a question with its answer,
  a send during a turn, and a stop as cancelled and as done; a session
  with a repository from the list, and one with a repository that is
  not in it; from a session, `codex exec` gets its answer, as craft
  calls it for a review (#13).
- The acceptance in the thread (#10, *Added on 2026-12-04*) runs in the
  change of #10 or of #15 that merges second.

## Declined

- A check that the core sends `repository` in `start` (Codex): the core
  and the Servo are one program, `magos`, from one build, and the app
  registers both from one helper (#12).
- A process group of its own for `claude` (the second reader): when the
  Servo dies, stdin of `claude` closes and it ends; under launchd, the
  job's own group lets launchd end it with the Servo.

## Docs

- `docs/ARCHITECTURE.md`: the Servo runs Claude Code; the codemap of
  `internal/servo`; the folder `sessions` and the file `checkouts` of
  the data folder of the Servo; the guard of `MAGOS_SESSION` under
  *Command output* or a section of its own.
- `README.md`: *Works now*, and *Next*.
- `apps/magos/AGENTS.md`: the command that records, and moq.
- `packages/protocol/samples.jsonl`: a `start` with a repository.
- `docs/pdr/0005-extensions.md`: the line of M1 for Claude Code: an
  isolated session, the repository's own setup in, the person's out,
  and what it gets through #94.
- `docs/pdr/0018-thread.md`: under *Checked*, the steps of a sub-agent,
  a turn with no message, and a stop that ends a session as done.
- ADR 0011 names moq, with its cost: `go generate` of each `make check`
  builds and runs moq, which type-checks the package, and a new Go can
  need a new moq.
- A new ADR 0012, "How the Servo starts a harness session", in two
  parts. The part of every harness: the person's own CLI on the
  person's login, the folder of a session or a listed checkout, the
  login `PATH`, `MAGOS_SESSION`, the stop. The part of Claude Code: the
  flags of isolation, with its limits: the repository's own setup
  loads, only the plan login is checked, and until #94 two sessions of
  one repository share the person's working tree until craft makes a
  worktree. Codex cannot drop the person's plugins (#5, #11), so its
  part comes with #11. It keeps the words of I-4, and records the two
  dropped options of *Approaches* and the meaning of `turnEnded`.
- #13: its text says that a session gets the `PATH` of the login shell,
  and not the rest of its environment, with the reason.

## Left to the builder

- The names of the files, the types and the functions.
- The form of a recording file past its prefixes, and the ids that the
  check of an `out` line replaces.
- Which variables of Claude Code's own environment the process loses.
- The two marks around `PATH`, and the exact text of the log lines.
