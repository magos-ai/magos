# 0022 The agent of a task reaches the core through an MCP server, and a step answers with a message

- Status: accepted
- Date: 2026-12-29

## Context

An agent plans the steps of its task, and Magos runs them (PDR 0006). The
steps share a task and a folder (ADR 0019), but until #41 only a client
could start one. So a review on another harness was a call hidden in the
shell of the agent, and the person did not see it.

A set of skills that leads the work names the subagents and the commands of
its own host. On 2026-12-29 a stub of the tools ran in 6 sessions with such
a set. With a text that only offers the tools, 0 of 3 used them. With a text
that says what to do in place of such a command, 3 of 3 did.

## Options considered

For the answer of a step:

- The step runs on its own, and its last text comes to the agent as a
  message: chosen by the owner on 2026-12-29. Two steps can run at once, the
  person can write to the agent meanwhile, and no limit of a call matters.
- The call waits and gives the text of the step: dropped. Claude Code cuts a
  call with no news after 30 minutes by default, a restart loses the answer,
  and the agent is busy meanwhile.

For the way to the core:

- `magos mcp`, an MCP server on stdio that the harness starts, on the socket
  of the core: chosen. Each tool that Magos gives an agent is to be an MCP
  tool (PDR 0027).
- A command `magos step` in the shell of the agent: dropped. The agent does
  not learn of it by itself, and the next tools (#170, #194) need the server.
- A server inside the Servo, over the control protocol of Claude Code:
  dropped. It works for Claude Code only, and the Servo has no way to send a
  command to the core.
- A second socket, of the Servo, that passes the commands on: dropped for
  now, as one computer is in use. A core on another computer (#21) needs it.

For the server itself:

- `github.com/modelcontextprotocol/go-sdk`: chosen (ADR 0011).
- By hand, on the JSON-RPC that the Servo has: dropped, as the schema of each
  tool and the versions of MCP would be ours to keep.

## Decision

We will give the first session of a task on Claude Code an MCP server that
sends commands to the core, and give it the last text of each step as a
message.

- **The server** is `magos mcp --core <socket> --session <id>`, in
  `internal/servo` (`mcp.go`). The Servo names it in `--mcp-config`, by the
  path of its own program (ADR 0012). Its tools are `harnesses`,
  `start_step`, `message_step` and `name_task`. A step gets no server, so a
  step starts no steps.
- **Its instructions** (`instructions.md`) say when to use the tools. They
  name no kind of step, no order and no skill set (PDR 0027, I-11).
- **`harnesses`** asks the CLI of each harness for its own list (`models.go`),
  so Magos holds no name of a model. The sign-in is the exit code of the
  status command of the CLI, whose output is dropped. The answer of Claude
  Code holds the account of the person too: only the models are read, and
  nothing of the rest is kept, logged or given (I-4). The CLI runs in a new
  temporary folder, and Claude Code gets `--strict-mcp-config`: another user
  can put a `.mcp.json` above that folder, in a `/tmp` that all can write
  (ADR 0015). Magos checks no model
  and no effort: the harness says that one is wrong, and the agent gets that
  as the text or the end of the step.
- **A command** goes on a connection of its own (`mcp_link.go`), after the
  check of the user of the core (ADR 0015). When the link breaks before the
  result, the same command goes again with the same id, for up to 30 s, so
  one call starts one step (ADR 0003).
- **The role `session`** of a connection takes `dispatch`, `send` and
  `nameTask` only. The core checks at each command that the session is the
  first one of its task, has not ended and has no cancel. The task of a
  dispatch is always its own, a send goes only to a step of it, and a paused
  task takes neither.
- **The message of a step.** The core makes it where it stores the event that
  ends a turn, fails the session or loses it (`steps.go`), and stores both in
  one transaction: no stop of the core loses the message or makes it twice.
  It is a `sent` entry of the agent that names the step, and it goes the way
  of each message. It holds the last text of that turn, cut at 256 KiB, as an
  entry that is too long would make the core refuse the end of the turn.
  There is none while a question of the step is open, for a step that the
  person ends, and for an agent that ended or finishes.
- **In a pause** such a message wakes nothing and waits for the way on
  (ADR 0019).

## Consequences

Good:

- A step is a session as each other one: its talk, its log, its pause and its
  resume need nothing new.
- The next tool of an agent is one more tool of this server.

Bad:

- The agent must know that the answer comes later, and only the instructions
  say it.
- A turn can end while its harness still has work in the background. Then the
  message holds a text that is not the last one, and a second message follows.
- A restart of the Servo in the middle of a call cuts the agent, which calls
  again: that starts a second step, and nothing guards it. The same holds for
  a core that is away for the 30 s, and the error of the call says that this can be.
- The role guards against a mistake, not against an attack: a session runs as
  the person with no sandbox, and can open the socket as an app too (#24).
- An agent on Codex gets no tools: the app starts each task on Claude Code
  (#82).
- When Claude Code does not start the server, the task goes on with no steps,
  and only the log says so.
- On another computer than the core, the server has no socket. Then the Servo
  gives its own as `--core` and passes the commands on; the session sees no
  difference (#21).

## Invariants

None. I-1, I-2, I-3, I-4, I-10 and I-11 hold: `magos mcp` knows the core only
through the protocol and its socket.

## Confirmation

`TestStepsThroughMCP` in `apps/magos` runs the core, the Servo and `magos mcp`
as processes, with a stop of the core in the middle of a call. In
`internal/core`, `steps_test.go`. In `internal/servo`, `mcp_test.go`,
`models_test.go` and `steps_test.go`. The case file
`hand-steps-and-name.json`, which both folds pass. The checks of I-1, I-2,
I-10 and I-11.
