# Resume the runs of a Servo after a restart (#14)

- Date: 2026-12-18
- Issue: #14 Resume runs after a reboot or a crash by harness session
  id, and keep the link of the Servo up at each connect
- Status: approved by the owner on 2026-12-18

## The start of the feature

**Problem:** After a reboot, a `kill -9` of the Servo, or a new build
of the app, which registers the LaunchAgents again and so stops the
Servo, each session that runs becomes `lost`. The person must start
the work of the task again by hand. Each new build stops up to three
sessions, and the owner merges 5 to 9 pull requests on an active day.

**Touches:**

- `apps/magos/internal/core/servos.go:201` `finishReplay` marks each
  session `lost` that the hello of a restarted Servo does not list.
- `apps/magos/internal/servo/harness.go:161-164` a stop of the Servo
  emits nothing, so that #14 can resume the session.
- `apps/magos/internal/servo/claude.go:62` Claude Code starts with
  `--session-id <the id of the Magos session>`.
- `apps/magos/internal/servo/codex.go:108` the thread id of Codex is
  in memory only.
- `apps/magos/internal/servo/servo.go:85` `queue`: the events with no
  ack are in memory only.
- `apps/magos/internal/servo/sessions.go:14` `session`: the state of a
  session (idle, open questions) is in memory only.
- `apps/magos/internal/protocol/fold.go` a `lost` session keeps its
  questions, "as its run can resume".
- `apps/magos/internal/core/store.go:37` `openStore` and `migrate`:
  the SQLite store of the core, the pattern for the store of the Servo.

## The product report

The full depth: two readers, Fable and Codex, each with a web search.

**Verdict:** do it another way (Fable and Codex)

**Why:**

- #14 closes a line of `Done when` of M1 ("after a forced reboot or
  `kill -9` of `magos`, every session resumes with the right state"),
  and #17 waits for it.
- The frequent case is a new build, not a reboot:
  `apps/mac/Sources/Magos/Helper/Helper.swift:38-48` registers the
  agents again when the helper changed. This Mac rebooted 4 times in
  90 days (Fable).
- After a `kill -9` of the Servo, the old harness does not die: it gets
  the end of its stdin and ends after its turn (ADR 0012). A resume at
  once gives the session two writers; Codex refuses a second writer
  (Codex).
- `claude --resume` can fail with "No messages returned" after a kill
  during a tool call (anthropics/claude-code#18880). So a failed resume
  must end the session, and not start again at each start (Fable).
- The start of the Servo empties `extensions/sessions`
  (`apps/magos/internal/servo/servo.go:128`), so a resume builds the
  trees of the skills and plugins of the session again (Fable).
- An event that the core cannot decode stops the link of the whole
  Servo, so its fix is part of the work (Fable and Codex).

**Readers disagree:**

- The events with no ack on disk. Codex: now, as a question in the
  window is lost and the resumed session does not ask it again. Fable:
  in memory until the core leaves the Mac (#21), as the window is 1 to
  3 s.
- The forwards that fill the queue of a connection. Codex: in #14.
  Fable: later. With resume, the forwards that waited go to the resumed
  sessions at once, so the fix is part of #14.

**The owner's decisions on 2026-12-18:**

- Copy Session ID and Open in Terminal move to #142; the resume of a
  harness that dies while its Servo runs moves to #143, in Later until
  #17 shows such a case.
- The Servo keeps its events with no ack on disk.
- The Servo keeps them, and the state of its sessions, in SQLite, a
  file `servo.db` in its data folder.
- A turn that a restart cut goes on by itself: the Servo sends the
  agent a message to check what it did and go on.
- The Servo kills the process group of an old harness by a record of
  it, before it resumes the session.
- The core of the person keeps the text of a thread (ADR 0006 stays);
  the harness log stays on the Servo. This decision is written in its
  own pull request, as a PDR in place of the second part of Q-1.

**Rests on:** `claude --resume` and `thread/resume` bring back a
session that a kill cut at any moment, also during a Bash call.
Cheapest test: 5 kills of the Servo during a Bash call for each
harness, and a count of the sessions that came back with the right
state.

**Sources:** https://github.com/anthropics/claude-code/issues/18880,
https://learn.chatgpt.com/docs/app-server

## Intent

The development of Magos runs through Magos. A new build of the app,
a reboot or a crash must not cost the person the tasks that run. Each
session that ran comes back in the state it had: a turn that ran goes
on, a question that waited still waits for its answer, and a session
that waited for the person still waits. No event that the Servo took
is lost, and no text that the person sent. *Known limits* names what a
restart can still lose.

## Goals

- After a restart of the Servo, for any cause, each session that had
  not ended resumes, for Claude Code and for Codex.
- A cut turn goes on with one message to the agent.
- A question that was open stays open in the app, and its answer
  reaches the resumed session.
- No event of a session is lost when the Servo stops before the core
  acks it.
- A restart of the Servo never gives a session two harness processes.
- A resume that fails ends the session as `failed`, and a crash loop
  ends after 3 resumes of a cut turn, each within a minute of the last.
- A text that the person sent, or an answer that the person gave,
  reaches the resumed session, also when the harness died before it
  read it.
- An event that the core cannot decode ends its session, and never
  stops the link.
- Any count of forwards that waited for a Servo reaches it, in order,
  and the link stays up.

## Non-goals

- Copy Session ID and Open in Terminal (#142).
- A resume of a harness that dies while its Servo runs (#143): such a
  session ends as `failed`, as today.
- A dispatch whose start never reached the Servo, as when the core
  stopped after it stored the dispatch: it stays `lost`, as today.
- A line in the thread that says that Magos resumed the session: the
  thread is #15.
- A change of the control protocol or of the core's resume rules.

## Anti-goals

- Two harness processes on one session at any moment.
- A session that restarts its harness again and again with no end.
- A state on disk that the core holds too, as a second copy of the
  thread: the Servo keeps only what a resume needs and what the core
  has not acked.

## Constraints

- I-1, I-2: the core and the Servo know each other only through the
  protocol. I-3: each keeps its own data folder; `servo.db` is in the
  folder of the Servo.
- ADR 0015: `servo.db` and its `-wal` and `-shm` have the mode 0600.
- ADR 0005: SQLite through `modernc.org/sqlite`, with no cgo. The
  binary has it already, for the core.
- I-4: Magos stores no login, with one exception: the core keeps the
  text of a thread as it is, on the Mac of its session (ADR 0006). The
  events in `servo.db` and the texts of a run can hold a login that a
  session printed, as `core.db` does, and as the harness logs in
  `logs/` of the Servo already do. So ADR 0018 widens the exception of
  I-4 to the data folder of the Servo, on the same Mac: the gate of
  `craft:architecture` takes no silent exception.
- ADR 0012: the harness leads a session of processes of its own
  (`Setsid`), so its process id is the id of its group.
- The check builds for linux/arm64 and runs the tests on Linux.

## Approaches

**Who drives a resume.**

- The Servo, from its own store: chosen. It holds the start, the
  harness id and the state of each run, kills the old harness, and
  resumes. The core changes nothing for it: the hello lists the
  session as live, so the core does not mark it `lost`. The content of
  a session stays on the Servo, as the owner wants.
- The core, from its log: dropped. The core would send the prompt, the
  open questions and the state to the Servo again at each restart. It
  ties the content of a session closer to the core, and it needs a new
  `start` with a resume in the protocol.

**Where the Servo keeps its state.**

- SQLite, `servo.db`: chosen by the owner. One transaction writes an
  event and the new state of its session; a kill in a write leaves no
  half line. No new dependency.
- Files, JSONL for the queue and JSON for each run, as Claude Code
  keeps its sessions: dropped. The guard against a half line, the
  rewrite at each ack, and the write through a temporary file and a
  rename would be our own code.
- Memory, as today: dropped by the owner. A question or the end of a
  turn in the last 1 to 3 s before a crash is lost, and the resumed
  session does not ask again.

**How the old harness of a killed Servo goes.**

- Kill by a record: chosen by the owner. The Servo writes the process
  id of each harness and its start time to `servo.db`. At its start it
  kills each group whose leader has the same start time. A process of
  another program with the same id has another start time, and stays.
- A guard process for each session, which kills the group when the
  Servo dies: dropped. One more process for each session, and a change
  of ADR 0012.
- A wait until the old harness ends: dropped. A turn can run for tens
  of minutes, and its events reach no core.

**A cut turn.**

- The Servo sends the agent a message, and the work goes on: chosen by
  the owner.
- A card "Continue?" through a question: dropped. A tap for each
  session after each build.
- The session waits for the person: dropped. The task stands until the
  person sees it.

## Design

### The store of the Servo

`servo.db` in the data folder of the Servo, through the same open and
migrations as `core.db`. The code that opens a SQLite file with its
pragmas and runs embedded migrations moves from `internal/core/store.go`
into a package of its own under `internal/`, which the core and the
Servo both use. It is a move with no change of behaviour, in a commit
before the feature. The three conditions of shared code hold: one job
that changes for one reason, no flag for a caller (each passes its own
migrations), and a lower package that ties no two modules.

The first migration of the Servo makes three tables:

- `queue`: each event that the core has not acked, by its number, as
  one line of the protocol.
- `runs`: one row for each session that has not ended: its id, the
  `start` that made it, the harness id (the session id of Claude Code,
  the thread id of Codex), its state, the process id of its harness
  and the start time of that process, and the count and the time of
  its quick resumes (*A crash loop*).
- one row with `last`, the highest number that the Servo gave, and the
  id of the core whose welcome the Servo took last.

The harness id of Claude Code is the session id of Magos, as today,
until the run starts again with no session of its harness (*A
resume*): then it is a new id. The adapter of Claude Code takes the
harness id from the run, not from the session.

Replaced by `2026-12-19-run-journal-design.md`: the state of a run
below, its writes, and the rule of a cut turn.

The state of a run is what a resume needs:

- whether the harness has its own session yet: Claude Code from its
  first `init` line, which gives `started`, Codex from the answer to
  `thread/start`, which gives the thread id;
- whether the session is idle: it waits for the person after a turn;
- whether a stop was taken;
- its open questions, as the `question` bodies that the Servo emitted,
  each with the reply that it took for it, if any, and whether the turn
  that runs waits inside itself for the answer: a turn of Claude Code
  or of the script waits for the `question` that it asked, until a
  `turnEnded` or a resume, as the resumed process waits for a user
  message. A call with two
  questions can have one reply when the Servo stops. The `session` of
  the Servo holds them, in place of the ids that it holds today, and
  the row is its copy on disk. The calls of the adapters stay for the
  live process, and a resume makes them from the state;
- the texts of the person that the harness can still lack: the prompt
  of the start, the text of each send, and the answer of each call
  whose questions all have their replies. A text leaves the state at
  the first `turnEnded` after the Servo wrote it to the harness: for
  Claude Code its line on stdin, as a user message or a
  `control_response`; for Codex the `turn/start` request that carries
  it, as no line of Codex says when a turn reads a message. So a text
  that a turn read in its middle leaves when that turn ends, and a
  `turnEnded` that comes after a send but before its write does not
  take it. The recordings of the repository show both: a send during a
  Bash call of Claude Code and a send during a command of Codex give no
  new `started`. A `question` takes each text, and each answer of a
  call, that the Servo wrote before it too, as the turn that asked read
  them: a question of Claude Code comes in the middle of its turn, and
  else a resume sends the prompt, or the answer of an earlier call,
  again, and the model asks again;
- an order number of each send and each reply, from a counter of the
  run, which it gets when the Servo takes it;
- for the script of the tests, the number of the next step. The
  script writes to no harness, so it marks its texts as written
  itself: its prompt at its start, and each text and reply when it
  takes it.

The core holds these texts too, but its forwards are done once their
`taken` is stored, so the Servo keeps them until a turn reads them:
they are what a resume needs, not a copy of the thread.

Writes:

- `number` inserts the event into `queue`, sets `last`, and writes the
  row of the run of a session that has not ended, in one transaction,
  under `s.mu`. An `ended` deletes the row of its run in the same
  transaction.
- A forward that changes the state, as a send or a reply, changes the
  `session` first, and then numbers its `taken`: the `taken` and the
  new state go in one transaction. A kill can come before both or
  after both: when the `taken` is on disk, the text is too.
- A `start` inserts the row of its run, with its `taken`.
- The start of a harness process writes its process id and start time.
- `drop`, at an ack and at a welcome, deletes the events up to its
  number from `queue`.
- `seen` stays in memory: a `taken` with no ack is in the queue, and
  its replay takes its forward out of `pending` in the core.

`servo.db` is the truth, and memory never runs ahead of it. A
`servo.db` that does not open stops the Servo at its start, as
`core.db` stops the core. A write that fails stops the Servo with the
error; launchd starts it again, and it goes on from the last
transaction that committed. So a failed `ended` cannot leave a row
that resumes a session that ended.

### The start of the Servo

1. Open `servo.db`. Read `last`, the queue, and the runs.
2. For each run with a process id: when a process with that id runs and
   has the recorded start time, log an `[INFO]` line and stop its group
   with the stop sequence of a harness: SIGTERM, and SIGKILL the
   `termWait` of the Servo later, through `signalGroup`, which holds
   the rule for a zombie on macOS. `groupStop` takes a function that
   signals the group, not a `harnessRun`, so the stop of a harness and
   this kill share one sequence. The stop of a command keeps its own in
   `command.go`: `exec.CommandContext` runs `Cancel` beside `Wait`, so
   a SIGKILL of the group `termWait` later can reach a group id that
   the system gave out again. The old group is no child of the new
   Servo, so the Servo checks with signal 0 until the group is gone,
   and only then resumes the run. When the group is still there
   `termWait` after its SIGKILL, as with a process in uninterruptible
   sleep, the Servo logs a `[WARN]` with the process id and the
   session, and resumes the run. The start time comes from
   `sysctl kern.proc.pid` on macOS (`P_starttime` of
   `unix.SysctlKinfoProcSlice`, a time of the clock:
   `unix.SysctlKinfoProc` gives EIO for an id with no process) and from
   `/proc/<pid>/stat` on Linux, with the boot id, as the time there
   counts from the boot. They are in two files by the name of the
   system, `procstart_darwin.go` and `procstart_linux.go`, as
   `peer_darwin.go` and `peer_linux.go`.
3. Make a `session` for each run, from its state: not ended, idle or
   not, and its open questions. A forward that comes before the resume
   finds the session: a send waits in the inbox, a reply to an open
   question is awaited, and a stop stops it. Then empty the trees of
   `extensions/sessions` and `extensions/inspect`, and make the folders
   of the Servo: an old harness can write into its tree until step 2
   stops it.
4. Connect. The hello lists each run as live, and gives `last`.
5. At the first welcome: the next number is
   `max(last, stored) + 1`. The queue past `stored` goes to the core,
   as the replay. Then, inside the welcome and under `s.mu`, the Servo
   decides the resume of each run: the end of a run, the rule of a cut
   turn and its count, the end of the wait of each question, and the
   first message. A forward that the core held while the Servo was
   down reaches a run after its decision. Then the harness of each run
   that resumes runs in a goroutine of its own, with the folder, the
   trees and the process.

**A welcome of another core.** The welcome gives the id of its core.
When the store names another core, as after a new `core.db` or another
`--core`, that core does not know the sessions of the store, and the
hello gave it a `last` that it waits for, so it would hold each
forward. So the Servo stops each harness that runs, with no event,
deletes the runs and the queue, logs a warning that names their count,
stores the new id, sets `last` to 0, and closes the connection. Its
next dial gives a hello with no live session and no `last`. A resume
with no core that sees it would run work that nobody watches. On the
first start of a store, the first welcome gives its id.

**A stop.** A run whose stop the Servo took does not resume: its
session ends as a stop ends it, done when it was idle, else cancelled.
A stop that waited in the core while the Servo was down comes after
the replay, a few milliseconds after the resume starts, and stops it
as a stop stops a start today. A harness takes about a second to start
and read its first message, so the stop comes first.

**A crash loop.** The count of quick resumes of a run, with the time of
its last resume, is in its row. A resume of a cut turn within 60 s of
the last resume of the same run adds one; a later one sets the count
to 1. At 3, the run does not resume: its session ends as `failed`,
with the text "Magos restarted this session 3 times within a minute
each, and stopped it". launchd starts a killed Servo again within
10 s, so a loop reaches 3 within a minute, and a build every few
minutes, also one that a session of the Mac app starts itself, never
does. A session that waits for the person adds nothing to the count.

### A resume

A resume runs the same `runProcess` as a start, with a flag of resume,
the harness id, and the state:

- The folder is the folder of the session: `sessions/<id>`, or the
  clone of its repository, which the start of the Servo never removes.
  A folder that is gone ends the session as `failed`.
- The trees of the skills and plugins of the session are made again,
  as at a start.
- **Claude Code:** `--resume <harness id>` in place of
  `--session-id <harness id>`. `begin` writes no prompt.
- **Codex:** `thread/resume` with the thread id, and the same
  `approvalPolicy`, `sandbox` and `developerInstructions` as
  `thread/start`, with `excludeTurns: true`. Its answer gives the model
  for `started`. `begin` queues no prompt; `hooks/list` runs as at a
  start.
- **The script of the tests:** it goes on from the next step of its
  state. After a turn step it goes on at any text that the state
  keeps: the `turnEnded` of that step dropped each text that the
  script took.
- **No session of the harness yet:** the restart came before Claude
  Code gave its first `started`, or before Codex answered
  `thread/start`, as during the clone of a repository. The run starts
  again as at its start, with its prompt and then the sends that it
  kept, as a new session of its harness: Claude Code gets a new
  session id, which the run records. An
  old Claude Code can have made a session with the old id before its
  kill, and Claude Code refuses a `--session-id` that is in use.

Else the first message of the resume, as a user message, has up to two
parts, and no message goes when it has none:

- **A cut turn:** the session is not idle, and its turn does not wait
  for the answer to an open question, as a turn of Claude Code does,
  and the script at a question step. Codex never waits so: a Codex
  question ends its turn, and its model can work on after it. The
  count of quick resumes uses the same rule. Then the resume ends the
  wait of each question: a question that stays open waits no more, so
  a later turn that asks, gets its answer and works on is cut by the
  next restart. A resume that writes a message makes the run busy, and
  its row says so. Else a run that waited inside its turn becomes
  idle, and a send after the resume starts a turn that the next
  restart cuts. The message starts with: "Magos restarted this session, and your
  last turn was cut. Before you do a step again, check what you
  already did, such as a commit, a push, a pull request or a comment.
  Then go on with the task."
- **The texts of the person** that the state holds, each as a block of
  its own, after the line: "Before the restart the person sent these
  messages. Some of them can be in your history already:", in the
  order of their order numbers. The answer of a call takes the number
  of its last reply, so a send that corrects an answer comes after it.
  The prompt
  of the start is such a text until its first turn ends, so a Codex
  run that had its thread but no turn gets its task.

So an idle session gets no message, and waits: its texts left at the
end of its turn. It holds a text only when a send came just before the
end of an older turn and the Servo stopped before it wrote the send:
then the text goes, as the person sent it. A session that waits for
the answer to a question gets no message either, unless the person
sent a text after the question: then the texts go at once, as a send
goes today while a question is open. A Codex question ends its turn,
so a Codex session with an open question and a turn that runs had a
send after the question: that turn was cut, so the message of a cut
turn comes first, and the texts after it.

**An open question** stays open. The adapter gets the open questions of
the state as calls that wait for their replies, with the replies that
the state holds. When each question of a call has its reply, the
answer goes to the harness as a user message, in the form of
`answerText` that Codex uses today: research #4 showed that both
harnesses take an answer so after a kill. For Claude Code, a reply to
a question of the process before the restart no longer goes as a
`control_response`.

**The lines of a real resume** decide the details of the adapters: the
first task of the plan records them (*Tests*). When a resumed Claude
Code gives a `tool_result` for the old `AskUserQuestion` call, that
line gives no event, as it does today for a call that the adapter
knows.

A resume that the harness refuses ends the session as `failed`, as
any harness process that ends by itself does today: Claude Code ends
with an error, or Codex answers `thread/resume` with an error. The run
row goes with the `ended`.

### A harness that a signal ends

At a restart or a logout of the Mac, the system sends SIGTERM to the
harness apart from the Servo, as the harness leads its own session of
processes. When the harness ends first, `runProcess` sees its end
while the Servo still runs, and today the session ends as `failed`
(`harness.go:135-142`), so it would not resume after the boot.

So a harness process that a signal can have stopped, which the Servo
did not send, waits up to `quitWait` (5 s) for the stop of the Servo:
a process that the signal ended, or that exited with code 143
(128 + SIGTERM) or 0. Measured in #14: at a SIGTERM, Claude Code 2.1.x
exits with 143, and `codex app-server` with 0; the Servo still holds
the stdin of the harness open, so Codex ends with 0 only when
something stopped it. When the Servo stops in that time, the session
emits nothing, as at a stop of the Servo, and its run resumes at the
next start. Else the session ends as `failed`, as today: the resume of
a harness that dies while its Servo runs is #143. A harness whose
stdout closes after the stop of the Servo or of the session began ends
as at that stop, whatever its exit. The Servo takes that moment when
the stdout closes, before it signals the group of the harness: a stop
that begins during those signals comes after a harness that ended by
itself, which ends as `failed`.

### The core

- The core does not change its resume rules. A resumed session is
  live in the hello, so `finishReplay` does not mark it `lost`, and the
  forwards that waited for it go to the Servo.
- **The forwards go in turns.** `finishReplay` no longer puts every
  forward in the queue of the connection at once under `c.mu`. It
  hands them, in the order of the log, to a goroutine that puts each
  one with `put`, which waits for room. Until that goroutine ends, the
  replay counts as not ended, so a new send, reply or stop of a client
  waits in `pending` and goes after the old ones, in order.

### An event that does not decode

`fit` checks that the body decodes again after it encodes, as
`store.add` of the core does. That check becomes one function of
`internal/protocol`, which `fit` and `store.add` both call (I-8 holds:
the protocol knows neither side). A body that does not decode becomes
`ended` `failed` of its session, with why, as a body that does not
encode does today. So no event that the core refuses as a line ever
reaches the queue, on disk or in memory.

## Known limits

- The old harness of a killed Servo ends after its turn, or when the
  next start of the Servo stops its group, up to about 10 s later. Its steps in that time do not reach the
  thread: they are in the history of the harness session, which the
  resumed session reads, and the message of a cut turn tells the agent
  to check what it did.
- A kill between the start of a harness process and the write of its
  process id leaves a harness with no record. The next Servo cannot
  kill it, and the session can have two writers until the old one ends
  its turn. The gap is one transaction long.
- A line that the harness wrote and the Servo read but did not store
  is lost. The gap is the time of one transaction.
- A text that the person sent can reach the resumed session twice: the
  message of the resume says so to the agent.
- At a restart of the Mac, when the system stops the Servo more than
  5 s after its harness, the session ends as `failed`.
- A send that the Servo wrote to Claude Code just before the end of an
  older turn leaves the state at that end; when the Servo dies before
  Claude Code keeps the send in its history, the send is lost.
- A process group whose leader is gone, but whose other processes live,
  is not stopped at a start: no process has the recorded start time.
- A send that Claude Code queued but did not read before its question
  counts as read at that question, so it is lost when the Servo
  restarts before the answer.
- With a core on another computer (#21), three points need a new look:
  the delete of the queue at a welcome of another core, which deletes
  events with no ack; the resume that waits for the first welcome,
  which holds the runs of a Mac with no link; and the filter of #61,
  as the rows of the queue are the text that leaves the Mac.

## What does not change

- The control protocol and its schema: a resumed session is a live
  session of the hello.
- The fold, the overview and the app.
- A stop of the Servo by SIGTERM, which emits nothing, as today: the
  next start resumes the sessions.

## Tests

- **First, the real harnesses.** The first task of the plan runs real
  resumes with the person's own `claude` and `codex`: for each harness,
  5 kills of the harness during a Bash call, a kill with a question
  open, and a resume of an idle session. This is the test of *Rests
  on*. When fewer than 4 of the 5 kills of a harness come back with the
  right state, the work stops, and the result goes to the owner. The
  adapters follow the lines of these runs. Once the Servo can restart,
  the same runs are recorded through the adapters as cases of
  `TestClaudeCases` and `TestCodexCases`, as `-record-claude` and
  `-record-codex` do.
- `TestTwoProcesses`: step 10 kills the Servo while S5 waits after its
  turn. S5 now resumes and waits, and a send ends it. A new step kills
  the Servo with SIGKILL in the middle of a scripted run that has a
  question open and an event with no ack, and the session ends as done
  after the answer, each event once in `core.db`. The folder of the
  Servo holds `servo.db` too (I-3).
- The Servo, with the fake harnesses: the argv of a resume of Claude
  Code (`--resume`), the requests of a resume of Codex
  (`thread/resume`), the message of a cut turn, the answer to an open
  question as a user message, also of a call that had one reply of two
  before the restart, a send of a cut turn in the message of the
  resume, a send after a `turnEnded` of an older turn that stays in the
  state, a send that a turn read in its middle and that leaves at its
  end, an answer of Claude Code that leaves at the end of its turn, a
  send after an open question that goes at the resume, a harness that
  a SIGTERM ends 1 s before the stop of the Servo and resumes, a
  harness that a signal ends with no stop of the Servo and fails, a
  taken stop that ends the run with no resume, a refused resume as
  `failed`, a Claude Code run with no `started` that starts again with
  a new session id and its prompt, a Codex run with a thread and no
  turn that gets its prompt, the stop after 3 quick resumes of a cut
  turn, an idle session that lives through 4 restarts, and a welcome
  of another core that drops the runs and dials again with an empty
  hello.
- The kill of an old group: a process of the test with a recorded
  start time dies, and the resume waits until it is gone; a process
  with another start time stays; a group that is still there after
  its SIGKILL holds the start for at most `termWait`.
- The store of the Servo: an event and its state in one transaction; a
  `taken` and the state of its forward in one transaction; the queue
  and `last` after a reopen; an ack deletes up to its number; a write
  that fails stops the Servo.
- `fit` refuses a `question` with no `form`.
- The core: 100 forwards that waited for a Servo reach it in order,
  each once, and the link stays up.

## Docs

- A new ADR 0018 "The Servo keeps its runs and its events with no ack
  in SQLite, and resumes its runs at its start". It amends I-4 in
  `docs/ARCHITECTURE.md`: the exception covers the data folder of the
  Servo too, on the Mac of its sessions. It names *Known limits*.
- A new PDR "What a session does after a restart", with the next free
  number, and its line in the index of `docs/PRODUCT.md`.
- ADR 0012: the resume by `--resume`, and the old harness that the next
  Servo kills.
- ADR 0006: "This is the one exception to I-4" names the data folder of
  the Servo too, with a line under `## Updates`.
- ADR 0003: the queue of a Servo in memory, and what a Servo does after
  its restart (about lines 91, 206 and 232).
- ADR 0005: the second SQLite file, and the shared package that it
  foresaw (about line 68).
- ADR 0015: the files of the data folder of the Servo with the mode
  0600 (about line 51).
- `docs/ARCHITECTURE.md`: `servo.db` in the data folder of the Servo
  (about line 183), the store of the Servo in *Layers* and the codemap,
  the shared package of SQLite, and I-4.
- `apps/magos/AGENTS.md` when a command changes.

## Left to the builder

- The names of the tables, their columns, and the package of SQLite.
- The order of the moves of the code, as long as the move of the store
  is its own commit before the feature.
- How the adapters take the state of a resume, as long as each harness
  keeps one place for its argv and its first requests.
- The resume is a function of a run, not of the first welcome: #143
  will call it when a harness dies while its Servo runs.
- The forwards in turns, and the check of a body, are commits of their
  own.
