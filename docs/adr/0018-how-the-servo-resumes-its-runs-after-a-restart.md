# 0018 The Servo keeps its runs and its events with no ack in SQLite, and resumes its runs at its start

- Status: accepted
- Date: 2026-12-18

## Updates

- 2026-12-25 #151: Decision, *The store*. Was: "Four tables:", with no `tasks`.
- 2026-12-25 #151: Decision, *A run*. Was: no mark of a pause in the row.
- 2026-12-25 #151: Decision, *A resume*. Was: no resume after a pause.
- 2026-12-25 #151: Decision, *The writes*. Was: no write of the row at a pause.
- 2026-12-26 #129: Decision, *The start of the Servo*. Was: "For each
  run with a process, when a process with that id has the recorded start
  time, the Servo logs an `[INFO]` line and stops its group as it stops
  a harness".
- 2026-12-26 #129: Consequences, *Known limits*. Was: "The next Servo
  cannot stop it, and the session can have two writers until the old one
  ends its turn. The gap is one transaction long." and "A process group
  whose leader is gone, but whose other processes live, is not stopped
  at a start: no process has the recorded start time."
- 2026-12-26 #129: Decision. Was: the item "The stops of a process
  group."
- 2026-12-26 #129: Consequences. Was: "Each old harness that runs adds
  up to two `termWait`".
- 2026-12-26 #129: Options considered. The record of the process alone
  is dropped.
- 2026-12-29 #41: Decision, *A resume*. Was: "Before the restart the person sent these messages.", as a step sends them too (ADR 0022).
- 2026-12-29 #41: Consequences, *Known limits*. Was: "A text that the person sent can reach the resumed session twice".
- 2026-12-29 #41: Decision, *A resume*. Was: "the same `approvalPolicy`, `sandbox` and `developerInstructions` as `thread/start`", and "A `continue` or a send resumes it in the same way".
- 2026-12-29 #41: Decision, *A resume*. Was: no line on an open question in a message to Claude Code.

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

The owner decided the shape on 2026-12-18, in the design of #14, and
the facts of a run on 2026-12-19. What the person sees is PDR 0028.

## Options considered

- The Servo resumes from a store of its own: chosen. It holds the
  start, the harness id and the state of each run, stops the old
  harness, and resumes. The core changes nothing for it.
- The core resumes from its log: dropped. The core would send the
  prompt, the open questions and the state to the Servo at each
  restart, and the protocol would need a new `start`.
- The store in SQLite, `servo.db`: chosen by the owner. One transaction
  writes an event and the facts of its run, and a kill leaves no half
  line. It adds no dependency.
- The store in files, JSONL for the queue and JSON for each run:
  dropped. The guard against a half line, the rewrite at each ack and
  the write through a temporary file would be our own code.
- The store in memory, as before: dropped by the owner. A question or
  the end of a turn in the last 1 to 3 s before a crash is lost, and the
  resumed session does not ask again.
- The state of a run as facts in their order, which one function
  applies: chosen by the owner on 2026-12-19. The state at a load is
  the facts applied in order.
- The state of a run as flags that the code of the Servo changed in 8
  places: dropped by the owner on 2026-12-19. The 3 rounds of the
  review of #14 and the read of Codex found 10 wrong results in them,
  and a patch for each one added a flag or a rule to the 8 places.
- The facts of a run kept whole until the run ends: dropped. They keep
  each text of the person after the harness read it, and a resume needs
  only the facts that the state keeps.
- A stop of the old harness by a record of its process: chosen by the
  owner, and since #129 not alone: the record finds no process outside
  the group of the harness, and none when the harness ended first.
- A stop of the other old processes by the mark of their session too: chosen
  in #129 (ADR 0012).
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
  the Servo are in `internal/servo/migrations`. Five tables:
  - `queue`: each event that the core has not acked, by its number, as
    one line of the protocol;
  - `runs`: one row for each session that has not ended, as JSON;
  - `facts`: each fact of a run that a resume needs, as JSON, by its
    `seq`. One counter of the Servo gives the `seq`, so it is also the
    order of the facts of each run. The `session` of a fact references
    `runs` with `ON DELETE CASCADE`, and the index `facts_session`
    finds the facts of a session;
  - `numbers`: one row with `last`, the highest number that the Servo
    gave, and `core`, the id of the core whose welcome it took last;
  - `tasks`: one row for each task that has a folder (ADR 0019).

  The type `servoStore` in `store.go` is the only code that touches the
  file: `facts.go` holds no SQL.

- **A run.** Its row holds the `start` that made it, the harness id
  (the session id of Claude Code, the thread id of Codex), whether the
  harness has its own session (Claude Code from its first `init` line,
  Codex from the answer to `thread/start`), the process id of its
  harness and the start time of that process, the count of its quick
  resumes and the time of the last one, whether the person paused it
  (ADR 0019), and for the script of the tests
  the next step (`runs.go`). The rest of the state that a resume needs
  comes from the facts of the run (`facts.go`). A fact says what
  happened, and nothing of what it means:
  - `text`: the Servo took the start, with its prompt, or a send that
    the session takes, with its text;
  - `reply`: the Servo took the reply to an open question;
  - `stop`: the Servo took a stop;
  - `wrote`: an adapter wrote texts or answers to the harness, with
    their ids: Claude Code its line on stdin, as a user message or a
    `control_response`, and Codex the `turn/start` that carries it;
  - `question`: the harness asked, with the question, and `inTurn` when
    the turn waits inside itself for the answer, as a turn of Claude
    Code and of the script does;
  - `withdrawn`: Claude Code took a call back (`control_cancel_request`),
    with the ids of its questions;
  - `turnEnded`: the harness ended its turn;
  - `active`: another event of the harness while no turn runs;
  - `resume`: the Servo resumes the run.

  The kinds and their fields are a stored contract: a later build adds
  a kind and never changes one.

  The state of a run holds its turn: `idle`, `running`, or `waiting`
  with the ids of the questions that the turn waits on. It holds the
  texts of the person that the harness can lack, each with whether it
  was written; each question that is open, or whose answer the harness
  has not read, with its reply and whether its answer was written; and
  the stop. A new run is `idle`. One function, `apply`, changes the
  state by one fact, and no other code changes it:
  - `text` keeps the text, `reply` gives its open question the reply,
    and `stop` keeps the stop.
  - `wrote` marks each text and each answer of its ids as written. From
    `idle`, the turn runs when it marked one. From `waiting`, each
    question of its ids that has its reply leaves the wait, and the
    turn runs when no question is left. A turn that runs stays running.
  - `question` and `turnEnded` drop each text and each answer that was
    written: the turn read them. Then `question` keeps its question:
    with `inTurn` the turn waits for it, else the turn runs.
    `turnEnded` makes the turn `idle`.
  - `withdrawn` drops its questions, and they leave the wait. A turn
    that waited runs when no question is left.
  - `active` makes the turn run.
  - `resume` makes a turn that waited `idle`, and a turn that runs
    stays running. No text or answer counts as written: the new process
    of the harness did not get them.

  So a send that Claude Code gets while it waits on its question does
  not end the wait: Claude Code reads it after the answer. A second
  write of a text that a turn read marks nothing, and starts no turn.

  A run waits for the person when its turn is `idle`, no question is
  open, and each text and answer was written. The script of the tests
  takes a send only then; Claude Code and Codex take one at any time. A
  run takes a reply while its question is open, so a reply to a
  question that was withdrawn changes nothing. The script writes to no
  harness: at its start, at a resume and at each step that takes a send
  or a reply, it records `wrote` for each text and answer that the run
  keeps, as an adapter writes them.

- **The writes.** Each event of a session that has not ended goes into
  `queue` with `last`, in one transaction with its facts and with the
  row of its run when the row changed. A `question` gives `question`, a
  `turnEnded` gives `turnEnded`, and each other event except a `taken`
  and an `ended` gives `active` while the turn is `idle`. An `ended`
  deletes the row in the same transaction, and the facts of the run
  with it. A forward of a start, a send, a reply or a stop stores its
  `taken` with the fact of the forward: `text` for a start or a send,
  `reply` or `stop`. A send or a reply that the session does not take
  gets its `taken` alone. Then the forward goes on to the session. The
  row is written when it changes: with the `taken` of a start, when the
  harness gets its own session, when a harness process starts, with its
  process id and start time, with the event of the script that moves
  its step, with a `resume`, and when the mark of a pause changes: with
  the `taken` of a pause, a continue, a send or a stop, and at a welcome
  that names the run in `pausedSessions` (ADR 0019). A `wrote`, a `withdrawn` and a
  `resume` go in a transaction of their own. The Servo applies a fact
  and stores it in the same hold of the lock that a forward takes.

  At a `turnEnded`, its transaction deletes each earlier fact of the run
  except the facts that the state still keeps: the `text` of each kept
  text, the `question` and the `reply` of each kept question, and the
  `stop`. Applied again, the facts left and the `turnEnded` give the
  same state. So the facts of a run hold only what a resume needs, also
  while a question stays open, and the fact of a text of the person
  leaves `servo.db` at the first `turnEnded` after a turn read it.

  An ack and a welcome delete the events up to their number. `servo.db`
  is the truth: a `servo.db` that does not open stops the start of the
  Servo, and a write that fails stops the Servo with the error. No
  write follows a failed one, so the next start goes on from the last
  commit.
- **The start of the Servo.** It reads `last`, the queue, the runs and
  their facts. It applies the facts of each run to its state in the
  order of their `seq`. A fact that this build cannot apply stops the
  start: a fact that does not decode, of a kind that this build does not
  know, or of a known kind with the field of that kind missing. For
  each run, the Servo stops what the old Servo left of its session, as
  it stops a harness, after an `[INFO]` line: SIGTERM, and SIGKILL
  `termWait` (1 s) later. That is the group of the recorded process, when
  a process with that id has the recorded start time, and each group that
  holds a process that inherited the mark of the session, but the group
  of the Servo and a group with a process from outside the session
  (ADR 0012). The
  old groups are no children of this Servo, so the Servo checks with
  signal 0 until they are gone. When one is still there
  `termWait` after its SIGKILL, the Servo logs a `[WARN]` with the
  session, and with the process id of a harness that ran, and goes on. The start time comes from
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
  turn and its count, the fact `resume`, and the first message. So a
  send, a reply or a stop that the core held while the Servo was down
  reaches a run after its decision. Then the harness of each run that
  resumes runs in a goroutine of its own, with the folder, the trees
  and the process (`resume.go`).
- **A welcome of another core**, as after a new `core.db`: that core
  knows no session of the store. The Servo stops each harness with no
  event, deletes the runs with their facts and the queue, logs a
  `[WARN]` with their counts, keeps the new id, sets `last` to 0, and
  closes the connection. Its next hello lists no session and no `last`.
- **A resume.**
  - A run whose stop was taken does not resume. It ends as done when it
    waits for the person, else as cancelled.
  - A restart cuts the turn of a run whose turn is `running`
    (`factState.cut`). A turn that waits inside itself for the answer
    to an open question is not cut, as a turn of Claude Code, and the
    script at a question step. Codex never waits so: its question ends
    its turn, and its model can work on after it. A send that the Servo
    took but did not write cuts no turn: no harness had it. The count
    below and the first message of a resume use this one rule. The
    resume of a cut turn within 60 s of the last such resume of the
    same run adds one to the count of the run, and a later one sets the
    count to 1. Each cut resume counts, also one whose first message
    did not go. At 3 the run ends as failed: "Magos restarted this
    session 3 times within a minute each, and stopped it".
  - Each run that does not end gets the fact `resume`, with its row. A
    turn that waited inside itself becomes `idle`: the new process of the
    harness waits for a user message. So a question that stays open
    hides no later cut turn: a later turn that asks a question, gets its
    answer and works on is cut by the next restart. The `wrote` of the
    first message makes the turn run. A kill after `resume` and before
    that `wrote` leaves the turn as the resume left it, and the next
    start sends the same message. A send after the resume starts a turn
    that the next restart cuts.
  - A run whose harness has no session yet starts again as at its
    start, with its prompt and then the sends that it kept. Claude Code
    gets a new session id: it refuses a `--session-id` that an old
    process can have made.
  - Else the harness resumes in the folder of the session, with new
    trees of its skills and plugins (ADR 0017). A folder that is gone
    ends the session as failed. Claude Code gets `--resume <harness id>`
    in place of `--session-id`. Codex gets `thread/resume` with the
    thread id, the same `approvalPolicy`, `sandbox`,
    `developerInstructions` and model as `thread/start`, and
    `excludeTurns: true`. The script goes on from its next step, and
    after a turn step at any text that the run keeps.
  - The first message of a resume is a user message. It starts with the
    text of a cut turn when the turn was cut: "Magos restarted this
    session, and your last turn was cut. Before you do a step again,
    check what you already did, such as a commit, a push, a pull request
    or a comment. Then go on with the task." The texts that the state
    holds come after the line "Before the restart these messages came for
    you. Some of them can be in your history already:", in the
    order of their facts: each text at its `text`, and the answer of
    each call whose questions all have their replies at its last
    `reply`. So a send that corrects an answer comes after it. The parts
    are joined with a blank line. A run with neither part gets no
    message.
  - An open question stays open. Claude Code lost the call that waited, so
    until the answer each message to it, as the text of a step, ends with a
    line that says so: else it would ask again or choose the answer itself.
    When each question of its call has its
    reply, the answer goes to the harness as a user message, in the form
    that Codex gets.
  - A resume that the harness refuses ends the session as failed.
  - A paused run does not resume at a start of the Servo. A `continue`
    or a send of the person resumes it in the same way, once its last harness is gone,
    and with two differences: the text of a cut turn says that the
    person paused the session, and the resume does not count for the
    limit of 3 (ADR 0019, `pause.go`).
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
- **The stops of the processes.** The stop of a harness and the stop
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

- Each session with old processes adds up to two `termWait`, 2 s, to the
  start of the Servo, one run after the other.
- `servo.db` can hold a login as clear text, as `core.db` can, and a
  copy of it carries the login (ADR 0006).
- A tool call that a restart cut gets no result in the thread: the
  harness gives none for it after the resume.
- Known limits:
  - The old harness of a killed Servo ends after its turn, or when the
    next start of the Servo stops its group, up to about 10 s later, as
    launchd starts a killed Servo again within 10 s. Its steps in that
    time reach no thread: they are in the history of the harness
    session, and the message of a cut turn tells the agent to check
    what it did.
  - A kill between the start of a harness process and the write of its
    process id leaves a harness with no record. The next Servo stops it
    by the mark of its session.
  - A process group whose leader is gone is stopped at a start only when
    one of its processes shows the mark of its session: macOS hides the
    environment of its own programs, as `/bin/sh`.
  - A crash of the Servo after it emitted the end of a session and before
    it stopped the processes of it leaves them: the session has no run
    any more.
  - An old group that is still there `termWait` after its SIGKILL, as a
    process in uninterruptible sleep, gets no longer wait: its run
    resumes beside it.
  - A kill after the prompt went to Claude Code and before the Servo
    read its first `init` line starts the session again with its prompt
    and a new session id, with no text of a cut turn. The old process
    can do its first steps until the next start stops it.
  - A line that the harness wrote and the Servo read but did not store
    is lost. The gap is one transaction long.
  - An adapter records `wrote` after it gives the line to the writer of
    stdin. A kill between the two leaves the text or the answer
    unwritten in the state: the resume sends it again, and when it
    started the turn, the restart cuts no turn and the agent gets no
    message of a cut turn. The gap is one transaction long.
  - A text of the person or of a step can reach the resumed session twice:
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
  - A welcome of another core deletes the rows of the runs before their
    harnesses stop. A kill of the Servo in those seconds leaves a
    process that no start stops.
  - A later build whose schema makes a field of `Start`, `Question`,
    `Reply` or an event body required can refuse the JSON in
    `servo.db`. Then the Servo does not start until a migration of that
    build rewrites it; ADR 0003 raises the protocol version for such a
    change.
  - A fact that this build cannot apply, as a fact of a kind that a
    later build added, refuses `servo.db`: the Servo does not start, as
    for a schema of a later build.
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
`internal/servo`, `facts_test.go` checks `apply` over lists of facts:
the cut rule, the wait for the person, the first message and its order,
and the end of a stop (`TestFacts`), that the facts left after a trim
give the same state (`TestFactsTrimGivesTheSameState`), and the JSON of
each kind and the facts that this build refuses (`TestFactJSON`,
`TestFactKnown`). `store_test.go` checks the store and its mode 0600;
`TestFactsGoWithTheirWrite`, `TestTrimKeepsWhatTheStateKeeps`,
`TestEndedDeletesTheFacts`, `TestResetDeletesTheFacts` and
`TestUnknownFactRefusesTheStore` check the facts in the store;
`TestQueueSurvivesARestart`, `TestNumbersRunOnAfterARestart`,
`TestTakenAndItsReplyGoTogether`, `TestFailedWriteStopsTheServo`,
`TestNoWriteAfterAFailedWrite` and `TestWelcomeOfAnotherCoreDropsTheRuns`
check the writes; `resume_test.go` checks the resume, the first message
and the order of its texts, the decision at the first welcome, the stop
and the trim, the crash loop, a restart before the first message
(`TestRestartBeforeTheFirstMessageSendsItAgain`), the size of the facts
of a long run (`TestFactsStaySmall`) and a harness that a signal
stopped; `procstart_test.go` checks the start time, the stop of an old
group, and that the start stops it before it empties the trees;
`TestClaudeResumeArgs` and `TestCodexResumeRequests` check the command
line and the requests of a resume; `TestClaudeCases` and
`TestCodexCases` replay the recorded resumes of each harness; and
`TestEventThatDoesNotDecodeEndsItsSession` checks the decode. In
`internal/sqlite`, `TestOpenTakesThePathAsItIs` checks the open of a
path with `?`, `#` or `%`. In `internal/core`,
`TestManyWaitingForwardsReachTheServo` checks the forwards in turns.
