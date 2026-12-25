# A task with steps that share one folder (#151)

- Date: 2026-12-25
- Issue: #151 Keep a task in the core apart from its sessions, with
  steps that share one folder and branch
- Status: approved by the owner on 2026-12-25

## The start of the feature

**Problem:** The owner cannot give one piece of work to two harnesses.
The reviewer does not see the files that the author left, and the app
shows two sessions with no link between them.

**Touches:**

- `packages/protocol/schema.json`: `Dispatch`, `Dispatched`, `Start`,
  `Session`, `Hello`, `Welcome`.
- `apps/magos/internal/protocol/fold.go` and
  `packages/protocol/Sources/MagosProtocol/Fold.swift`: one session for
  each dispatch.
- `apps/magos/internal/core/commands.go` `check`, and
  `apps/magos/internal/core/store.go` `after`, which reads the whole
  log from a number.
- `apps/magos/internal/servo/folder.go` `sessionDir` and `checkFolder`,
  and `clone.go` `cloneDir`: one clone for all sessions of a repository.
- `apps/magos/internal/servo/extensions.go` `lockSource`: a lock by key
  whose wait ends with the session, to use again.
- `apps/mac/Sources/Magos/Window/AgentInspector.swift`,
  `Sessions/SessionRow.swift`, `Tray/TrayMenu.swift`: a session shown as
  a task. `Settings/AppSettings.swift`: the Settings window.

## The product report

The full depth: two readers, Opus and Codex, each with a web search. The
owner keeps Fable for the first review of a spec.

**Verdict:** do it (both), in a narrower form (Opus)

**Why:**

- `Done when` of M1 asks for steps "in one folder and branch" and for
  three tasks at once. #15, #41 and, through them, #17 wait for this.
- Every session of a repository gets the same clone
  (`apps/magos/internal/servo/folder.go:18`).
- The model is cheap to change now: `core.db` of the app on the owner's
  Mac held 0 sessions on 2026-12-24.
- One folder for an author and a reviewer is what bb documents
  (https://getbb.app/guides/orchestrate-coding-agents).

**Rests on:** a process stays in the folder that Magos gave it. Checked
on 2026-12-25 in a linked worktree with a detached `HEAD`, the folder of
this design, of a throwaway clone. Claude Code, with a set of
development skills that makes worktrees, made its branch in the given
folder and no second worktree. Then Codex saw that branch and the
uncommitted file in the same folder.

**Touches decisions:** ADR 0012 ("The clone is disposable" gets false),
ADR 0008 (new fields of a session), PDR 0006 (it still puts the plan in
M2; the owner moved #41 to M1 on 2026-12-24).

## The owner's decisions

- 2026-12-24: Magos makes the folder, and the process that works in it
  makes the branch.
- 2026-12-24: how long a folder stays after its task is a setting, as
  Magos is a general platform.
- 2026-12-25: no flow is built into Magos. The person can connect other
  skills, change a process, and use a connector as a source or as a
  target. No skill set, as craft, is part of the logic of Magos.
- 2026-12-25: a stop of a task is a pause. Everything stays as it is and
  nothing runs: the talk, the logs of the harnesses, the decisions and
  the files. The person comes back to the same talk and goes on. The
  person stops a task by mistake, or to spend no limits now, or to plan
  the steps again or write the specification again.
- 2026-12-25: the person always talks to one agent, the one that started
  the task, as the agent of a project. It runs the task, and the harness
  sessions of the steps are its hands. The person comes back through the
  project: its agent, and the tasks in the panel on the right.
- 2026-12-25: the panel shows the open tasks always, and under them the
  finished tasks for the days of the setting. Then a finished task is
  only on the page of all tasks (#106, which the owner moved to M1). So
  one setting holds for the panel and for the folder.

## Goals

- A task holds steps. Each step is one harness session.
- All steps of a task work in one folder that no other task uses.
- The state of a task comes from its steps.
- The person can pause a task and go on later in the same sessions.
- A client gets the tasks at connect, and reads the entries of one task
  apart.
- Each session in an old log shows as a task with one step.
- The folder of a finished task goes after a time that the person sets.

## Non-goals

- The page of a task (#15), the pick of a repository (#89).
- The plan, the start of the next step, a fallback, the pick of a model
  and the cost (#41).
- Files that move between two computers (M3).
- Several repositories in one task. `Dispatch.repository` stays one
  optional value, and a later optional field can add others (#89).

## Anti-goals: no flow in the code

- The protocol, the core and the Servo know a task, a step, a folder and
  a repository. They know no issue, branch name, pull request, review,
  specification or merge.
- The name of a step is free text that Magos shows and never reads. No
  code branches on it.
- Magos sets no order of steps and no count of them. Two steps of one
  task can run at once: who starts a step decides that.
- A task needs no repository. A task that reads mail and writes a report
  is the same task, with an empty folder in place of a checkout.
- A connector gets no role in a task. A step reads from a connector and
  writes to one through its tools. A repository is the one resource that
  Magos itself turns into a folder, by the clone address of its
  connector (ADR 0009).
- A new invariant keeps this. I-11: no Go code outside the tests names a
  skill set. Check: grep `[Cc]raft` in `apps/magos` except
  `apps/magos/AGENTS.md` `apps/magos/.golangci.yml`
  `apps/magos/internal/core/extensions_test.go`
  `apps/magos/internal/servo/claude_codex_review_test.go`. The grep
  guards the one name that is likely to slip in; a review guards the
  rule.

## Approaches

1. **The folder from Magos, the branch from the process.** Chosen. The
   Servo makes a git worktree with no branch (a detached `HEAD`) at the
   newest default branch. Magos needs no name of a branch.
2. The folder and the branch from Magos, with the name in the dispatch.
   Dropped: the name must exist before the work, and a process with its
   own rule for names leaves the first branch empty.
3. The folder left to the process, with one mark on the sessions.
   Dropped: the second step does not find the files of the first.

For the place of a task in the core:

1. **The task folded from the log.** Chosen: an old session becomes a
   task with no migration, and the core and the app keep one rule each,
   which the case files compare.
2. A table of tasks beside the log. Dropped: a second truth beside the
   entries, and #8 already keeps runs out of tables.

For the folder of a repository:

1. **A git worktree of the clone.** Chosen: git refuses to remove one
   with uncommitted files, and refuses one branch in two folders.
2. A full clone for each task. Dropped: it downloads the repository for
   each task, and a process that looks for a worktree would make one
   inside it.

## The model

- The id of a task is the id of its first session.
- `Dispatched.task` is on each step that this build starts, also on the
  first, where it is the id of its own session. A session with none is
  from an older build: it shows as a task with one step, and takes no
  second step, as its files are not in the folder of a task.
- A task has no list of its own in the protocol. A client groups the
  sessions by their task: the title, the place and the repository are
  those of the first session. One function of the package
  `MagosProtocol` does it, so that the iPhone app (#26) gets it too. The
  core needs no status of a task.
- **The status**, by the first line that holds:

  | The steps | The task |
  |---|---|
  | The task is paused, and each step has ended or is paused | paused |
  | One waits with an open question and has not ended | `waiting` |
  | One is `starting` or `working` | `working` |
  | The last one started is `failed` or `lost` | that status |
  | One is `waiting` | `waiting` |
  | Each one has ended | the status of the last one started |

- **The pause.** A pause of a task stops the harness of each step that
  has not ended, and keeps its session. The task takes no new step until
  it goes on. Then each paused step goes on in its own harness session,
  with its whole talk.
- A message wakes only the session that it goes to. The person writes to
  the agent of the task, so that agent answers in a paused task while no
  step runs, and the two can talk over a new plan. The protocol does not
  know which session is the talk of the agent: #15 and #41 decide how the
  agent runs, as a harness session or in another way. An answer to an
  open question wakes nothing: it is kept, and the session gets it when
  it goes on.
- **The end of a task.** A session of a real harness does not end after
  its turn: it waits for the person until a stop (ADR 0012). So a task
  ends when each of its steps is ended with `Cancel`, by the person or,
  with #41, by the plan. A step that a new plan drops ends in the same
  way, and the others stay. Magos never guesses that a task is finished.
- A new step in a task whose steps have all ended makes it work again.

## The protocol

Each new field is optional, within v1 (ADR 0003). An older peer skips a
new message or body.

- `Dispatch.task`: the task that gets the step. `Dispatch.step`: the name
  of the step, at most 100 characters.
- `Dispatched.task`, `Dispatched.step`, and `Start.task`.
- `Session` gets `task`, `step`, `project`, `connector`, `repository`,
  from `Dispatched`; `paused`; and `taskPaused`, on the first session of
  a task. They are flags beside `status`: a new value of `Status` would
  not decode in an older app.
- `PauseTask {id, task}` and `ContinueTask {id, task}`. The bodies
  `TaskPaused {command}` and `TaskContinued {command}` have the first
  session as their session, so a read of the task gives them.
- The bodies `Paused {command}` and `Continued {command}` in the session
  of each step, and the forwards `Pause {id, session}` and
  `Continue {id, session}` to its Servo. Both folds clear `paused` at a
  `continued`, a `sent` and an `ended`.
- `ReadTask {id, task, after}` asks for the entries of the sessions of a
  task with a number above `after`. The core answers with one
  `TaskEntry {id, entry}` for each, in their order, and then the
  `CommandResult`. The client merges them with its stream by the number,
  once it has the page of a task (#15).
- `Settings {keepTaskDays}`, `ChangeSettings {id, settings}`, and
  `Welcome.settings`, for a Servo and for a client that asks for the
  overview. The core keeps the id of each `ChangeSettings`, so one that
  comes again undoes no newer choice. After a change, the core sends
  `Settings` to each Servo. A
  second client sees it at its next connect, as with the workspaces
  (ADR 0009).
- `Welcome.pausedSessions` and `Welcome.pausedTasks`, for a Servo, and
  the message `PausedTasks {tasks}` to it after a change of the second
  list.
- `Hello.tasks`: a Servo says that it makes the folders of tasks
  and takes a pause.

## The core

- A dispatch with a task is refused:
  - when the task does not exist, is from an older build, or is paused.
    A pause of a task from an older build is refused too;
  - when it names a place or a repository other than the task's. With
    none, it takes those of the task;
  - when it names another Servo than the one of the task: the folder is
    not there. With none, it goes to the Servo of the task. M3 lifts
    this rule, and no stored value rests on it: each session names its
    Servo.

  The grants and the skills of the place are read again for each step.
- Every dispatch to a Servo with no `Hello.tasks` is refused: "update the
  Servo". An older Servo would run two tasks in one clone, and two steps
  of a task with no repository in two folders, with no word. The app
  brings the core and the Servo in one build.
- `PauseTask` stores `taskPaused` with the id of the command, and one
  `paused` for each step that has not ended, each with a command id of
  its own, in one transaction of the store. So a crash leaves a whole
  pause or none. `ContinueTask` does the same with `taskContinued`, and
  one `continued` for each paused step. A Servo that is away gets them at
  its next connect, from `pending`, as a stop today. A pause of a paused
  task pauses each step that a message woke. It stores its entry also with
  none, as `ContinueTask` does for a task that is not paused: else a resend
  would run as a new command, and could undo a newer one. A pause is refused when the connected
  Servo of a step has no `Hello.tasks`: it would skip the pause, and the
  harness would work on.
- A task can be paused between two steps, with none that runs. It stays
  paused, and shows so, until it goes on.
- `Cancel` stays: it ends one step for good, also a paused one.
- `ReadTask` runs apart from the reader of the connection, in pages, and
  waits for room in the queue of its client, as the stream does. A new
  index on the session and the number of an entry serves it. It ends at
  the last number of the log at the time of the request: each later
  entry comes in the stream.
- The setting is the last row of a new table `settings` in `core.db`.
  `keepTaskDays` is 7 by default, and 0 means always. The core refuses a
  value below 0 or above 365.

## The Servo

**The folder.** Each start with a task runs in `<servo data>/sessions/<task
id>`, mode 0700: the path of a session with no repository today.

- With no repository, the folder starts empty.
- The first start that finds no row makes the folder, whichever step it
  is: so a task whose first start failed at the fetch can go on.
- With a repository, that start makes it a worktree of the clone:
  1. clone the repository, when there is no clone (`cloneDir`);
  2. ask the address of the start, not a remote of the clone, for its
     default branch (`git ls-remote --symref`), and fetch that branch only,
     into the ref `refs/magos/base`. A fetch of every branch can fail for
     good, as when `feat` became `feat/x` on the remote. A step can change
     the remotes, and its git can hold their refs. When `origin` has that
     address, `origin/<branch>` moves to the commit too, and a failure of
     that gives one line of the log;
  3. detach the `HEAD` of the clone, when no older run works in it, so
     that a task can switch to the default branch;
  4. `git worktree add --detach` at the fetched commit, under a temporary
     name in `sessions`, and then `git worktree move` to the folder.

  So a folder of a task that exists is whole, and Magos never removes one
  because it looks cut. After a kill of the Servo, its git can still write
  for some seconds: it writes into the temporary folder, which the next
  start of the Servo removes.

  A git command that fails ends the step as failed with its last line: a
  silent start on old code is worse. Only step 3 and the move of
  `origin/<branch>` can fail with no harm: it
  gives one line of the log. The commands run as the clone does
  (`runCommand`, with its environment), with a limit of 2 minutes, and
  not through `gitRunner`: its `attr.tree` turns off the filters of the
  repository, as those of LFS.
- A row in a new table `tasks` of `servo.db` is written once the folder
  is whole: the task, its connector and repository, the time since no
  session runs in it, and whether the folder is removed.
- A folder with no row stays as it is and gets its row: a kill came
  between the two, or `servo.db` was lost, and then the folder can hold
  work.
- An empty repository has no commit to start from: the step ends as
  failed, and says so.
- A row whose folder is gone ends the step as failed, also at a resume
  whose harness has no session yet. The Servo never makes a second folder
  for a task that has a row.
- A start that finds the row takes the folder as it is, and fetches
  nothing.
- A run from an older build has no `Start.task`, and keeps its folder.

**The locks.** One lock for each task holds while its folder is made,
checked or removed. The removal reads inside it whether a run of the task
exists: a start that comes later waits for the lock, and finds the folder
removed. One lock for each
clone holds around git in the clone. Both are the lock by key of
`lockSource`.

**The pause.** It uses what ADR 0018 built: a stop of the Servo ends a
harness with no event and keeps the run in `servo.db`, and the next start
resumes it.

- A `Pause` marks the run as paused in its row, in one transaction with
  the `taken`, and ends the harness as a stop of the Servo does. The
  session stays live in the hello, so the core does not call it lost.
- A `Continue`, or a send, takes the mark away and resumes the run as
  after a restart: `--resume` of Claude Code, `thread/resume` of Codex.
  It waits until the harness that the pause stops is gone. After a crash
  of the Servo, the stop of the old harness is the one of ADR 0018, with
  its known limits.
- The person can pause a task while the Servo is away. The Servo resumes
  its runs at the first welcome, before it gets a `Pause`. So it first
  marks each run of `Welcome.pausedSessions` as paused: no harness starts,
  and no limit is spent.
- A turn that the pause cut goes on with one message: "The person paused
  this session, and your last turn was cut. Files can have changed since
  then. Before you do a step again, check what you already did, such as a
  commit, a push, a pull request or a comment. Then go on with the
  task." A send that woke the step comes after it, under the line "The person sent
  these messages. Some of them can be in your history already:". A step that waited for
  the person waits again, with no message.
- A resume after a pause does not count for the limit of 3 quick
  restarts.
- A step that was paused before its harness had a session, as during the
  clone, starts again with its prompt.
- A stop of a paused run ends it at once, as `done` when it waited for
  the person, else as `cancelled`.

**A restart.** A step that ran resumes in the folder of its task. A
paused step stays paused.

**The removal.** The Servo looks after each welcome, after each change
of the setting and once an hour, and only while it is connected: the
setting can change while it is away. It removes a folder when all hold:

- its task is not paused (`pausedTasks`): a paused task keeps its folder
  for any time, also with no step that runs. The days count again from the
  end of the pause, which `servo.db` holds. A pause that starts and ends while the Servo is
  away does not count;
- each session in it has ended, for the days of the setting. The time starts
  in the transaction that ends its last session, for any cause, as a stop
  or a failure, or that drops the runs at a welcome of another core;
- it has a repository. A folder with none can hold the only copy of a
  result, so it stays;
- `git status` shows no changed and no untracked file, with
  `status.showUntrackedFiles=normal` given on the command line: the
  config of the person can hide untracked files. A file that git is told
  to take as unchanged, or to skip while it is there, keeps the folder
  too: git shows no change of it;
- no other worktree is inside it, of any repository: no file `.git`
  below its top whose git folder holds a `commondir`. A process can make
  one under an ignored path, and git does not show it. A clone and a
  submodule have no `commondir` and do not count: `apps/mac/.build` holds
  two of each, from its Swift packages. When the git folder is gone,
  nobody can tell, and the folder stays;
- `HEAD` is on a branch, or is a commit that a branch, a remote branch or
  `refs/magos/base` holds.

It moves the folder to `sessions/.remove-<task id>` with `git worktree
move`, so that nothing that names its path writes into it any more, and
checks it once more there. Then it notes the removal in the row,
under the lock that a step, a pause and a setting take too: when one of
them came first, or git shows work, the folder moves back. Only a process
that already works inside the folder can still write there after the last
check. After the mark, the Servo detaches the `HEAD` of the folder, so
that its branch is free, deletes the files, and then removes this one
worktree from the list of git. It never runs `git worktree prune`, which
drops the git data of each folder that a person moved. The row decides
after a kill too: the next look, or the next step of the task, moves the
folder back when the row has no mark, and the next look removes the rest
when it has one. The folder moves back with a plain rename: `git worktree
move` puts it inside a folder that a process made in its place. A folder
with files in that place stops the move, and the next step fails with both
paths.
`git worktree remove` can stop half way and leave a folder that is no
repository. When git refuses the move, the folder stays, and the log gets
one line. The commits and the branch stay in the clone.
Files that git ignores, as a build or an `.env`, go with the folder.

A new step in a task whose folder is removed ends as failed: "Magos
removed the folder of this task, as no step ran in it for 7 days", with
the days of the setting.

## The app

The app starts no task yet: that comes with #15. It shows what the core
holds.

- The Tasks section of the inspector shows the open tasks of the agent,
  those with a step that has not ended or with a pause: first those that
  wait for the person, then those that failed, then those that work, then
  the paused ones, and the newest first in each group. No time takes them
  away.
- Under it, the section Finished shows the tasks whose steps have all
  ended, for the days of the setting after the end of the last step, the
  last one that ended first. With Always it shows each one.
- When finished tasks are older than that, the last row is "Show All
  Finished Tasks", and a click shows them in place. #106 puts its page in
  the place of this row.
- A row keeps the look of today. A task whose last step has a name shows
  it before the state: "Review · failed".
- The tray lists the tasks that have not ended, the paused ones too.
- The counts of what waits, the state of an agent and the notifications
  come from the sessions and their questions, as today. A paused step
  does not count as working or waiting, and its questions post nothing. A
  notification opens the task of its session.
- A paused task shows "Paused" as its state, and "paused" in the tray, whose
  state words are lower case today.
- Settings gets a pane Tasks with one pop-up, "Keep finished tasks at
  hand:", with 1 day, 7 days, 30 days and Always. Under it stand two
  lines: "Then a task leaves the panel, and its folder is removed. Its
  talk stays." and "Magos keeps a folder with uncommitted changes." With
  Always, both lines are hidden: nothing leaves and no folder goes. With
  no link to the core, or a core that sends no settings, the pane shows
  one line
  with the reason in place of the pop-up. A value that is none of the
  four shows as its number of days.
- The buttons that pause a task and go on come with its page (#15), and
  the words "stop" in its talk with the tools of an agent (#41). Until
  then only the protocol has them.

## What changes for the person

Two tasks on one repository no longer share files. A task starts from
the newest default branch, not from the state of an old clone.

## Known limits

- A task whose steps nobody ends keeps its folder, paused or not.
- Claude Code deletes its own sessions after a time, 30 days by default
  (`cleanupPeriodDays`). A step that was paused for longer ends as failed
  when it goes on. The files and the thread in Magos stay, and a new step
  can go on from them.
- A pause cuts a turn in the middle of a command. What the command did
  outside the folder, as a push, stays done.
- A full clone that a process makes under an ignored path goes with the
  folder, as the other ignored files do.
- The tasks of one repository share its clone: a stash, the local
  branches and the git config are common to them.
- Git allows one branch in one folder. Two tasks cannot both switch to
  the default branch, and a task cannot switch to a branch that the
  folder of another task still holds. Git names that folder in its error.
- When the person deletes a clone by hand, the task folders of its
  repository stop working, and commits that were not pushed are lost.
- Two steps that write at once in one folder can overwrite each other.
- A build in a task folder can take 2.6 GB, as `apps/mac/.build` does on
  the owner's Mac, for as long as the setting keeps it.
- Git refuses to move a worktree with a submodule that was checked out,
  so such a folder stays.
- A new `core.db` starts with 7 days, also when the old one had Always.

## The documents

- A new ADR, "A task is folded from the log, and its steps share a
  folder of the Servo", with the pause.
- ADR 0012, *Decision* and *Consequences*: the folder of a session, and
  the clone that is not disposable. ADR 0008: the fields of a session.
  ADR 0018: the new table of `servo.db`, and the resume after a pause.
- A new PDR, "A task has steps in one folder": the status, the pause, the
  removal and its setting. PDR 0026: the open and the finished tasks of
  the panel. PDR 0006: the plan of one task comes in M1.
- `docs/ARCHITECTURE.md`: the codemap, the data folder, I-11.
- #142 gets its answer: Terminal opens the folder of the task.

## Tests

- The case files for both folds: an old session, two steps, a pause
  and the ways out of it.
- The function that groups the sessions, in Swift: one case for each line
  of the status table, as an author who waits and a review that failed.
- The panel: the order of the open tasks, an old open task that stays, a
  finished task before and after its days, Always.
- The core: each refusal; the pause and the way on with 0, 1 and 2 steps
  that run, a resend, and a Servo that is away; `ReadTask` with an entry
  that comes during the read.
- The pause in the Servo, for Claude Code and Codex: during a turn, at an
  open question, after a turn, during the clone; a `Continue` before the
  old harness is gone; a send and an answer to a paused step; a restart
  while paused; a pause that comes while the Servo is away starts no
  harness; a stop while paused.
- The Servo, with a real git and a local remote: two tasks of one
  repository see no file of each other; a second step sees an
  uncommitted file; the base is new after a push to the remote; the
  remote has `feat/x` in place of `feat`; a failed fetch; an empty
  repository; a folder with work and no row; a filter of `.gitattributes`
  runs; a task switches to the default branch.
- The removal: one case for each condition, with a task that was paused
  between two steps, with the hidden untracked
  file and a nested worktree of the same and of another repository, a
  clone and a submodule of a build tool that do not count, and a start
  during it.
- The resume of a second step in the folder of its task, in
  `internal/servo` with the fake harness: the script of
  `TestTwoProcesses` has no folder.

## Acceptance

On one Mac, with the real harnesses: two tasks on one repository at once.
In the first, Claude Code leaves an uncommitted file, and Codex in the
next step reads it; the second task does not see it. A `kill -9` of the
Servo during the second step brings it back. A pause during a turn of
each harness ends its process; after a restart of the Mac app and the
Servo the task is still paused; then it goes on, and the agent names what
it was told before the pause.

## Left to the builder

The names of Go and Swift files, the split into files, the texts of the
other refusals, and the order of the commits.
