# The Codex adapter of the Servo (#11)

- Date: 2026-12-17
- Issue: #11 Run Codex sessions through app-server
- Status: draft

## The start of the feature

**Problem:** The person cannot run a Codex session from Magos. The
Servo refuses every harness but `claude` and the `script` of the tests,
so the first done-when line of M1 ("a Claude Code or Codex session")
cannot be met, and #14 and #41 wait.

**Touches:**

- `apps/magos/internal/servo/sessions.go:155` `runHarness` picks
  `claude` or `script`.
- `apps/magos/internal/servo/claude.go:54` `claude` is the loop of a
  Claude Code session: the process, the harness log, the last line of
  stderr, the writer of stdin, the inbox of sends and replies, the stop
  with its wait and its kill.
- `apps/magos/internal/servo/claude_lines.go` turns the lines of Claude
  Code into events, and the replies into its answers.
- `apps/magos/internal/servo/process.go:57` starts a harness process
  with the login `PATH`; `readLines` and `harnessEnv` are there too.
- `apps/magos/internal/servo/folder.go:16` gives the folder of a
  session.
- `apps/magos/internal/servo/sessions.go:139` `awaits` takes a send at
  any time for `claude` only.
- `apps/magos/internal/servo/claude_cases_test.go` replays the recorded
  sessions of Claude Code through the mock of `starter`.

## The product report

The full depth: two readers, Fable and Codex, each with a web search.

**Verdict:** do it another way (Fable and Codex)

**Why:**

- Codex serves the direction: the first done-when line of M1 names it,
  #14 and #41 wait for it, and `docs/PRODUCT.md` lists "No lock to one
  vendor". PDR 0004 keeps a way out if `claude -p` leaves the plan:
  Anthropic announced that change and then paused it (Fable).
- The gain today is small. `~/.codex/history.jsonl` holds 92 Codex
  sessions in 2026-07, 2 in 2026-10, 0 in 2026-11 and 1 in 2026-12;
  `~/.claude/projects` holds 2,123 Claude Code sessions of the last 45
  days (Fable).
- The Claude Code adapter (#97) was 3,765 added lines in 49 files
  (Fable).
- The issue asked for more than the Claude Code adapter gives: the
  workspace's skills, Magos's MCP tools, four kinds of approvals,
  images, and the acceptance in the thread of #15, which is open (both).
- `app-server` is the first step of the ladder that holds: `codex exec
  --json` has no server requests, the SDK is TypeScript, and `codex
  mcp-server` was removed in 0.154.0 (Fable).

**Options:**

1. (recommended) The scope of the Claude Code adapter: the start, the
   steps, the text, the end of a turn, a send, a stop, a question with
   its answer, the check of `hooks/list`, Codex's memories off. Skills
   and MCP tools wait for #94, images for #90, the acceptance in the
   thread moves to the change of #11 or #15 that merges second.
2. The issue as written: option 1, plus approvals as cards, skills, MCP
   tools and images. It closes only after #15.
3. Defer until #15 and #89, and run M1 on Claude Code alone: M1 loses
   "or Codex", and #14 and #41 wait.

**Rests on:** the question path of the research in #4 works on 0.178.0.
Checked on 2026-12-17: it does not; *Checked* gives the path that
works.

**Readers disagree:** Fable: take #14 and #17 off the block of #11, so
they go ahead on Claude Code. Codex: keep the block, and keep the run
in the real thread as the acceptance.

**Touches decisions:** PDR 0005, the line of M1 for Codex:
`disabledPluginIds` of `turn/start` exists on 0.178.0, but the response
of `thread/start` says it "does not yet filter plugin capabilities", so
its revisit condition has not come. ADR 0012: its Codex part comes with
this work. PDR 0018: the steps of a sub-agent stay in the harness log;
Codex runs each sub-agent in a thread of its own.

**Questions:** a lawyer, in Q-1 of `docs/PRODUCT.md` (#32): do the
terms of OpenAI cover an app that drives the person's own Codex CLI on
the person's ChatGPT login, and what may Magos send as
`clientInfo.name`? It blocks a release for other people, not M1.

**Could not assess:** the hours of work.

## The owner's decisions

On 2026-12-17 the owner decided:

- **The scope** is option 1 of the report.
- **One sentence of Magos in each Codex session.** `developerInstructions`
  of `thread/start` tell Codex to end its turn after a question, and to
  take the answer as the next user message (*Checked*).
- **The shape of the code:** the loop of a harness process leaves
  `claude.go` for a file of its own, and Claude Code and Codex are two
  implementations of a small interface (*Approaches*).

These are the builder's calls, by the scope of the Claude Code adapter.
The owner can correct them in the review of this design:

- **No approvals.** A session runs with `approvalPolicy: "never"` and
  `sandbox: "danger-full-access"`, as Claude Code runs with
  `bypassPermissions` (ADR 0012).
- **The person's own Codex setup loads as it is:** craft (PDR 0005),
  and also the person's other plugins, skills, hooks, MCP servers and
  `~/.codex/AGENTS.md`. Only Codex's memories are off. Which parts a
  session gets is #94's.
- **One `codex app-server` process for each session,** as in the spike
  of #3: a crash takes one session, and #94 can give two workspaces
  different skills. One process cost about 200 MiB in #3.
- **The id of the Codex thread** stays in the harness log, in the
  response of `thread/start`. #14 gives it a field.
- **The trust of a checkout.** `thread/start` with a `cwd` in a git
  repository marks it as trusted in the person's `~/.codex/config.toml`.
  The Servo sends no `cwd`, and a session in a checkout wrote nothing
  there (*Checked*). When a release of Codex writes it, the Servo lets
  it: the person listed the checkout in `checkouts`, and the session
  runs with full access anyway. ADR 0012 says so.

## Checked

On 2026-12-17, Codex CLI 0.178.0, on the owner's ChatGPT login, in new
folders in the temp folder, with `gpt-6-luna` at low effort and with the
default model at low effort:

- `codex app-server` takes `initialize`, the notification `initialized`,
  then `thread/start` with an absolute `cwd`, `approvalPolicy: "never"`
  and `sandbox: "danger-full-access"`. The response gives the id of the
  thread and the `model`.
- `--disable memories` wins over a key that turns memories on: with
  `-c features.memories=true --disable memories`, `config/read` gives
  `features.memories: false`, from the layer `sessionFlags`, which is
  above `config.toml`. `-c` is "Deprecated" in the help of 0.178.0, and
  `--enable` and `--disable` are the flags for features.
- `hooks/list` with the `threadId` gives each hook with `enabled` and
  `trustStatus`: one of `managed`, `untrusted`, `trusted` and
  `modified`. craft 2.14.0 of the person's install was there, trusted.
- **Questions.** In default mode the model asks with the tool
  `request_user_input_async`, with no flag too:
  `--enable default_mode_request_user_input` changes nothing that the
  adapter reads. No `item/tool/requestUserInput` came. The question is
  an `item/completed` of an `agentMessage` with `delivery: "async"`,
  `questions: [{"title": ..., "options": ["hello (Recommended)", "hi"]}]`,
  and a `text` that repeats them. Its `id` starts with `call_`.
- **The turn goes on after a question.** With no instruction, the
  default model slept twice for 60 s (`sleep` items) and ended its turn
  with "I'm waiting for your greeting choice"; `gpt-6-luna` answered
  "hi" by itself at once. With one sentence in `developerInstructions`,
  the default model ended its turn 3 s after the question, and
  `gpt-6-luna` 1 s after it.
- **An answer is a user message.** `turn/start` with
  "Which greeting do you prefer?: hi\nNote: say it twice." gave
  "hi hi".
- **A message during a turn.** `turn/start` while a turn ran
  `sleep 8` added its text to that turn: its response gave the id of
  the active turn, no second `turn/started` came, and the one
  `turn/completed` came after a reply that obeyed both messages. The
  schema names the error `activeTurnNotSteerable` for a turn that takes
  no input. `turn/steer` with no active turn gives "no active turn to
  steer".
- **The kinds of a sub-agent.** With the person's config, which sets
  the deprecated `features.multi_agent`, a sub-agent came as
  `subAgentActivity` items. The schema also has `collabAgentToolCall`
  items (`spawnAgent`, `wait`, `sendInput` and others), and
  `multi_agent_v2` is off by default; which kind comes depends on the
  person's config and model.
- **A stop.** `turn/interrupt` during `sleep 30` gave its response and
  `turn/completed` with `status: "interrupted"` 30 ms later. The
  `commandExecution` item got no `item/completed`.
- **The end of the process.** `codex app-server` ended with code 0,
  0.05 s to 0.2 s after its stdin closed.
- **A sub-agent** (`spawn_agent`, multi-agent v2): the parent thread got
  an `item/completed` of a `subAgentActivity` with `kind: "started"` and
  the `agentThreadId`, and ended its turn 7.5 s after the start. The
  child thread ran on to 31 s: its `thread/status/changed`,
  `turn/started` (with the parent's turn as `rootTurnId`), its items
  and its `turn/completed` came on the same connection, with its own
  `threadId`. Then the parent thread got a `subAgentActivity` with
  `kind: "completed"`, after the child's `thread/status/changed` to
  `idle` and its `turn/completed`. The parent started no new turn in the
  next 60 s. The kinds of a `subAgentActivity` in the schema are
  `started`, `interacted`, `interrupted` and `completed`.
- **The trust of a folder.** `thread/start` in a folder that is a git
  repository wrote `[projects."<folder>"] trust_level = "trusted"` into
  the person's `~/.codex/config.toml`; in a folder with no git it wrote
  nothing.
- **The folder of a thread.** `thread/start` with no `cwd` gives the
  thread the folder of the process. In the walk of the branch, two
  sessions in a git checkout, with no `cwd`, wrote no trust into the
  person's `~/.codex/config.toml`.
- **The model of a recording.** `codex app-server -c
  'model="gpt-6-luna"' -c 'model_reasoning_effort="low"'` gives a
  thread on `gpt-6-luna` at low effort. `-c` is "Deprecated" in the
  help, but it works on 0.178.0.
- **The lines that a recording must not keep:** `initialize` gives the
  path of `CODEX_HOME`; `remoteControl/status/changed` gives the host
  name and the installation id; `account/updated` and
  `account/rateLimits/updated` give the plan; `hooks/list` gives the
  commands and the paths of the person's own hooks;
  `mcpServer/startupStatus/updated` gives the names of the person's MCP
  servers; `thread/start` gives the path of the rollout file.

## Intent

The person starts a real Codex session from Magos and works with it as
with a Claude Code session: sees its steps, answers its questions,
writes to it while it works, and stops it. The session runs on the
person's own Codex, with craft, in the folder that the Servo chooses.

## Goals

1. `start` of the harness `codex` runs the person's `codex app-server`
   in the folder of the session or the checkout of its repository, with
   Codex's memories off and no approvals.
2. Before the first turn, the Servo checks with `hooks/list` that each
   enabled hook is trusted, and else ends the session with what to do.
3. The text and the steps of the main thread become events; each end
   of a turn becomes `turnEnded`, held while a sub-agent thread works.
4. Each question of Codex becomes a question event; the answers go back
   to Codex as one user message.
5. A send goes to the session at any time. A stop ends the turn, the
   process and the session, as for Claude Code.
6. The tests run on recorded sessions, with no `codex` in CI.

## Non-goals

- The workspace's skills and Magos's MCP tools: #94, and Magos's first
  MCP tool.
- Which of the person's plugins, skills, hooks and MCP servers a session
  gets: #94.
- Approvals as cards, and any other server request of Codex.
- Images in a message: #90.
- A resume after a restart: #14, with a field for the id of the thread.
- The harness and the model of a task in the app: #89, #82, #101.
- The steps and the questions of a sub-agent in the thread.
- The variables that Codex sets for its own children: no recording runs
  inside a Codex session.

## Anti-goals

The work fails, even when it runs, if any of these happens:

- The thread says that a session is done, or waits for the person after
  a turn, while a sub-agent of it still works. A question of the main
  thread shows at once: the session does wait for its answer.
- Codex gets an answer before each question of its message has a
  reply, or an answer with a label other than the one it offered.
- A session starts its first turn while an enabled hook of it is not
  trusted.
- A stop of a session, or of the Servo, leaves a `codex` process
  running.
- A forward makes the goroutine that reads the core wait.
- A recording in the repository holds a home path, a host name, an
  installation id, a field of an account, or a command of the person's
  own hooks.
- A Claude Code or `script` session behaves otherwise: their tests pass
  with no change, apart from the move of the loop.

## Constraints

- I-1, I-2 and I-8 keep their imports. I-4: Magos never reads, stores
  or passes the login of a harness; the Servo reads no file of
  `~/.codex`. I-5: the CLI is the person's own, unmodified, on the
  person's login.
- No change of the protocol: the events of v1 hold what Codex gives.
- `forward` runs on the goroutine that reads, and `emit` never waits.
- The gate of ADR 0010: golangci-lint at zero issues, `-race`, and a
  check that `go generate` changes no file.
- The test seam stays `starter` with its mock from moq (ADR 0011).

## Approaches

- **A shared loop, with Claude Code and Codex as two implementations
  (chosen).** The loop of `claude.go:54` (the start, the harness log,
  stderr, the writer of stdin, the select on stdout, the inbox and the
  context, and the end with its wait and kill) moves to a file of its
  own, as a commit with no change of behaviour, before the adapter. It
  calls a small interface for the parts that differ: the first lines,
  a line of stdout, the messages of the inbox, and the lines that
  interrupt a turn. Cost: one file and one interface with two
  implementations. ADR 0012 dropped an interface with `script` and
  `claude` as its two implementations, as it rewrites the script with no
  gain, and wrote "Codex (#11) is one more name in `runHarness`". This
  interface is narrower: the script stays out of it, as it runs no
  process. The next harness (#22) adds a third implementation, not a
  third copy of the stop rules of ADR 0012.
- **A copy of the loop in the Codex files.** Dropped: the stop rules of
  ADR 0012 (about 145 lines, `claude.go:54-136` and `:211-273`) would
  live in two places, `dupl` of the gate would likely refuse the copy
  (`apps/magos/.golangci.yml`), and #22 would make a third.
- **A package of its own, `internal/servo/codex`.** Dropped: the Servo
  is one package (`docs/ARCHITECTURE.md`, *Modules*), and the Codex
  files share the loop, `askCall` and `readLines` with the Claude files.

## The design

### The shared loop

- The loop takes the implementation, which gives its binary and its
  arguments, and the whole `protocol.Start` (#14 resumes from it). It
  keeps what `claude.go` does now: each line of stdout goes whole into
  the harness log; the last line of stderr is the reason of a failure;
  stdin has a writer goroutine and a queue of `inLines`; a stop or the
  stop of the Servo interrupts the turn, closes stdin, reads stdout to
  its end, kills the process after the wait, and waits for it.
- The outcome of a stop stays the same for both: done when the session
  waits for the person after a turn, else cancelled.
- A line of stdout can give lines to write, as `line` does today, and
  can end the session: the implementation emits `failed(why)` and
  reports false, as `line` reports false today when an event did not
  fit. The comment of the interface says so.
- Each text of the loop that says "claude" takes the name of the
  binary: "codex ended with code 3: boom", "codex is not on the PATH of
  the login shell".
- `session.anytime` is true for each harness but `script`, and
  `runHarness` picks the implementation by the name of the harness.
- The JSON-RPC of Codex (the request ids, the requests that wait for a
  response, and the error reply to a request of Codex) is a small type
  of its own, apart from the Codex method names, so a third harness on
  JSON-RPC can take it. `net/rpc/jsonrpc` of the standard library is
  JSON-RPC 1.0 (`go doc net/rpc/jsonrpc`), and `protocol.Reader` reads
  the control protocol only, so neither fits.

### The process

The command line:

```text
codex app-server --disable memories
```

- No `--model`: the person's default, until #94 and #101.
- The environment is the Servo's, with the login `PATH` and
  `MAGOS_SESSION`, as for Claude Code (`harnessEnv`). No `CODEX_*`
  variable leaves it: `CODEX_HOME` points at the person's login. Under
  launchd only `PATH` comes from the login shell, so a `CODEX_HOME` of
  the person's profile does not reach the Servo there (ADR 0012).

### The start of a thread

The Servo writes JSON-RPC 2.0 with no `jsonrpc` field, as
`codex app-server` does, one message a line. Its request ids are the
integers 1, 2, 3 and on, in the order of its writes, so a replay sees
the same lines.

1. `initialize` with `clientInfo: {"name": "magos", "title": "Magos",
   "version": <the version of magos, or "dev">}`, then, after its
   response, the notification `initialized`.
2. `thread/start` with no `cwd`: the thread takes the folder of the
   process, which the Servo sets (*Checked*), so a relative `--data`
   gives no relative `cwd`, and no line differs between two runs. With
   `approvalPolicy: "never"`, `sandbox: "danger-full-access"` and
   `developerInstructions`: "When you ask the person a question with
   request_user_input_async, end your turn right after it: do not sleep
   or wait, and do not answer for the person. Their answer comes as the
   next user message." The response gives the id of the thread and its
   `model`.
3. `hooks/list` with the `threadId`. Each hook with `enabled: true` and
   a `trustStatus` other than `trusted` or `managed` stops the session:
   `ended{failed, "these hooks of Codex are not trusted: <their source
   paths>: run codex, open /hooks and trust them, then start the
   session again"}`. The `errors` of an entry go to the log as
   `[WARN]`.
4. `turn/start` with the prompt of `start` as one text input.

A response with an `error` to step 1, 2 or 3 ends the session as failed,
with its message. A send or a reply that comes before step 4 waits for
it, in order.

### From the lines of Codex to events

Only the lines of the main thread give events. A line whose `threadId`
is another thread gives none: a step of a sub-agent stays in the
harness log, as for Claude Code.

| A line of Codex | The event |
| --- | --- |
| `turn/started` | `started{harness: "codex", model}` |
| `item/completed` of an `agentMessage` with `questions` | a `question` for each of its questions (*Questions*) |
| `item/completed` of any other `agentMessage` | `text` |
| `item/started` of a step | `toolCall{callId: the item id, name, arg, input: the item as JSON}` |
| `item/completed` of a step | `toolResult{callId: the item id, output, isError}` |
| `turn/completed` | `turnEnded`, held while a sub-agent thread works (*Sub-agents*) |
| any other line | none |

- `started` comes at each `turn/started`, so a turn that starts with no
  message shows the session as working again, as for Claude Code.
- An empty `agentMessage` gives no `text`.
- The steps, with their name and `arg`:

  | Item | `name` | `arg` | `output` | `isError` |
  | --- | --- | --- | --- | --- |
  | `commandExecution` | `Shell` | the command of its one `commandActions` entry, else `command` | `aggregatedOutput` | `status` is not `completed`, or `exitCode` is not 0 |
  | `fileChange` | `Edit` | the path of its first change | empty | `status` is not `completed` |
  | `mcpToolCall` | `<server>/<tool>` | empty | the text of its `result`, or the message of its `error` | `status` is `failed`, or an `error` |
  | `webSearch` | `WebSearch` | `query` | empty | false |
  | `collabAgentToolCall` | `Agent` | `tool` | empty | `status` is `failed` |
  | `subAgentActivity`, `kind: "started"` | `Agent` | `agentPath` | | |

  The first `subAgentActivity` with `kind: "completed"` or
  `"interrupted"` of a sub-agent gives the `toolResult` of its `Agent`
  step, with an empty `output`, and `isError` for `interrupted`.
  `agentThreadId` is the `callId` of both. `kind: "interacted"`, and a
  later `completed` of the same sub-agent, give none.
- `reasoning`, `plan`, `sleep`, `userMessage`, `hookPrompt`,
  `contextCompaction` and the other kinds stay in the harness log.
- A turn that ends with `status: "failed"` gives a `text` with the
  message of its `error` first, so the person sees why: as a limit of
  the plan that ran out.

### Questions

The rules that do not depend on the harness are in `askCall` of
`claude_lines.go` now: the cut of ` (Recommended)` into the mark of a
choice, the wait for a reply to each question of a call, the full
labels joined with `", "`, and a text beside options as a note. They
move out of the Claude part, and both harnesses use them. Only the form
of the answer differs: an `updatedInput` for Claude Code, a user message
for Codex.

- Each question of an async `agentMessage` becomes
  `question{id: a new UUIDv7, header: "", text: title, form, callId: the
  item id}`. With options, the form is a choice: each label as an
  option, with ` (Recommended)` cut off and set as its mark; `multiple:
  false`; `freeText: true`. With no options, the form is `text`.
- The message gives no `text` event: the questions show it.
- The Servo keeps each open message with the ids of its questions. A
  reply to an open question is taken; any other reply changes nothing,
  with a log line, as for Claude Code.
- When each question of the message has its reply, the Servo writes one
  user message. For each question, in order, one line
  `<title>: <answer>`, where the answer is the full labels of the chosen
  options, as Codex offered them, joined with `", "`, or with no option
  the text of the reply. With options and a text, the next line is
  `Note: <text>`. An index out of the options is skipped, with a log
  line.
- The user message goes as a send does (*Sends*).
- Codex takes no question back: it has no line as `control_cancel_request`
  of Claude Code. An open question stays open until its reply or the
  end of the session, as a question of Claude Code after its cancel. A
  late reply still goes to Codex as a message, and a stop while a
  question is open ends the session as cancelled.

### Sends

- A send, and the message of the answers, go as `turn/start`, in a
  turn or between turns: in a turn, Codex adds the message to the
  active turn (*Checked*). The Servo sends no `turn/steer`.
- A `turn/start` that gets an error, also the first one, gives a `text`
  "Codex refused the message: <its message>". When no turn of the main
  thread is active and no `turnEnded` is held (*Sub-agents*), a
  `turnEnded` follows: the session stays, and waits for the person. A
  turn is active from its `turn/started` to its `turn/completed`.

### Sub-agents

- The Servo keeps two sets, as a sub-agent comes in one of two kinds
  (*Checked*):
  - the other threads that are active: a thread joins at a
    `thread/status/changed` to `active`, and leaves at a change to any
    other status or at its `thread/closed`. This set sees each sub-agent whose status comes on
    the connection, of either kind, and a sub-agent of a sub-agent;
  - the sub-agents of `subAgentActivity` items of the main thread: one
    joins at `kind: "started"`, and leaves at
    `"completed"` or `"interrupted"`, by its `agentThreadId`. The child
    goes idle before its `completed` comes (*Checked*), so this set
    keeps the end of the turn after the `toolResult` of its `Agent`
    step.
- A `turn/completed` of the main thread while a set is not empty is
  held. Right after the line that empties the last set, the held
  `turnEnded` goes out. A `turn/started` of the main thread drops a
  held one.
- A sub-agent that never gets its `completed` or `interrupted` keeps
  the session working until a stop: the thread does not say done while
  a child may still work.

### Server requests

Codex sends none of the approvals under `approvalPolicy: "never"`. Each
request of Codex that still comes, as an elicitation of an MCP server of
the person, gets a JSON-RPC error "Magos does not handle <method>", as
Claude Code gets one for a request that the adapter does not handle.

### Stops

- At a stop, with an active turn, the Servo writes `turn/interrupt`
  with the thread and the turn. Then the shared loop closes stdin and
  waits, as for Claude Code.
- A held `turnEnded` has not gone out, so a stop while it is held ends
  the session as cancelled: a child still works.

### How a session ends

- At a stop, as above.
- The process ends with no stop: `ended{failed, "codex ended with code
  <n>: <the last line of stderr>"}`.
- An error at the start of a thread, or a hook that is not trusted:
  `ended{failed, ...}`, as above.

### The test seam and the recordings

- The replay of `claude_cases_test.go` takes, for each harness, its
  folder, its cases, its start, its arguments, its rule for an `out`
  line, its version command, the arguments of the model of a recording,
  and the variable of its fake, so Codex replays the same way, from
  `apps/magos/internal/servo/testdata/codex/<version>-<case>.jsonl`.
- `-record-codex` records them with the real `codex`, on `gpt-6-luna`
  at low effort, in a new folder in the temp folder.
- An `out` line equals its recording as JSON. The Servo's request ids
  come in order and `thread/start` has no `cwd`, so no part of a line
  differs between two runs.
- The recorder adds `-c model="gpt-6-luna" -c
  model_reasoning_effort="low"` to the arguments, as it adds
  `--model haiku` for Claude Code, so the replay checks the arguments of
  the adapter alone.
- The recorder keeps the responses to the Servo's requests, the
  requests of Codex, `turn/started`, `turn/completed`,
  `thread/status/changed`, and the `item/started` and `item/completed`
  of the kinds that give events
  (*From the lines of Codex to events*); the rest stays out of the
  recording, as the items of the person's hooks. The
  response of `hooks/list` keeps only `enabled`, `trustStatus` and a
  scrubbed `sourcePath` of each hook. The scrub replaces the home
  folder, the temp folder and the session id, as for Claude Code.
- `TestRecordingsHoldNoPrivateText` reads both folders, and also fails
  on a host name, an installation id, `codexHome` and the account
  fields of Codex.
- The cases, each a recording, on `gpt-6-luna`, which ends its turn
  after a question with the sentence of Magos (*Checked*): a question
  with options, the Recommended mark and a note; one message with two questions; a send
  during a command; a stop during a command; a turn, then a send, then
  a stop after the turn (done); a sub-agent that ends after its parent's
  turn. By hand: the process ends with a code; a hook that is not
  trusted; a `turn/start` that gets an error, in a turn and between
  turns; a sub-agent as `collabAgentToolCall` items.
- One test runs the real start, with the test binary as a fake `codex`,
  as `fake_claude_test.go` does: the command line, the folder, the
  environment, and the end of the process at a stop.

## How we know it works

- The tests on the recordings and the test with a fake process pass in
  `make check`.
- A walk on the Mac, before the pull request: a real Codex session
  through the core and the Servo shows its steps, a question with its
  answer, a send during a turn, and a stop as cancelled and as done; a
  session in a checkout from the list.
- The acceptance in the thread (#11, *Added on 2026-12-04*) runs in the
  change of #11 or of #15 that merges second.

## Docs

- `docs/ARCHITECTURE.md`: the Servo runs Codex; the codemap of
  `internal/servo` gets the shared loop and the Codex files.
- ADR 0012, as *A changed ADR* of `craft:architecture` says, with an
  *Updates* section:
  - the title loses "isolated": a Claude Code session is isolated, a
    Codex session loads the person's setup (PDR 0005), and the index
    line in `docs/ARCHITECTURE.md` changes with it;
  - the shared loop replaces "Codex (#11) is one more name in
    `runHarness`", with the dropped option in *Options considered*;
  - its Codex part: the command line, no approvals, the person's setup,
    the `hooks/list` check, the sentence of Magos, the trust that Codex
    writes for a checkout, and that the harness log holds what Codex
    prints: the plan, the host name, the installation id, the commands
    of the person's hooks and the names of their MCP servers;
  - `turnEnded` for Codex: held while a sub-agent works, so a stop after
    it ends the session as done; for Claude Code a background task can
    still work after it;
  - `-record-codex` as a second test that starts a real model, and that
    its recorder keeps only the lines that the adapter reads.
- `docs/pdr/0005-extensions.md`: under *Checked*, the `hooks/list`
  check, and that `disabledPluginIds` does not filter yet.
- `docs/pdr/0018-thread.md`: under *Checked*, the questions of Codex as
  messages and their answer as the next message, and the held end of a
  turn.
- `README.md`: *Works now* and *Next*.
- `apps/magos/AGENTS.md`: the command that records the Codex sessions.
- ADR 0001, *Decision*, *Recorded sessions for the tests*: a recording
  of Codex also keeps only the lines that the adapter reads, and the
  test of private text also fails on a host name, an installation id
  and the account fields of Codex.
- The package comment of `internal/servo`, and the comment of
  `anytime`, name Codex too.

## Left to the builder

- The names of the files, the types, the functions and the interface.
- The exact text of `developerInstructions` and of the log lines, within
  what *The start of a thread* says.
- The version in `clientInfo`.
- The model of the recordings, if `-c` stops working in a later
  release of Codex: the recorder adds `model` and `config` to the
  `thread/start` line on its way to Codex, and keeps the line of the
  adapter in the recording.
