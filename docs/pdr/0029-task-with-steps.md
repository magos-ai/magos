# 0029 A task has steps in one folder, and a stop of it is a pause

- Status: accepted
- Level: feature
- Date: 2026-12-25

## Updates

- 2026-12-28 #15: Decision, Rests on and Options considered. Was: no word on a reply and on Finish Task, and "A message to a paused session wakes that session only."
- 2026-12-29 #41: Decision. Was: "a step works; the last step failed or was lost; a step waits; and else how the last step ended."
- 2026-12-29 #41: Decision. Added: a step asks nobody, the name that the agent gives, and the last text of a step in a pause.
- 2026-12-29 #41: Options considered. One option added: the state from the last step.

## Decision

- A task holds steps, and each step is one session of a harness. All the
  steps work on the same files, which no other task sees. A task needs no
  repository: with none, its folder starts empty.
- A task on a repository starts from the newest default branch. Magos
  makes the folder, and the process that works in it makes the branch.
- The person talks to one agent, the one that started the task. The
  sessions of the steps are its hands. A step asks nobody: when it needs an
  answer, it ends its turn with the question, and the agent answers it or
  asks the person. When a question of a step comes all the same, the person
  answers it on the page of the task.
- The agent can name its task, so a task that starts from the number of an
  issue says what it is about.
- The status of a task comes from its steps, by the first of these that
  holds: paused; a question waits for the person; a step works; and else
  the state of its agent. So a step that failed does not make the task
  "Failed" while its agent can go on.
- A stop of a task is a pause. Nothing runs, and everything stays: the
  talk, the logs of the harnesses, the decisions and the files. The
  person goes on later, in the same sessions. A paused task stays for any
  time. A message or an answer of the person to a paused task goes on with
  the task. The last text of a step waits until then.
- A task ends when each of its steps is ended, by the person or by the
  plan. Magos never guesses that a task is finished.
- A task whose agent ended its turn with no question says "Replied". It
  waits for the person until the reply is seen on its page; then it stays
  open and asks for nothing. A question waits until it has an answer.
- Finish Task ends a task that does not work, on its page and on the list
  page, with no second question. A task that replied ends as done, and one
  that is cut or has an open question as cancelled.
- The panel of an agent shows the open tasks always, and the finished
  ones for the days of one setting: 1, 7 or 30 days, or always; 7 by
  default. After those days the folder of the task is removed too. Its
  talk stays.
- Magos keeps the folder when it can hold the only copy of a work: with
  changes that have no commit, with a commit on no branch, or with no
  repository. Files that git ignores, as a build or an `.env`, go with
  the folder.
- Magos sets no steps, no order and no names for them (PDR 0027).

## Rests on

- The owner's decisions on 2026-12-24 and 2026-12-25, in the design of
  #151.
- One folder for an author and a reviewer is what bb documents
  (https://getbb.app/guides/orchestrate-coding-agents).
- A process stays in the folder that Magos gave it. Checked on
  2026-12-25 with Claude Code and a set of skills that makes worktrees:
  it made its branch there, and no second worktree.

- An agent also asks in plain text, with no card: 110 of 1,012 turns in 80
  sessions of the owner in a terminal ended so (#15). So a reply waits
  until it is seen.

## Revisit when

The person looks for a finished task or its files after the days of the
setting, or two steps that run at once overwrite each other's work.

## Options considered

- A stop that ends the task for good: dropped by the owner on
  2026-12-25. The person can stop by mistake, to spend no limits now, or
  to plan the steps again.
- The time that a folder stays fixed in the code: dropped by the owner
  on 2026-12-24, as Magos is a general platform.
- One setting for the panel and another for the folder: dropped, as one
  time is easier to know.
- A reply that waits until the next message or the end of the task: dropped
  by the owner on 2026-12-27 (#15), as each finished work would wait for
  ever.
- The state of a task from its last step: dropped on 2026-12-29 (#41), as a
  task then says "Failed" when the agent took the work on.
- A branch that Magos names: dropped, as each process has its own rule.

## Links

ADR 0012, ADR 0018, ADR 0019, ADR 0022, PDR 0006, PDR 0026, PDR 0027, PDR 0028,
#15, #41, #106, #142, #151
