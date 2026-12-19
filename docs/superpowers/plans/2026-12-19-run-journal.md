# The facts of a run Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the flags of the state of a run of the Servo with a journal of facts in `servo.db` and one pure fold, so that the resume after a restart decides from facts.

**Architecture:** A new file `facts.go` holds the facts, the state that they give (`factState`) and its one mutator `apply`. The store gets a table `facts`, adds the facts of each write in its transaction, trims them at a `turnEnded`, and folds them at a load. The write points of the Servo (forward, number, the adapters, the script, the resume) record facts in place of setting flags.

**Tech Stack:** Go (version of `apps/magos/go.mod`), SQLite through `internal/sqlite` (modernc, no cgo), golangci-lint.

**Spec:** `docs/superpowers/specs/2026-12-19-run-journal-design.md`. It replaces the part *A run* of `docs/superpowers/specs/2026-12-18-resume-runs-design.md`; the rest of that spec and ADR 0018 hold.

## Global Constraints

- Load `craft:go-conventions` before the first edit of a `.go` file.
- Check: `PATH=$HOME/go/bin:$PATH make check-magos` from the root of the repository, at zero issues.
- No new dependency. No `//nolint`; a false finding leaves through its narrowest exclusion in `apps/magos/.golangci.yml`, with a comment.
- Code, comments and commits in English, ASD-STE100 style. No `Co-Authored-By:` trailer. Commit subjects `type: sentence`.
- The repository is public: no private names, paths or data in code, tests or commits.
- The texts stay word for word: `cutTurnText`, `sentText`, `crashLoopText` in `resume.go`. `quickResume` = 60 s, `maxQuickResumes` = 3.
- The fact kinds and their JSON names are a stored contract: `text`, `reply`, `stop`, `wrote`, `question`, `withdrawn`, `turnEnded`, `active`, `resume`.
- `servoStore` in `store.go` is the only code with SQL for `servo.db`; `facts.go` holds no SQL.
- `0001_runs.sql` is edited in place: no build outside this branch has `servo.db`.
- Keep from `564cc83`: the decision of each loaded run under `s.mu` inside the first welcome (`resumeLoaded`), and `url.URL` in `internal/sqlite`.

## Review Focus

1. A Servo killed after the `resume` fact and before the `wrote` of the first message, twice within a minute: each start sends the same first message, and the third quick cut resume ends the run as failed. Test in Task 2.
2. A long session: after 50 turns that each take a send, the facts of the run are only what the state keeps, not 200 rows. Test in Task 2.
3. A stop taken during a turn whose `turnEnded` trims the facts: the stop stays, and the restart ends the run with no resume. Test in Task 2.
4. A `servo.db` that holds a fact of a kind that this build does not know: the start fails with an error that names the kind. Test in Task 2.
5. A reply to a question that Claude Code withdrew: the Servo takes it and it changes nothing, as in a live session. Test in Task 2.

---

### Task 1: The facts and their fold

**Files:**
- Create: `apps/magos/internal/servo/facts.go`
- Create: `apps/magos/internal/servo/facts_test.go`
- Modify: `apps/magos/internal/servo/questions.go` (`questionCall.order` becomes `int64`, the seq of its last reply)

**Interfaces:**
- Consumes: `protocol.Question`, `protocol.Reply`, `protocol.Ended`; `questionCall`, `askedOfQuestion`, `answerText` (`questions.go`); `resumption`, `cutTurnText`, `sentText` (`resume.go`).
- Produces, all in `facts.go`:
  - `type factKind string` with the constants `kindText`, `kindReply`, `kindStop`, `kindWrote`, `kindQuestion`, `kindWithdrawn`, `kindTurnEnded`, `kindActive`, `kindResume` (values: the JSON names of the Global Constraints).
  - `type fact struct { Kind factKind "kind"; ID uuid.UUID "id,omitzero"; Text string "text,omitzero"; Reply *protocol.Reply "reply,omitzero"; Question *protocol.Question "question,omitzero"; InTurn bool "inTurn,omitzero"; IDs []uuid.UUID "ids,omitzero" }` (the strings are the `json` tags) and `func (f fact) known() bool`.
  - `type turn int` with `turnIdle`, `turnRunning`, `turnWaiting`.
  - `type textItem struct { seq int64; id uuid.UUID; text string; wrote bool }`, `type questionItem struct { seq int64; question protocol.Question; reply *protocol.Reply; replySeq int64; wrote bool }`.
  - `type factState struct { turn turn; waits []uuid.UUID; texts []textItem; asked []questionItem; stopSeq int64 }`.
  - Methods on `*factState`: `apply(seq int64, f fact)`, `cut() bool`, `waitsForPerson() bool`, `open(q uuid.UUID) bool`, `keptIDs() []uuid.UUID`, `keep() []int64`, `stopEnd() protocol.Ended`, `resumption() *resumption`.

The old `runState`, `resumeOf` and `callsOf` stay until Task 2: the new names do not clash with them.

- [ ] **Step 1: Write the failing table test `TestFacts` in `facts_test.go`**

Each case is a list of facts; fact i gets seq i+1. A helper folds them into a `factState`. Each case gives `cut bool`, `waits bool` (`waitsForPerson`), `text string` (`resumption().text`, "" for none), `open int` (`len(resumption().calls)`), and for a stop case `end protocol.Ended` (`stopEnd()`). Use `uuid` values for P (the prompt), S, S2, Q, Q1, Q2 and a one-option question as `entryOf` in `resume_test.go` makes them. The cases, from the spec:

| Case | Facts | Want |
| --- | --- | --- |
| new run | `text(P)` | cut false, waits false, text = sentText + P |
| prompt written | `text(P)`, `wrote(P)` | cut true |
| turn ended | `text(P)`, `wrote(P)`, `turnEnded` | cut false, waits true, text "" |
| text unread at a turn end | `text(P)`, `wrote(P)`, `text(S)`, `turnEnded` | cut false, waits false, text = sentText + S |
| stale question | `question(Q1, inTurn)`, `resume`, `text(S)`, `wrote(S)`, `question(Q2, inTurn)`, `reply(Q2)`, `wrote(Q2)` | cut true, open 1 (Q1) |
| resume message written | `question(Q, inTurn)`, `reply(Q)`, `resume`, `wrote(Q)` | cut true |
| resume message not written | `question(Q, inTurn)`, `reply(Q)`, `resume` | cut false, text = sentText + the answer of Q |
| order | `question(Q)`, `turnEnded`, `reply(Q)`, `text(S)` | text = sentText, the answer of Q, then S |
| send during a question | `question(Q, inTurn)`, `text(S)`, `wrote(S)` | cut false, open 1, text = sentText + S |
| stop, text unwritten | `turnEnded`, `text(S)`, `stop` | end cancelled "stopped" |
| stop, prompt only | `text(P)`, `stop` | end cancelled "stopped" |
| stop, idle | `text(P)`, `wrote(P)`, `turnEnded`, `stop` | end done |
| script prompt again | `text(P)`, `wrote(P)`, `turnEnded`, `resume`, `wrote(P)` | cut false, waits true |
| withdrawn while waiting | `question(Q, inTurn)`, `withdrawn(Q)` | cut true, open 0 |
| withdrawn after the turn | `question(Q, inTurn)`, `turnEnded`, `withdrawn(Q)` | cut false, waits true |
| codex question | `text(P)`, `wrote(P)`, `question(Q)` | cut true; with `turnEnded` after it: cut false, open 1 |
| active while idle | `turnEnded`, `active` | cut true |
| cut resume | `text(P)`, `wrote(P)`, `resume` | cut true, text = cutTurnText, sentText, P |

- [ ] **Step 2: Write the failing test `TestFactsTrimGivesTheSameState`**

For each case of `TestFacts` and each `turnEnded` in it at seq T: the facts with seq < T whose seq `keep()` (of the state after T) holds, then the `turnEnded`, then the facts after T, fold to a state equal to the full fold (`assert.Equal` on `cut`, `waitsForPerson`, `resumption()` and `stopEnd()`).

- [ ] **Step 3: Write the failing test `TestFactJSON`**

Each kind round-trips through `protocol.Marshal` and `protocol.Unmarshal` with equal values; `fact{Kind: "later"}.known()` is false, and each constant is known.

- [ ] **Step 4: Run them to see them fail**

Run: `go -C apps/magos test ./internal/servo -run 'TestFacts|TestFactJSON' -count=1`
Expected: FAIL, undefined `fact`, `factState`.

- [ ] **Step 5: Write `facts.go`**

`apply` is the one mutator, pure, and follows the table *The state* of the spec row by row:
- `text`: append a `textItem`. `reply`: the open item of `Reply.Question` gets the reply and `replySeq`. `stop`: `stopSeq` = seq.
- `wrote`: mark each unwritten text whose id is in `IDs`, and each unwritten question that has a reply and whose id is in `IDs`. From `turnIdle`: `turnRunning` when it marked one. From `turnWaiting`: drop from `waits` each id of `IDs` whose question has a reply; `turnRunning` when `waits` is empty. `turnRunning` stays.
- `question`: drop the written texts and the written answered questions (they were read), append the item; `InTurn`: `turnWaiting` with its id added to `waits`, else `turnRunning`.
- `withdrawn`: remove the questions of `IDs` and drop their ids from `waits`; from `turnWaiting`, `turnRunning` when `waits` is empty.
- `turnEnded`: drop the written texts and answered questions; `turnIdle`, `waits` nil.
- `active`: `turnRunning`.
- `resume`: `turnWaiting` becomes `turnIdle` with `waits` nil; each text and question becomes unwritten.

The other methods:
- `cut`: `turn == turnRunning`.
- `waitsForPerson`: `turnIdle`, no question without a reply, no text and no answered question unwritten.
- `open(q)`: an item of q has no reply.
- `keptIDs`: the ids of each text and of each question with a reply, in order.
- `keep`: the seq of each text, of each question and the `replySeq` of its reply, and `stopSeq` when above 0.
- `stopEnd`: `protocol.EndingDone` when `waitsForPerson`, else `Ended{cancelled, "stopped"}`.
- `resumption`: as `resumeOf` in `resume.go` today, with the order of the texts by `seq` and of a complete call by its last `replySeq`; it reads `cut()` for the cut text. The calls group by `CallID` in the order of their first question.

- [ ] **Step 6: Run the tests to see them pass**

Run: `go -C apps/magos test ./internal/servo -run 'TestFacts|TestFactJSON' -count=1`
Expected: PASS.

- [ ] **Step 7: Run the check and commit**

Run: `PATH=$HOME/go/bin:$PATH make check-magos` → exit 0.

```bash
git add apps/magos/internal/servo/facts.go apps/magos/internal/servo/facts_test.go apps/magos/internal/servo/questions.go
git commit -m "feat: add the facts of a run of the Servo and the fold that gives its state"
```

### Task 2: The Servo keeps and reads the facts

**Files:**
- Modify: `apps/magos/internal/servo/migrations/0001_runs.sql`, `store.go`, `servo.go` (the load), `sessions.go`, `link.go` (`number`, `emitStep`), `harness.go`, `claude.go`, `codex.go`, `script.go`, `resume.go`
- Delete: the content of `runs.go` (`runState`, `askedEntry`, `keptText`, their methods); keep the type `run` there.
- Modify tests: `resume_test.go`, `store_test.go`, `claude_test.go`, `codex_test.go`, `script_test.go`, and others that use the old names.

**Interfaces:**
- Consumes from Task 1: `fact`, the `kind*` constants, `factState` and its methods.
- Produces:
  - `run` fields: `start protocol.Start`, `hid string`, `own bool`, `step int`, `pid int`, `since string`, `quick int`, `resume int64`, `state factState`. The row (`runRow`) holds all but `state`.
  - `type storedFact struct { seq int64; fact fact }`.
  - `type runWrite struct { sid uuid.UUID; row *run; end bool; facts []storedFact; trim int64; keep []int64 }`: write `row` when not nil, then delete the row when `end` (the facts go with it by `ON DELETE CASCADE`), then insert `facts`, then, when `trim` > 0, delete each fact of `sid` with seq < `trim` that `keep` does not hold. One DELETE statement for the trim.
  - `func (st *servoStore) numbered(ev protocol.Event, rw *runWrite) error` (nil: the event alone) and `func (st *servoStore) saveRun(rw runWrite) error`.
  - `saved.runs` with `state` folded from the facts in seq order, and `saved.factSeq int64`, the highest seq (0 with none).
  - `servo.factSeq int64`: the last seq that the Servo gave a fact.
  - `session.dirty bool`: the row changed since its last write.
  - `func (s *servo) number(session uuid.UUID, body protocol.EventBody, fs ...fact) bool`.
  - `func (s *servo) record(ses *session, fs ...fact) bool` (the caller holds `s.mu`).
  - `func (r *harnessRun) note(f fact)` and `func (r *harnessRun) withdrawn(ids ...uuid.UUID)`; `wrote(ids...)` records a `wrote` fact; `busy()` goes.

- [ ] **Step 1: Write the failing store tests in `store_test.go`**

- `TestFactsGoWithTheirWrite`: a `numbered` with a row and two facts, then a `saveRun` with one fact; a new `load` gives the run with its state folded from the three facts, and `factSeq` 3.
- `TestTrimKeepsWhatTheStateKeeps`: facts `question(Q)` (seq 1), `text(S)` (2), `wrote(S)` (3), `text(S2)` (4), `turnEnded` (5) with trim 5 and keep `[1, 4]`: the table holds seqs 1, 4 and 5.
- `TestEndedDeletesTheFacts` and `TestResetDeletesTheFacts`: no row of `facts` stays.
- `TestUnknownFactRefusesTheStore`: a row of `facts` with `{"kind":"later"}`; `load` fails with an error that holds `later`.

- [ ] **Step 2: Write the failing Servo tests**

In `resume_test.go`, replace `savedRun(t, dir, st runState)` with `savedRun(t, dir, start protocol.Start, facts ...fact) run`, which writes the row and its facts, and `stateOf` with one that gives `factState`. Then add:
- `TestRestartBeforeTheFirstMessageSendsItAgain` (Review Focus 1): a run whose facts end in `wrote(P)`; restart and kill before the first write of the harness twice (`newHarness` with a fake that exits at once): each start writes the same message, and the third quick cut resume ends the run with `crashLoopText`.
- `TestFactsStaySmall` (Review Focus 2): a script session with 50 turns that each take a send; after the last `turnEnded`, the store holds at most 2 facts of the run.
- `TestStopSurvivesTheTrim` (Review Focus 3): `stop` taken during a turn, then `turnEnded`, then a restart: the run ends, as `stopEnd` gives, and does not resume.
- `TestScriptAfterACutTurnWaitsForANewSend` (the spec's script case): a script with steps `turn, text, file, turn, end` takes a send S at its first turn; the Servo is killed during the file step; after the restart the script does not pass its second turn until a new send comes, and S does not count for it.
- `TestReplyToAWithdrawnQuestionChangesNothing` (Review Focus 5), in `claude_test.go`: a `control_cancel_request` for an open call, then a reply to its question: the reply gets its `taken`, the adapter writes nothing, and the run waits for the person after the `turnEnded`.

- [ ] **Step 3: Run them to see them fail**

Run: `go -C apps/magos test ./internal/servo -count=1 -run 'TestFactsGoWithTheirWrite|TestTrimKeeps|TestEndedDeletes|TestResetDeletes|TestUnknownFact|TestRestartBeforeTheFirst|TestFactsStaySmall|TestStopSurvivesTheTrim|TestReplyToAWithdrawn'`
Expected: FAIL to compile or FAIL on the new names.

- [ ] **Step 4: The store**

Add the table to `0001_runs.sql`, after `runs`, with its comment:

```sql
-- Each fact of a run that a resume needs, in order: fact is its JSON (facts.go).
CREATE TABLE facts (
	seq INTEGER PRIMARY KEY,
	session TEXT NOT NULL REFERENCES runs (session) ON DELETE CASCADE,
	fact TEXT NOT NULL
);
```

Then `runRow` (`start`, `hid`, `own`, `step`, `pid`, `since`, `quick`, `resume`; no `state`), `runWrite`, `numbered`, `saveRun` and `load` as the Interfaces say. A fact whose `known()` is false fails `load` with `read the facts of servo.db: the fact <seq> has the unknown kind "<kind>"`. `reset` keeps its statements: the cascade deletes the facts.

- [ ] **Step 5: The write points**

- `number`: for a session that has not ended, the facts are `fs`, then the fact of the body: `question` with `InTurn: asksInTurn(start)`, `turnEnded`, or `active` for another event while `state.turn` is `turnIdle` (`Taken` and `Ended` give none). Each fact gets `s.factSeq+1` and is applied to `ses.run.state`. An `Ended` sets `ses.ended` and `end`. A `TurnEnded` sets `trim` to its seq and `keep` to `state.keep()` after it. The row goes when `ses.dirty`, which then clears. A write that fails calls `s.fail`, as today. `follow` goes.
- `record`: the same for facts with no event, through `saveRun`; the guards of `change` today (`s.failed`, no session, ended, dropped).
- `forward`: a start makes the run with `dirty` set and numbers its `taken` with `text(prompt)` (id = the start id); a stop with `stop`; a send that the session awaits with `text`; a reply with `reply`. A message that changes nothing numbers its `taken` alone, as today.
- `awaits`: a send when `anytime || state.waitsForPerson()`; a reply when `state.open(q)`.
- `emitStep`: sets `run.step` and `dirty`.
- `harnessRun`: `wrote(ids...)` → `note(fact{Kind: kindWrote, IDs: ids})`; `withdrawn(ids...)` → `note(fact{Kind: kindWithdrawn, IDs: ids})`; `own` changes `run.own` and `run.hid` through `change`; `busy` goes.
- `claude.go`: at `control_cancel_request`, when `c.calls` holds the request, `r.withdrawn(call.ids...)` before the delete; drop the `r.busy()` in `inbox`. `codex.go`: drop the `r.busy()` in `inbox`.
- `script.go`: at its start and at each resume, `r.wrote(<state.keptIDs()>...)` in place of `r.wrote(start.ID)`; `took` checks and records under one hold of `s.mu`: at a turn step, it came when `state.texts` is not empty; at a question step, when no question is open; then it empties the inbox and records `wrote` of `keptIDs`. `waitsForPerson` reads `state.waitsForPerson()`.
- `prepareResume`: a stopped run (`stopSeq` > 0) numbers `state.stopEnd()`; the cut rule and the count with the row fields as today; else `record(ses, fact{Kind: kindResume})` with `dirty` set, so the row (quick, resume, and the new hid of a start again) goes in the same write. Then: the script gets nil; a run with `own` gets `state.resumption()`; else the inbox gets a `Send` of each kept text but the prompt, and a new hid as today. The `writes` and `Idle` code goes.
- Delete `resumeOf` and `callsOf` from `resume.go` and the old types from `runs.go`.

- [ ] **Step 6: Change the tests of today to the facts**

Keep each test and its name. The helpers `entryOf`, `replied` and `waiting` give facts. Per the spec: `TestTurnAfterAQuestionIsCut` and the cut cases of `resume_test.go` that restart right after a forward restart after the `wrote` of the send; `TestResumeKeepsTheOrderOfTheTexts` expects no cut text. `TestResumeOf` moves into `TestFacts` of Task 1 where it repeats it; delete the copy.

- [ ] **Step 7: Run the tests**

Run: `go -C apps/magos test -race -count=1 ./internal/servo/ ./internal/sqlite/ .`
Expected: PASS, with `TestTwoProcesses` in the last package.

- [ ] **Step 8: Run the check and commit**

Run: `PATH=$HOME/go/bin:$PATH make check-magos` → exit 0.

```bash
git add -A apps/magos
git commit -m "feat: keep the facts of each run in servo.db, and resume each run from them"
```

### Task 3: The docs

**Files:**
- Modify: `docs/adr/0018-how-the-servo-resumes-its-runs-after-a-restart.md`, `docs/ARCHITECTURE.md` (the line on `runs.go`, about line 71), `docs/superpowers/specs/2026-12-18-resume-runs-design.md` (one line at the top of its part *A run*)

**Interfaces:**
- Consumes: the code of Task 2 as it is in the tree.

- [ ] **Step 1: ADR 0018**

ADR 0018 was added on this branch: rewrite in place, with no `## Updates` lines. Change *The store* (four tables, with `facts`), *A run* (the row; the facts and their rules, from the spec), *The writes* (a fact in the transaction of its cause; the trim at `turnEnded`; the cost "each event writes the row of its run" goes from *Consequences*), *A welcome of another core* (the facts go with the rows), *A resume* (the cut rule from `turn`; the first message in the order of the facts), *Options considered* (add: the flags of the state, dropped after 10 wrong results in 3 rounds and the read of Codex; the facts kept whole until the run ends, dropped as they keep read texts), the known limits (drop the withdrawn question; add: a fact of a kind that this build does not know refuses `servo.db`), and *Confirmation* (`facts_test.go`, the new store tests). Each sentence must say what the code of Task 2 does; read the code for each one.

- [ ] **Step 2: ARCHITECTURE.md and the spec of 2026-12-18**

`ARCHITECTURE.md`: `facts.go` holds the facts of a run and the state they give; `runs.go` the row of a run. The spec of 2026-12-18: under *A run*, one line: "Replaced by `2026-12-19-run-journal-design.md`."

- [ ] **Step 3: Check and commit**

Run: `PATH=$HOME/go/bin:$PATH make check` → exit 0 (the format of the Markdown is in the check).

```bash
git add docs
git commit -m "docs: describe the facts of a run in ADR 0018 and the architecture"
```
