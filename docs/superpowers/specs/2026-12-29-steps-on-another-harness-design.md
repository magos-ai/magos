# Steps of a task on another harness (#41)

**Problem:** the owner wants a cheap part of a task off the strong model, and
the review of a work on another harness than the one that wrote it. Today the
agent of a task can start no step: such a review is a call hidden in its
shell, which the person does not see. And a task that starts from "#41" is
named "#41" for ever.

**Touches:** `apps/magos/internal/core/commands.go:138` the check of a
dispatch, and `apps/magos/internal/core/tasks.go:15` the check of a step;
`apps/magos/internal/core/servos.go:140` `take`, which stores an event of a
Servo; `apps/magos/internal/core/conn.go:78` the roles of a connection;
`apps/magos/internal/servo/claude.go:20` and
`apps/magos/internal/servo/codex.go:16` the command line of each harness;
`apps/magos/internal/servo/sessions.go:176` `hand`, by which a message wakes a
paused session; `packages/protocol/schema.json:17` `Dispatch`;
`packages/protocol/Sources/MagosProtocol/TaskSummary.swift:16` the state of a
task; `apps/mac/Sources/Magos/Talk/Talk.swift` the talk, which skips each
entry of another step.

**Verdict:** do it, in the small form, once the main risk was tested. Two
readers of `craft:product` (Opus and Codex, on 2026-12-29, each with a web
search).

- **The gain:** in about 15 of 60 terminal sessions of the owner on Magos, a
  review ran on Codex inside the shell of the session, where Magos shows no
  step. 14 of 32 sessions started with only the number of an issue. M1 needs a
  review on another harness as a visible step (#17).
- **The main risk, tested:** a skill names the subagents and the commands of its
  own host, so the agent may never start a step. A stub of the MCP server, with
  craft 2.15.0 and a request that names no step, ran 2 times 3 sessions on
  2026-12-29. With a text that only offers the tool, 0 of 3 used it: each one
  ran `codex exec` and a subagent. With the text below, 3 of 3 started a step on
  Codex and one on Claude Fable in their place, and wrote to them again. Each
  session was cut before the review of code, so this shows it for the first
  readers of craft, not for a whole task.
- **Readers disagree:** Codex said to build it and then try it on a real task;
  Opus said to test the risk with a stub first. The stub was the cheaper order,
  and it changed the text.
- **Undone by it:** the cost of a step stays a condition of M1, so its issue
  (#196) stays there.

## What the owner decided

- The agent starts a step and does not wait in the call: the last text of the
  step comes to it as a message (2026-12-29, approach 1 below).
- Small first: which harnesses there are, run a step, write to it again, name
  the task, and the page shows the steps. The cost of a step and what happens
  at a limit come after one real task (2026-12-28).
- No flow is nailed into the code or the protocol: Magos knows a step with a
  free name, and no review (2026-12-27).
- The person talks to one agent. They do not write to the session of a step
  (2026-12-25).
- No more work for the person than in a terminal (2026-12-27).

## Goals

1. The person sends "#N". One harness writes the code, another one reviews it,
   and the person sees both as steps of one talk.
2. The verdict of the reviewer reaches the agent with no help of the person,
   also over a restart of the core, the Servo or the app.
3. A step that fails says why to the agent, and the agent decides what is next.
4. The task gets a name that says what it is.

## Not here

| What | Where |
| --- | --- |
| The cost of a step, the word that a limit ran out, a pause that the agent asks for | #196, after the trial |
| A skill that leads the work and names steps of Magos in place of its own subagents | #185 |
| The library of Magos in a Codex step; until then it loads the person's own setup of Codex | #133 |
| The rows of the harnesses in the runners menu | #82 |
| The model of the agent itself | #101 |
| How many sessions run at once, and the process that an idle step keeps, about 350 MB for Claude Code | #128 |
| A task whose first session runs on Codex: the app starts each one on Claude Code | with #82 |
| A step on another computer | #21 |
| A step that can only read. A review by `codex exec -s read-only` cannot change a file; a step has the full rights of each session, and only its brief can say "change no file" | The trial shows whether it is needed |

## The tools

Magos gives the first session of a task on Claude Code an MCP server, named
`magos`. A step gets none, so a step starts no steps. The four tools:

| Tool | Takes | Gives |
| --- | --- | --- |
| `harnesses` | nothing | For each harness: its name for `start_step`, whether it is installed and signed in, and its models, each with its id, name, description and efforts |
| `start_step` | `name`, `brief`, `harness`, and optional `model` and `effort` | The id of the step, at once |
| `message_step` | `step`, `text` | That the message went out |
| `name_task` | `name` | That the task has the name |

- **`harnesses`** asks each CLI for its own list, so Magos holds no name of a
  model: Claude Code gives `models` in its answer to `initialize`, and Codex
  gives `model/list` in its app server. Neither starts a turn. Measured on
  2026-12-29 with Claude Code 2.1.358 and Codex 0.180.0: about 0.1 s each. The
  sign-in is the exit code of `claude auth status` and `codex login status`,
  whose output is dropped. The answer of Claude Code also holds the account of
  the person: only `models` is read, and nothing of the rest is kept, logged or
  given to the agent (I-4). A CLI that does not answer in 10 s is listed with
  the reason in place of its models.
- **A wrong model or effort** is not checked by Magos. The harness says it, and
  that reaches the agent as the text or the end of the step. Seen with Claude
  Code: "There's an issue with the selected model".
- **A refusal** of the core, as "the task is paused", is the error of the call,
  in the words of the core.

The instructions of the server say when to use them. Claude Code shows them to
the agent from the start, and `alwaysLoad` puts the tools there too, with no
search for them (both seen on 2026-12-29):

> Magos runs this session as the agent of a task. The person sees the task on
> one page and talks only to you.
>
> A part of the task that runs on another harness, or that another model must
> do, is a step: start it with start_step. This holds also when a skill or a
> file tells you to run the command of a harness, as `codex exec` or `claude
> -p`, or to send a subagent with a model of its own: give the same prompt to
> start_step in its place, with that harness and model. The person cannot see
> work that runs in your shell or in a subagent, and Magos does not count it.
> Your own subagents stay right for a search and for other small help.
>
> harnesses lists the harnesses and the models. A step runs in this folder and
> knows nothing of this talk: put all that it needs into its brief. start_step
> returns at once, so do not wait and do not ask for the state. When the step
> ends its turn or fails, its last text or the reason comes to you as a
> message. With nothing else to do until then, end your turn.
>
> When the first message gives the task only as a number or a link, call
> name_task once you know what it is about. Keep the number in the name.

They name no kind of step, no order and no skill set (PDR 0027, I-11). The
commands in it are those of the two harnesses that the Servo runs. The second
paragraph is what made the difference in the test above.

## A step

- It is a session of the same task, in the same folder, with a name, a model
  and an effort. Its brief is its prompt. Several can run at once.
- **It asks nobody.** The person talks to one agent, so a step that needs an
  answer ends its turn with the question, and its agent answers with
  `message_step`, or asks the person first. For Claude Code the tool
  `AskUserQuestion` is off in a step. Codex has no such switch in 0.180.0, so
  its instructions say it. When a question of a step comes all the same, its
  card stands on the page of the task, and the person answers it. The field
  reads only the questions of the first session today, so this is new work in
  the app. While the question is open, the end of the turn sends the agent
  nothing, and the core refuses `message_step` with the reason: else the step
  could get two answers, or its text would not reach the agent.
- **The end of its turn.** The core gives the agent this message, with the last
  text of the step from after the end of its last turn but this one:

  > The step "Review" (id 019…, codex) ended its turn. Its last text:
  >
  > …

  A turn can end while the harness still has work in the background, as when it
  waits for its own readers: seen in the test above. Then the text is not the
  last word, and a second message follows at the end of the next turn. The words
  "ended its turn" and not "is done" say so.

  With no text: "… ended its turn with no text." When the session of the step
  fails or is lost: "The step "Review" (id 019…, codex) failed: <reason>". A
  step that the person ends, with Finish Task, sends nothing. Nor does one
  whose agent has ended.

  A text over 256 KiB is cut there, and the message says so. A message that does
  not fit in one entry of the log would make the core refuse the end of the
  turn, and the step would work for ever.
- **Once in the log.** The core stores the event of the step and the message to
  the agent in one transaction, so a crash between them loses or doubles
  nothing. After that it goes the way of each message: it waits for the Servo,
  and the Servo keeps it over a restart. There the limits of ADR 0018 hold: a
  harness that is resumed can read a text twice.
- **A pause.** The message of a step that ended just before the pause wakes
  nothing: it waits until the task goes on, as an answer does, and it leaves
  the agent paused in both folds. Else the way on would send the agent nothing,
  and it would stay paused for ever. The core refuses `start_step` and
  `message_step` in a paused task, so a call that was on its way wakes no step.
  A message of the person still wakes the agent.
- **A finish.** Once the core has the cancel of the agent, which goes first, it
  takes no more commands of its session and makes no more messages to it.
- **An agent that failed or was lost.** Its steps go on to the end of their
  turns, and their texts stay on the page. The core does not stop them. The page
  keeps Pause while a step works, and the card of a question, with no field for a
  message; today both go with the first session. Finish Task ends the rest,
  once none works.

## The page of the task

The canvas, first row: https://claude.ai/artifact/Er3eiAS1PaWLugGKW4KKi4

- **A step is one line of the talk,** at the place where the agent started it:
  its name, its harness and its model, and at the end its state. A spinner
  turns while it works.

  | State of the step | Its words |
  | --- | --- |
  | A turn runs | Working · 4 min |
  | Its turn ended | Replied · 12 min, the time from the last message or answer to it to the end of its turn |
  | A question is open | Waiting for you |
  | The task is paused | Paused |
  | It ended | Done, Failed, Cancelled, Lost |

  A step that gets another message works again, in the same line.
- **A click opens the talk of the step,** one level down on the page stack: the
  same rows as the talk of the task, the brief first. It has the state line,
  with the time, the harness and the model, and no field. Back goes to the
  task.
- The message that a step sends to its agent is no row in the talk of the
  task: the line of the step says that it replied, and its text is the last one
  a click away. A message of the agent to a step shows in the talk of the step.
- "Working" at the end of the talk shows only while the agent itself works.
  While it waits for a step, the line of the step has the spinner.
- **The state of the task** is the one of its agent, once no question is open
  and no step works. Today a failed last step makes the task "Failed", also
  when the agent took the work on. The name of the last step stands before the
  state only while that step works: "Review · working".
- A reply counts as new only when it is the agent's own. The end of a step
  asks for nothing.
- Pause stops the agent and each step, also while only a step works. Finish
  Task ends them all, as now.
- **The name** that the agent gives stands wherever the first line of the
  message stood: the toolbar, the panel, the list page and its search, and the
  tray. It has at most 100 characters.

## The code

```
Claude Code ── stdio ── magos mcp ── magos.sock ── the core ── the Servo ── the step
     ▲                                                │
     └────────── the last text, as a message ─────────┘
```

- **`magos mcp --core <socket> --session <id>`**, a new command, in
  `internal/servo`: it runs on the computer of the harness, and it needs three
  things of that package. `checkCore` trusts the process at the other end of
  the socket and not its path (ADR 0015); it becomes a function, and each dial
  calls it. `harnessEnv` gives the environment of the CLIs for `harnesses`, as
  Claude Code sets variables for its children that a CLI must not see.
  `runCommand` checks the sign-in. For the lists it does not do: it gives no
  stdin, and the CLI must keep its stdin open until its answer. The Servo
  names the command in `--mcp-config`, by the path of its own program.
- For each call it opens the socket, says hello, sends one command and reads its
  result. When the link breaks before the result, it sends the same command with
  the same id again, for up to 30 s, so a break of the link starts no step twice
  (ADR 0003). After a restart of the core the Servo can come back later than
  this command: for the role `session` the core then answers `unavailable`,
  which stores nothing, and the command goes again within the same 30 s.
  One case is left: a restart of the Servo cuts the agent in the middle of the
  call, and the agent calls again. The ADR says so, and nothing guards it.
- **The protocol**, all within v1:
  - the role `session`, with `Hello.session`. It gets no overview and no
    entries. The core takes from it `dispatch`, `send` and `nameTask` only, and
    checks at each command that the session is the first one of its task and has
    not ended. The task of a dispatch is always its own, and a send goes only to
    a step of it;
  - `model` and `effort`, optional, in `Dispatch`, `Dispatched` and `Start`;
  - `step`, optional, in `Sent` and `Send`: the message is from that step. Such
    a send does not wake a paused session, both folds keep its pause, and the
    app draws no row for it;
  - `NameTask` and the event `TaskNamed`. Both folds put the name into the
    `title` of the first session, so an app needs no new field.
  - No flag says that a Servo knows these fields: the app brings the core and
    the Servo as one program. It comes with a Servo on another computer (#21).
- **The core** makes the message to the agent where it stores an entry, for
  `turnEnded`, `ended` with a failure, and `sessionLost`. The store gets one
  new method, for an event of a Servo with an entry of the core beside it, and
  the core forwards that entry as each other one. It reads the last text from
  the log, as the fold keeps only 100 characters.
- **The Servo** gives the MCP server to a Claude Code session whose id is the id
  of its task, and the rules of a step to each other session. The words after a
  restart and after a pause, "The person sent these messages", change to "These
  messages came for you", as a step sends them too. The init line of Claude Code
  says whether the server connected: when it did not, the log says so, and the
  task goes on without steps.
- **The app:** the field takes the open questions of each step. `Talk` takes the
  entries of one session, as now, and gets a row for each step from the
  `dispatched` entries of its task. `TalkStore` keeps the entries of the open
  task by session, so the page of a step opens with no read. `AgentStatus` reads
  the sessions one by one, so it counts a step only while it works or has an
  open question: else the tile of the agent says "Your turn" at each reply of a
  step. `TaskSummary.state` changes as above.

**The gate.** I-1, I-2 and I-8 hold: `magos mcp` knows the core only through the
protocol. I-3 holds: the socket is still the one shared file. I-4 is touched by
the list of the models, see *The tools*. I-5 holds: each step is the unmodified
CLI under the person's login. I-10 and I-11 hold. ADR 0015 holds, as `magos mcp`
checks the core at each dial.

**No new border.** The role `session` guards against a mistake and not against
an attack: a harness session runs as the person, with no sandbox, so a process
in it can open the socket as an app today too. This changes nothing there.

**The library.** `github.com/modelcontextprotocol/go-sdk` 1.9.1, the official
one, for the MCP server. Every tool that Magos gives an agent is to be an MCP
tool (PDR 0027), so this server stays and grows, with #170, #181 and #194 next.
The library takes the schema of a tool from a Go struct, and agrees on the
version of the protocol with the client. It brings 6 modules that `go.mod` does
not have. By hand, on the JSON-RPC that the Servo has, it would be about 150
lines for four tools. The library goes into ADR 0011.

**What comes next costs:** a core on another computer (#21) leaves `magos mcp`
with no socket. Then the Servo gives its own socket as `--core` and passes the
commands on; the session sees no difference. A tool that hands over a file
(#170) needs the Servo too, and can bring that socket first. The cost of a step is
optional fields on `turnEnded`, and a limit is the reason of an end: neither
needs a new structure.

## Approaches

1. **The step runs on its own, and its last text comes as a message.** Picked
   by the owner on 2026-12-29. The agent can run two steps at once, the person
   can write to it meanwhile, and no time limit of a call matters. Paseo works
   so, and it held on a real task (#58). Its cost: the agent must know that the
   answer comes later, which the instructions say.
2. The tool waits and returns the text of the step. It is simpler for the
   agent. But Claude Code cuts a call with no news after 30 minutes by default,
   the answer is lost when Magos restarts, and the agent is busy meanwhile.
3. A command `magos step` in the shell of the agent, with no MCP. Less code, but
   the agent does not learn of it by itself, and #170 and #194 need the server
   anyway.

Also dropped, for the server: one inside the Servo, over the control protocol of
Claude Code (`mcp_message`), with no process and no role. It works for Claude
Code only, and the Servo has no way to send a command to the core. And a way
through the Servo now, for all tools: a second socket and a relay, with one
computer in use.

Rejected for the look: a card for each step, which the owner found unclear on
2026-12-27, and the steps in a panel of their own, as the order with the texts
of the agent is then lost.

## Records, in the same pull request

- **PDR 0006:** what of it is built, the result of #58 in *Checked*, and what
  the products of *Rests on* do now.
- **PDR 0029:** the state of a task comes from its agent; a step asks nobody.
- **PDR 0018:** the line of a step in the talk.
- **ADR 0022**, new: how a harness session reaches the core: the MCP server, the
  role `session`, the message of a step in one transaction, the limits above.
- **ADR 0003:** the role, the commands and the entries that only the core makes.
  **ADR 0011:** the MCP library. **ADR 0012:** the command lines. **ADR 0015:**
  the check of the core by `magos mcp`. **ADR 0018:** the words of a resume.
  **ADR 0019:** the model and the effort of a step, and its message in a pause.
- `docs/ARCHITECTURE.md`: the codemap, and *Inside a harness session*.

## Tests

- The core: a dispatch of a session gets its own task; one of a step, of an
  ended session, after a cancel and in a paused task is refused; a send to a
  step of another task, and one in a paused task, is refused; the same id twice
  starts one step.
- The message of a step: the end of a turn with a text, with none, and with one
  that is too long; two ends in a row, where the second takes only the newer
  text; a message to the step in the middle of its turn, which hides no text; an
  open question, which holds the message back and refuses `message_step`; a
  failure; a loss; a finish gives none; a stop of the core between the store and
  the forward, by the test stop that is there.
- A pause with a message of a step in it: the agent stays paused in both folds
  (a case file), and gets the message at the way on.
- The Servo: the command line of a first session on Claude Code, and of a step on
  each harness, with and without a model; the lists of the models from recorded
  answers, with no account in the recording.
- `magos mcp` with the client of the library, on a real core: each tool, and a
  core that restarts in the middle of a call.
- Both folds, by a case file: a name, a second name, a step that failed while
  the agent goes on.
- `magos mcp` refuses a socket of another user.
- The app: the line of a step in each state; two steps at once; a step that
  gets a second message; the question of a step, with its answer; the new
  reply; the tile of the agent while a step rests; a step that works after its
  agent failed.

## The trial, and done when

One real issue of this repository, small, with code and tests, on the owner's
Mac. The person sends only "#N", with no word about steps. craft runs as it is,
and its version is written down.

- **It passes when** one harness wrote the code and another one reviewed that
  change as a step, its line opens the right talk, its verdict reached the
  agent, and the person needed no terminal and no more turns than in one:
  a median of 2 turns and about 1 hour.
- **When the agent runs the review by itself or through its shell,** the tools
  stay, and nothing more is built here. The next work is #185, with craft
  adapted by hand, and then the same trial again.
- Before the trial, by hand: two steps at once; a step that fails for a wrong
  model; a pause in the turn of a step; a restart of the core and the Servo in
  a step.
- `make check` passes.

## Left to the builder

- The symbol of a step that does not work, from SF Symbols.
- Whether the page of a step shares the view of the page of the task, or only
  its rows.
