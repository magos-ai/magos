# The facts of a run: design

Issue: #14. Branch: `feat/14-resume-runs-after-crash`, on top of
`564cc83`. It replaces the part *A run* of
`2026-12-18-resume-runs-design.md` and of ADR 0018.

## Why

The Servo keeps the state of a run as flags that its code changes in
8 places: `Idle`, the `Waits`, `Wrote` and `Order` of each question,
the `Wrote` and `Order` of each text, `Stopped`. A resume reads these
flags to find what the harness did before the restart. Each round of
the review found new wrong results in them: 3 in round 1, 3 in round
2, 2 in round 3, and 2 more from Codex. A patch for each one adds a
flag or a rule to the 8 places. The owner chose on 2026-12-19 to
replace the flags with a journal of facts in this pull request.

## Approaches

- **A journal of facts, one function to read it:** chosen by the owner.
  Each run keeps the facts in the order they came. One pure function
  `apply` changes the state of the run from one fact, and it is the
  only code that changes that state. The state at a load is the facts
  applied in order. The order of the texts comes from the journal. The
  core folds its log the same way (`internal/protocol/fold.go`,
  `core.addEntry`); its `Folder` takes the entries of the core, not
  these facts, so the Servo has its own fold.
- **Patch each flag:** declined. It is what the rounds did, and each
  round found new holes.
- **Ask the harness for the truth:** not now. Codex can give the turns
  of a thread at `thread/resume` (not measured yet), but Claude Code
  keeps them only in its own file, whose format is no contract.

## The facts

A table `facts (session, seq, fact)` in `servo.db`, with
`REFERENCES runs(session) ON DELETE CASCADE`: one row for each fact,
`fact` as JSON, `seq` in the order of the facts of the session. The
`ended` of a run and a welcome of another core delete the facts with
their rows. Only `servoStore` touches the table; `facts.go` holds no
SQL.

| Fact | When | Fields |
| --- | --- | --- |
| `text` | the start (its prompt), and a send that the Servo takes | id, text |
| `reply` | a reply that the Servo takes | the reply |
| `stop` | a stop that the Servo takes | |
| `wrote` | an adapter put a message or an answer on the stdin of the harness | ids, maybe none |
| `question` | the harness asked | the question, `inTurn` (`asksInTurn`) |
| `withdrawn` | Claude Code took its call back (`control_cancel_request`) | the ids of its questions |
| `turnEnded` | the harness ended its turn | |
| `active` | another event of the harness while the turn is `idle` | |
| `resume` | the Servo resumes the run | |

A fact goes in the transaction that writes its cause: a `text`,
`reply` or `stop` with its `taken`, a `question`, `turnEnded` or
`active` with its event, a `wrote`, a `withdrawn` and a `resume` in a
transaction of its own. The Servo applies a fact and stores it in the
same hold of `s.mu`; a write that fails stops the Servo, as today, so
no code reads the state after it. An event that gives no fact writes no row of the run,
but an event of the script that moves its step writes the row with
it: the cost "each event writes the row of its run" of ADR 0018 goes.

The kinds and their fields are a stored contract: a later build adds a
kind and never changes one. A build that finds a kind it does not know
refuses `servo.db` and does not start, as for a schema change (a known
limit of ADR 0018).

At each `turnEnded`, the store deletes each earlier fact of the run but
the facts of what the state still keeps: the `text` of each kept text,
the `question` and `reply` of each kept question, and `stop`. Applied
again, the facts left and the `turnEnded` give the same state. So the
journal holds only what a resume needs, as the design of 2026-12-18
asks, also while a question stays open, and no text of the person stays
after the harness read it.

## The state

`apply(state, fact)` keeps:

- `turn`: `idle`, `running`, or `waiting` with the ids of the questions
  that the turn waits on inside itself. A new run starts `idle`;
- the texts that the harness can lack, in the order of their facts,
  each with "written";
- the questions, each with its reply and "written";
- `stopped`.

| Fact | Effect |
| --- | --- |
| `text` | the text is kept |
| `reply` | the question gets its reply; the order of its call is the order of its last reply |
| `stop` | `stopped` |
| `wrote` | each text and answer of ids is written. From `idle`, `turn` = `running` when it marked one. From `waiting`, the answered ids leave the wait, and `turn` = `running` when no id is left. `running` stays |
| `question` | the texts and answers written are read and go; the question is kept; when `inTurn`, `turn` = `waiting` with its id added, else `running` |
| `withdrawn` | the questions go; their ids leave the wait, and from `waiting`, `turn` = `running` when no id is left |
| `turnEnded` | the texts and answers written are read and go; `turn` = `idle` |
| `active` | `turn` = `running` |
| `resume` | `waiting` becomes `idle`, `running` stays; no text or answer counts as written |

So a send that Claude Code queues while it waits on its question does
not end the wait: Claude Code reads it after the answer. A second
write of a text that a turn read marks nothing and starts no turn.
The script of the tests has no stdin: at its start and at each resume
it records `wrote` of each kept text and each answer, as Claude Code and
Codex write them again in the first message.

A run **waits for the person** when `turn` is `idle`, no question is
open, and no text or answer is unwritten. The script takes a send only
then; claude and codex take one at any time. The harness of a run takes
a reply while its question is open.

## The decision

Under `s.mu` inside the first welcome, as `564cc83` does:

- `stopped`: the run ends as done when it waits for the person, else as
  cancelled.
- A turn is cut when `turn` is `running`. The count of quick resumes
  and the time of the last cut one stay in the row of the run, with the
  rule of today: a resume of a cut turn within 60 s of the last one adds
  one, a later one sets 1, and at 3 the run ends as failed. Each cut
  resume counts, also one whose first message did not go: a Servo that
  dies 3 times in a minute is the loop that the guard is for.
- Else the Servo appends `resume`. A run whose harness has its own
  session gets a first message: the text of a cut turn when cut, then
  `sentText` and the kept texts and the answers of the calls whose
  questions all have replies, in the order of the journal. The open
  calls stay open. A run whose harness has no session yet starts again
  as ADR 0018 says: its prompt, then its kept sends, and for Claude Code
  a new session id. The script goes on from its step.

A kill after `resume` and before the `wrote` of the first message
leaves `turn` as the resume left it: the next start sends the same
message. So no row says `idle` while the turn of a resume message
runs. A stale open question does not hide a cut turn: the wait belongs
to the turn that asked, and a resume ends it.

## What stays

- `564cc83`'s decision at the first welcome, and its `url.URL` in
  `internal/sqlite`.
- The row of a run keeps the start, the harness id and whether the
  harness has its own session, the process id and its start time, the
  step of the script, and the count and time of quick resumes.
- An adapter records `wrote` when it puts the line on the channel of
  stdin, as today. A kill between that and the commit of the fact is a
  known limit, one transaction long.
- The rule of what a turn reads: a text or an answer is read at the
  first `question` or `turnEnded` after its `wrote`. The known limits
  that come from it stay.

## What goes

`runState` and its flags, `markWrote`, `dropWritten`, `endWaits`,
`next`, `busy()`. The known limit of a withdrawn question goes: its
reply now changes nothing, as it does in a live session, and its wait
ends. A send that the Servo took but did not write no longer makes a
cut turn: no harness had it. `0001_runs.sql` gets the table: no build
outside this branch has `servo.db`; a `servo.db` of an earlier build of
this branch must be deleted by hand.

## Tests

A table test of `apply` and of the decision over lists of facts, with
at least these cases:

- the stale question: `question(Q1, inTurn)`, `resume`, `text(S)`,
  `wrote(S)`, `question(Q2, inTurn)`, `reply(Q2)`, `wrote(Q2)`: cut;
- the resume message: `question(Q, inTurn)`, `reply(Q)`, `resume`,
  `wrote(Q)`: `running`, and with no `wrote`: not cut, the answer goes;
- the order: `question(Q)`, `turnEnded`, `reply(Q)`, `text(S)`: the
  answer, then S;
- a send during a question: `question(Q, inTurn)`, `text(S)`,
  `wrote(S)`: not cut, S goes;
- a stop with a text unwritten: `turnEnded`, `text(S)`, `stop`:
  cancelled; `text(P)`, `stop`: cancelled; `turnEnded`, `stop`: done;
- the script: `turnEnded`, `resume`, `wrote(P)`: `idle`; a script killed
  after a step that took a send, with steps `turn, text, file, turn`,
  waits for a new send at its second turn;
- a withdrawn question: `question(Q, inTurn)`, `withdrawn(Q)`: cut;
  `question(Q, inTurn)`, `turnEnded`, `withdrawn(Q)`: not cut;
- the delete at a `turnEnded`: an open question and a later text stay,
  the texts that a turn read go, and the facts left give the same state.

The tests of today stay. The ones that expect a cut from a send or a
reply that was taken but not written change: no harness had it.
`TestTurnAfterAQuestionIsCut` and the cut cases of `resume_test.go`
near lines 264 and 330 restart after the write of the send, and
`TestResumeKeepsTheOrderOfTheTexts` expects no cut text.

## Docs

ADR 0018: *The store* (four tables), *A run*, *The writes*, *A welcome
of another core*, *A resume*, the cost of the writes, the known limits
(the withdrawn question goes; a fact of an unknown kind), and
*Options considered* (the flags, and the facts kept whole until the
run ends). `ARCHITECTURE.md`: the line on `runs.go`. The spec of
2026-12-18 gets a line that this design replaces its part *A run*.
