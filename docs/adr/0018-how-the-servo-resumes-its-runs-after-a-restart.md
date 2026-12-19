# 0018 The Servo keeps its runs and its events with no ack in SQLite, and resumes its runs at its start

- Status: accepted
- Date: 2026-12-18

## Context

Until #14 the Servo kept the events that the core had not acked, and
the state of its sessions, in memory only (ADR 0003). After a reboot, a
`kill -9` of the Servo or a new build of the app, each session that ran
became `lost`, and the person started its task again by hand. A new
build is the frequent case: the app registers its LaunchAgents again
when the helper changed, and so stops the Servo
(`apps/mac/Sources/Magos/Helper/Helper.swift`). The owner merges 5 to 9
pull requests on an active day. M1 asks that each session resumes with
the right state after a forced reboot or a `kill -9` (PDR 0002).

After a `kill -9` of the Servo, its harness does not die: it gets the
end of its stdin and ends after its turn (ADR 0012). A resume at once
gives the session two writers, and Codex refuses a second writer.
`claude --resume` can fail with "No messages returned" after a kill
during a tool call (anthropics/claude-code#18880). In #14, 5 kills
during a Bash call or a command came back with the right state for each
harness, on Claude Code 2.1.352 and on Codex 0.179.0.

The owner decided the shape on 2026-12-18, in the design of #14. What
the person sees is PDR 0028.

## Options considered

- The Servo resumes from a store of its own: chosen. It holds the
  start, the harness id and the state of each run, stops the old
  harness, and resumes. The core changes nothing for it.
- The core resumes from its log: dropped. The core would send the
  prompt, the open questions and the state to the Servo at each
  restart, and the protocol would need a new `start`.
- The store in SQLite, `servo.db`: chosen by the owner. One transaction
  writes an event and the new state of its run, and a kill leaves no
  half line. It adds no dependency.
- The store in files, JSONL for the queue and JSON for each run:
  dropped. The guard against a half line, the rewrite at each ack and
  the write through a temporary file would be our own code.
- The store in memory, as before: dropped by the owner. A question or
  the end of a turn in the last 1 to 3 s before a crash is lost, and the
  resumed session does not ask again.
- A stop of the old harness by a record of its process: chosen by the
  owner.
- A guard process for each session, which stops the group when the
  Servo dies: dropped. It adds one process for each session, and
  changes ADR 0012.
- A wait until the old harness ends: dropped. A turn can run for tens
  of minutes, and its events reach no core.
- One stop sequence for a harness, an old harness and a command:
  dropped for a command. `exec.CommandContext` runs `Cancel` beside
  `Wait`, so a SIGKILL of the group `termWait` later can reach a group
  id that the system gave out again.

## Decision

We will keep the runs of the Servo and its events with no ack in
`<servo data folder>/servo.db`, and resume each run at the start of the
Servo.

- **The store.** `servo.db` opens through `internal/sqlite`, with the
  same open and migrations as `core.db` (ADR 0005). The migrations of
  the Servo are in `internal/servo/migrations`. Three tables:
  - `queue`: each event that the core has not acked, by its number, as
    one line of the protocol;
  - `runs`: one row for each session that has not ended, as JSON;
  - `numbers`: one row with `last`, the highest number that the Servo
    gave, and `core`, the id of the core whose welcome it took last.

  The type `servoStore` in `store.go` is the only code that touches the
  file.

- **A run.** Its row holds the `start` that made it, the harness id
  (the session id of Claude Code, the thread id of Codex), the process
  id of its harness and the start time of that process, the count of
  its quick resumes and the time of the last one, and the state that a
  resume needs (`runs.go`):
  - whether the harness has its own session: Claude Code from its first
    `init` line, Codex from the answer to `thread/start`;
  - whether the session waits for the person after a turn;
  - whether a stop was taken;
  - each question that the Servo emitted and that is open, or whose
    answer the harness has not read, with the reply that it took, and
    whether the turn that runs waits inside itself for the answer: a
    turn of Claude Code or of the script waits for the `question` that
    it asked, until a `turnEnded` or a resume;
  - the texts of the person that the harness can lack: the prompt, the
    text of each send, and the answer of each call whose questions all
    have their replies;
  - an order number of each send and each reply, from a counter of the
    run, which it gets when the Servo takes it;
  - for the script of the tests, the next step.

  An adapter marks a text as written when it writes it: Claude Code its
  line on stdin, Codex the `turn/start` that carries it. The script of
  the tests writes to no harness, so it marks its texts itself, as it
  takes them. At a `turnEnded` and at a `question`, the state drops
  each text that was written, and each answered question whose answer
  was written: the turn read them.

- **The writes.** Each event of a session that has not ended goes into
  `queue` with `last` and the row of its run, in one transaction. An
  `ended` deletes the row in the same transaction. A forward changes
  the session first, then its `taken` goes to the store with the new
  row, in one transaction. The start of a harness process writes its
  process id and start time. An ack and a welcome delete the events up
  to their number. `servo.db` is the truth: a `servo.db` that does not
  open stops the start of the Servo, and a write that fails stops the
  Servo with the error. No write follows a failed one, so the next start
  goes on from the last commit.
- **The start of the Servo.** It reads `last`, the queue and the runs.
  For each run with a process, when a process with that id has the
  recorded start time, the Servo logs an `[INFO]` line and stops its
  group as it stops a harness: SIGTERM, and SIGKILL `termWait` (1 s)
  later. The old group is no child of this Servo, so the Servo checks
  with signal 0 until the group is gone. When the group is still there
  `termWait` after its SIGKILL, the Servo logs a `[WARN]` with the
  process id and the session, and goes on. The start time comes from
  `sysctl kern.proc.pid` on macOS (`procstart_darwin.go`), and from
  `/proc/<pid>/stat` with the boot id on Linux (`procstart_linux.go`).
  Then the Servo makes a session of each run. Only then does it empty
  the trees of `extensions/sessions` and `extensions/inspect` and make
  its folders: an old harness can write into its tree until it stops.
  Then it connects. Its hello lists each run as live, and gives `last`.
- **The first welcome.** The next number is one past the higher of
  `last` and `stored`. The queue past `stored` goes to the core. Then,
  inside the welcome and under the lock that a forward takes, the Servo
  decides the resume of each run: the end of a run, the rule of a cut
  turn and its count, the end of the wait of each question, and the
  first message. So a send, a reply or a stop that the core held while
  the Servo was down reaches a run after its decision. Then the harness
  of each run that resumes runs in a goroutine of its own, with the
  folder, the trees and the process (`resume.go`).
- **A welcome of another core**, as after a new `core.db`: that core
  knows no session of the store. The Servo stops each harness with no
  event, deletes the runs and the queue, logs a `[WARN]` with their
  counts, keeps the new id, sets `last` to 0, and closes the
  connection. Its next hello lists no session and no `last`.
- **A resume.**
  - A run whose stop was taken does not resume. It ends as done when it
    waited for the person, else as cancelled.
  - A cut turn is a run that is not idle, unless its turn waits for
    the answer to an open question, as a turn of Claude Code does, and
    the script at a question step. Codex never waits so: its question
    ends its turn, and its model can work on after it. The count below
    and the first message of a resume use this one rule
    (`runState.cut`).
    Once a resume has applied the rule, it ends the wait of each
    question: the new process of the harness waits for a user message.
    A question that stays open waits no more, so a later turn that asks
    a question, gets its answer and works on is cut by the next
    restart. A resume that writes a message makes the run busy, and the
    row says so. Else a run that waited inside its turn becomes idle,
    and a send after the resume starts a turn that the next restart
    cuts. The resume of a cut turn within 60 s of the last such resume
    of the same run adds one to the count of the run, and a later one
    sets the count to 1. At 3 the run ends as failed: "Magos restarted
    this session 3 times within a minute each, and stopped it".
  - A run whose harness has no session yet starts again as at its
    start, with its prompt and then the sends that it kept. Claude Code
    gets a new session id: it refuses a `--session-id` that an old
    process can have made.
  - Else the harness resumes in the folder of the session, with new
    trees of its skills and plugins (ADR 0017). A folder that is gone
    ends the session as failed. Claude Code gets `--resume <harness id>`
    in place of `--session-id`. Codex gets `thread/resume` with the
    thread id, the same `approvalPolicy`, `sandbox` and
    `developerInstructions` as `thread/start`, and
    `excludeTurns: true`. The script goes on from its next step, and
    after a turn step at any text that the run keeps.
  - The first message of a resume is a user message. It starts with the
    text of a cut turn when the turn was cut: "Magos restarted this
    session, and your last turn was cut. Before you do a step again,
    check what you already did, such as a commit, a push, a pull request
    or a comment. Then go on with the task." The texts that the state
    holds come after the line "Before the restart the person sent these
    messages. Some of them can be in your history already:", in the
    order of their order numbers. The answer of a call takes the number
    of its last reply, so a send that corrects an answer comes after
    it. The parts are joined with a blank line. A run with neither part
    gets no message.
  - An open question stays open. When each question of its call has its
    reply, the answer goes to the harness as a user message, in the form
    that Codex gets.
  - A resume that the harness refuses ends the session as failed.
- **A harness that a signal stopped**, which the Servo did not send, as
  at a restart or a logout of the Mac, waits up to `quitWait` (5 s) for
  the stop of the Servo. Such a harness ended by the signal, or exited
  with code 143 (128 + SIGTERM) or 0: measured in #14, at a SIGTERM
  Claude Code 2.1.x exits with 143, and `codex app-server` with 0. The
  Servo still holds the stdin of the harness open, so Codex ends with 0
  only when something stopped it. When the Servo stops in that time,
  the session emits nothing, and its run resumes at the next start.
  Else the session ends as failed, as before (#143). A harness whose
  stdout closes after the stop of the Servo or of the session began
  ends as at that stop, whatever its exit. The Servo takes that moment
  when the stdout closes, before it signals the group of the harness:
  a stop that begins during those signals comes after a harness that
  ended by itself, which ends as failed.
- **The stops of a process group.** The stop of a harness and the stop
  of an old harness share `groupStop` in `harness.go`. The run of a
  command keeps its own stop in `command.go`: SIGTERM at the end of its
  context, and SIGKILL right after its wait.
- **The core** keeps its resume rules. A resumed session is live in the
  hello, so the core does not mark it `lost`. The forwards that waited
  for a Servo go in turns, as the queue of the connection has room
  (`drain`), and a new send, reply or stop of a client goes after them.
- **An event that does not decode.** `protocol.MarshalBody` encodes a
  body and decodes it again. `fit` of the Servo and the store of the
  core both call it. A body that does not decode ends its session as
  failed, so no event that the core refuses as a line reaches the queue.
- **I-4, amended.** `servo.db` and the harness logs in `logs` can hold a
  login that a session printed, as `core.db` can (ADR 0006). So the
  exception of I-4 covers the data folder of the Servo too, on the Mac
  of its sessions.

## Consequences

Good:

- A new build, a reboot or a crash costs no session: each run comes
  back in its state, for Claude Code and for Codex.
- No event that the Servo numbered is lost, and no text that the person
  sent, but for the known limits below.
- The next Servo stops the old harness of a run before it resumes the
  run, so a restart gives a session no second harness that the Servo
  knows of.
- A crash loop ends after 3 quick resumes of a cut turn.
- The control protocol and its schema stay as they are.

Bad:

- Each event of a live run writes the row of its run.
- Each old harness that runs adds up to two `termWait`, 2 s, to the
  start of the Servo, one run after the other.
- `servo.db` can hold a login as clear text, as `core.db` can, and a
  copy of it carries the login (ADR 0006).
- A tool call that a restart cut gets no result in the thread: the
  harness gives none for it after the resume.
- Known limits:
  - The old harness of a killed Servo ends after its turn, or when the
    next start of the Servo stops its group, up to about 10 s later, as
    launchd starts a killed Servo again within 10 s. Its steps in that time reach no thread: they are in the
    history of the harness session, and the message of a cut turn tells
    the agent to check what it did.
  - A kill between the start of a harness process and the write of its
    process id leaves a harness with no record. The next Servo cannot
    stop it, and the session can have two writers until the old one
    ends its turn. The gap is one transaction long.
  - A process group whose leader is gone, but whose other processes
    live, is not stopped at a start: no process has the recorded start
    time.
  - An old group that is still there `termWait` after its SIGKILL, as a
    process in uninterruptible sleep, gets no longer wait: its run
    resumes beside it.
  - A line that the harness wrote and the Servo read but did not store
    is lost. The gap is one transaction long.
  - A text that the person sent can reach the resumed session twice:
    the message of the resume says so to the agent.
  - At a restart of the Mac, when the system stops the Servo more than
    5 s after its harness, the session ends as failed.
  - A send that the Servo wrote to Claude Code or Codex just before the
    end of an older turn leaves the state at that end. When the Servo
    dies before the harness keeps the send in its history, the send is
    lost.
  - A send that Claude Code queued but did not read before its question
    counts as read at that question. When the Servo restarts before the
    answer, the send is lost.
  - The questions of one call are stored one transaction each. A kill
    between two of them leaves a call with fewer questions, and its
    answer goes with no word on the questions that the state lost.
  - A question that Claude Code withdrew (`control_cancel_request`)
    stays open in the state. Its reply, when the person gives one, goes
    to the resumed session as a message. Until its turn ends, the turn
    counts as one that waits for it: a restart in that time cuts no
    turn, and the agent gets no message of a cut turn.
  - A welcome of another core deletes the rows of the runs before their
    harnesses stop. A kill of the Servo in those seconds leaves a
    process that no start stops.
  - A later build whose schema makes a field of `Start`, `Question`,
    `Reply` or an event body required can refuse the JSON in
    `servo.db`. Then the Servo does not start until a migration of that
    build rewrites it; ADR 0003 raises the protocol version for such a
    change.
  - A harness whose adapter ends the session drops its row before its
    process stops. A kill of the Servo in those seconds leaves a
    process that no start stops.
  - With a core on another computer (#21), three points need a new
    look: the delete of the queue at a welcome of another core, which
    deletes events with no ack; the resume that waits for the first
    welcome, which holds the runs of a Mac with no link; and the filter
    of #61, as the rows of the queue are text that leaves the Mac.

## Invariants

I-4, amended.

## Confirmation

Tests: `TestTwoProcesses` in `apps/magos/main_test.go` kills the Servo
while a session waits after its turn, and while a session has an open
question and an event with no ack; both sessions end as done. In
`internal/servo`, `store_test.go` checks the store and its mode 0600;
`TestQueueSurvivesARestart`, `TestNumbersRunOnAfterARestart`,
`TestTakenAndItsReplyGoTogether`, `TestFailedWriteStopsTheServo`,
`TestNoWriteAfterAFailedWrite` and `TestWelcomeOfAnotherCoreDropsTheRuns`
check the writes; `resume_test.go` checks the resume, the first message
and the order of its texts, the decision at the first welcome, the
stop, the crash loop and a harness that a signal stopped;
`procstart_test.go` checks the start time, the stop of an old group,
and that the start stops it before it empties the trees;
`TestClaudeResumeArgs` and `TestCodexResumeRequests` check the command
line and the requests of a resume; `TestClaudeCases` and
`TestCodexCases` replay the recorded resumes of each harness; and
`TestEventThatDoesNotDecodeEndsItsSession` checks the decode. In
`internal/sqlite`, `TestOpenTakesThePathAsItIs` checks the open of a
path with `?`, `#` or `%`. In `internal/core`,
`TestManyWaitingForwardsReachTheServo` checks the forwards in turns.
