# 0019 A task is folded from the log, and its steps share a folder of the Servo

- Status: accepted
- Date: 2026-12-25

## Updates

- 2026-12-26 #165: Consequences. Was: "until a `git worktree repair`", for a folder at its temporary name whose clone was replaced.
- 2026-12-28 #166: Consequences. Added: the link at the temporary name of a task folder.
- 2026-12-29 #41: Decision, *A step*. Added: its harness, model and effort, and who starts it.
- 2026-12-29 #41: Decision, *The pause*. Was: "A `Continue`, or a send to that session, resumes the run as after a restart (ADR 0018), once the old harness is gone. An answer to an open question is kept and wakes nothing."

## Context

Until #151 each session stood alone, and each session of a repository
ran in the one clone of that repository (ADR 0012). The reviewer of a
work did not see the files that its author left, two works on one
repository saw the files of each other, and the app showed two sessions
with no link. A stop ended a session for good.

What the person sees is PDR 0029. No flow is part of Magos (PDR 0027):
the core and the Servo know a task, a step, a folder and a repository,
and no issue, branch name, pull request or review.

## Options considered

For the place of a task in the core:

- The task folded from the log: chosen. An old session becomes a task
  with no migration, and the case files compare the two folds.
- A table of tasks beside the log: dropped. It is a second truth beside
  the entries, and ADR 0009 keeps the runs in the log.

For the folder and the branch:

- The folder from Magos, the branch from the process that works in it:
  chosen by the owner on 2026-12-24. Magos needs no name of a branch.
- The folder and the branch from Magos, with the name in the dispatch:
  dropped. The name must exist before the work, and a process with its
  own rule for names leaves the first branch empty.
- The folder left to the process, with one mark on the sessions:
  dropped. The second step does not find the files of the first.

For the folder of a repository:

- A git worktree of the clone: chosen. git refuses to remove one with
  uncommitted files, and refuses one branch in two folders.
- A full clone for each task: dropped. It downloads the repository for
  each task, and a process that looks for a worktree makes one inside it.

For the stop of a task:

- A pause that keeps each session, on the resume of ADR 0018: chosen by
  the owner on 2026-12-25. The person can stop by mistake, to spend no
  limits, or to plan again.
- A stop that ends each step: dropped by the owner the same day. The
  person could not come back to the talk.

## Decision

We will fold a task from the log, and give all its steps one folder of
the Servo.

- **The task.** Its id is the id of its first session. `Dispatched.task`
  is on each step, also on the first. A session with none is from an
  older build: it shows as a task with one step, and takes no second
  one. The protocol has no list of tasks: a client groups the sessions,
  with `taskSummaries` of `MagosProtocol`, which also gives the status.
  The name of a step is free text that no code reads. Magos sets no
  order of steps, and two steps can run at once.
- **A step** takes the place, the repository and the Servo of its task,
  and names its harness, and a model and an effort when it needs them. The
  agent of the task starts it (ADR 0022).
  The core refuses a dispatch that names others, and a step of a paused
  task. It reads the grants and the skills of the place again for each
  step. It refuses each dispatch to a Servo with no `Hello.tasks`: an
  older Servo would run two tasks in one clone.
- **The entries of one task.** `ReadTask` gives them, up to the last
  number of the log at the time of the request, each as a `TaskEntry`,
  and then the result. Later entries come in the stream.
- **The folder.** A step runs in `<servo data>/sessions/<task id>`, mode
  0700. The first start that finds no row in the table `tasks` of
  `servo.db` makes it, and writes the row once the folder is whole. With
  no repository it starts empty. With one, the Servo fetches the default
  branch of the address in the start, not of a remote that a step can
  change, into the ref `refs/magos/base` of the clone, and adds a
  worktree at that
  commit with no branch (a detached `HEAD`), under a temporary name that
  it then moves. A git command that fails ends the step as failed: a
  silent start on old code is worse. A folder with no row stays as it is
  and gets its row, as it can hold work. A row whose folder is gone ends
  the step as failed: a task never gets a second folder. This git runs
  through `runCommand` and not through `gitRunner`, which reads the
  mirrors of the library: `gitRunner` turns off the filters of a
  repository, as those of LFS.
- **The locks.** One lock for each task holds while its folder is made,
  checked or removed, and one for each clone holds around git in it.
- **The pause.** `PauseTask` stores `taskPaused`, and `paused` for each
  step that has not ended, in one transaction; `ContinueTask` stores
  `taskContinued` and `continued` in the same way. Each stores its entry
  also when the task is in that state already, so a resend never undoes a
  newer command. `paused` is a flag
  beside `status`, as a new value of `Status` does not decode in an
  older app. The Servo marks the run as paused in its row and ends the
  harness as its own stop does: with no event, and the run stays. A
  `Continue`, or a send of the person to that session, resumes the run as
  after a restart (ADR 0018), once the old harness is gone. An answer to an
  open question and the message of a step are kept and wake nothing: both
  folds leave the session paused. `Welcome.pausedSessions` names the
  paused sessions, so a pause made while the Servo was away starts no
  harness. `Cancel` still ends one step for good, also when a pause comes
  after it.
- **The removal.** The Servo looks after each welcome, after each change
  of the setting or of the paused tasks and once an hour, only while it
  is connected. `Welcome.pausedTasks` and the message `pausedTasks` give
  it those tasks, also the ones with no step that runs. It
  removes a folder
  when all hold: the task is not paused; its last session, and its last
  pause, ended longer ago than the setting says; it has a repository; git shows no changed
  and no untracked file; no other worktree is inside it; and `HEAD` is
  on a branch, or at a commit that a branch holds. A file whose changes
  git is told to hide keeps it too. Else it stays, and
  the log says why. The commits and the branch stay in the clone. The
  folder moves to a temporary name first. There the Servo checks it once
  more, and then the row of the task gets its mark, unless a step, a pause or a
  new setting came first. With no mark the folder moves back, with one
  its files go, also after a kill, so a later step finds no half folder.
  `git worktree remove` deletes in place, and can leave one.
- **The setting** `keepTaskDays` is in the last row of the table
  `settings` of `core.db`: 7 by default, 0 for always, at most 365. Each
  change adds a row with the id of its command, so a resend never undoes
  a newer choice. The core sends it
  to each Servo and, in the welcome, to a client.

## Consequences

Good:

- A step on another harness reads what the last one left, also a file
  with no commit, and two tasks on one repository share no file.
- A log of an older build needs no migration.
- The pause has no second way to stop and resume a harness.

Bad:

- The tasks of one repository share its clone: a stash, the local
  branches and the git config are common to them. git allows a branch in
  one folder only.
- The clone is not disposable: when a person deletes it, the task folders
  of its repository stop working, and commits with no push are lost.
- A task whose steps nobody ends keeps its folder. So does a task with a
  submodule that was checked out: git refuses to move it.
- When the git folder of the clone is not in `repos`, and the note of git
  is broken or names another data folder, a step of the task can fail, and
  a folder whose removal is called off stays at its temporary name. A copy
  of the data folder can share that note, so the person decides: the error
  gives the command. A folder at its temporary name also waits for the
  person when the clone was replaced by one whose `.git` is a file: the
  error gives a command that joins the folder to its git folder only when
  the note of git is the absolute path of this folder. On each other note
  the person decides between a `git worktree repair` and a move back with
  no git data.
- The Servo cannot tell a clone that a person moved from a deleted one, nor
  a backup from the clone. The note of git in a moved clone can still name
  the temporary name of a task folder, and a `git worktree prune` there would
  drop the git data of the task. So a link to the task folder is at that name
  after a removal that is called off, and when the git folder is gone. It
  stays until the Servo removes the folder. The cost: a `git worktree repair` in the
  moved clone can join the worktree in the place of the task to that clone,
  also one that a person put there. No commit goes, and a repair in the other
  repository joins it back. The Servo removes the link when it sees such a
  worktree, but it does not see each one. The link does not help a relative
  note, as git writes with `worktree.useRelativePaths`, nor against a kill in
  the moment before it is made, or after a removal takes it away. A build
  from before #166 takes the link for a removal that stopped: each step of
  the task then fails, and a prune can drop its git data.
- A folder takes the space of its build for as long as the setting keeps
  it. Files that git ignores go with the folder.
- Two steps that write at once in one folder can overwrite each other.
- A pause cuts a turn in the middle of a command, and what the command
  did outside the folder stays done.
- Claude Code deletes its own sessions after a time, 30 days by default.
  A step that was paused for longer ends as failed when it goes on.
- A step goes only to the Servo of its task. M3 looks at this again.
- A new `core.db` starts with 7 days, also when the old one had always.

## Invariants

I-11, added: no Go code outside the tests names a skill set.

## Confirmation

The case files `hand-task-with-two-steps.json` and
`hand-task-paused.json`, which both folds pass. In `internal/core`,
`tasks_test.go`, `read_task_test.go` and `settings_test.go`. In
`internal/servo`, with a real git and a local remote,
`worktree_test.go`, `sweep_test.go` and `pause_test.go`. In
`packages/protocol`, the tests of `taskSummaries`. The check of I-11.

On 2026-12-25, with the real harnesses: Codex read a file with no commit
that Claude Code left in an earlier step, and a second task on the
repository did not have it. A `kill -9` of the Servo in that step
brought it back. A pause in a turn of each harness stopped both, also
over a restart of the core and the Servo, and after it each one named
the word that it was told before.
