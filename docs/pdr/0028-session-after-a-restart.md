# 0028 What a session does after a restart

- Status: accepted
- Level: feature
- Date: 2026-12-18

## Decision

- After a restart of the Servo, for any cause, as a new build of the
  app, a reboot of the Mac or a crash, each session that had not ended
  comes back in the state that it had, for Claude Code and for Codex.
  The person does nothing.
- A turn that the restart cut goes on by itself. Magos sends the agent
  one message: "Magos restarted this session, and your last turn was
  cut. Before you do a step again, check what you already did, such as
  a commit, a push, a pull request or a comment. Then go on with the
  task."
- A question that waited still waits in the app, and its answer reaches
  the resumed session.
- A session that waited for the person after a turn still waits.
- Each text that the person sent reaches the session, also when the
  harness did not read it before the restart. A text can reach the
  session twice, and the message of the resume tells the agent so.
- A session that the person stopped before the restart ends: as done
  when it waited for the person, else as cancelled.
- When restarts cut the turn of a session 3 times, each within a minute
  of the last, the session does not resume. It ends as failed, with the
  text "Magos restarted this session 3 times within a minute each, and
  stopped it". A session that waits for the person never ends so.
- A resume that the harness refuses ends the session as failed.
- A restart can still lose a little, in short gaps: ADR 0018 names each
  case.
- The thread shows no line that says that Magos resumed the session
  (#15).
- A harness that ends by itself while the Servo runs still ends its
  session as failed (#143). The copy of the id of a session, and its
  open in Terminal, are #142.

## Rests on

- The owner's decisions on 2026-12-18, in the design of #14.
- A new build of the app registers its LaunchAgents again when the
  helper changed, and so stops the Servo
  (`apps/mac/Sources/Magos/Helper/Helper.swift:38-50`). The owner merges
  5 to 9 pull requests on an active day.
- `claude --resume` and `thread/resume` of Codex bring back a session
  that a kill cut during a Bash call or a command: 5 of 5 for each
  harness, on Claude Code 2.1.352 and on Codex 0.179.0, in #14.
- `claude --resume` can fail with "No messages returned" after a kill
  during a tool call
  (https://github.com/anthropics/claude-code/issues/18880).

## Revisit when

A resumed session does a step again that the person did not want, as a
second push or a second comment, or fewer than 4 of 5 restarts of a
harness come back with the right state.

## Options considered

- The Servo sends the agent a message, and the work goes on: chosen by
  the owner on 2026-12-18.
- A card "Continue?" through a question: dropped, as the person taps
  once for each session after each build.
- The session waits for the person: dropped, as the task stands until
  the person sees it.
- The session ends as lost, as before #14: dropped, as the person
  starts the task again by hand after each build.

## Links

ADR 0006, ADR 0012, ADR 0018, PDR 0002, PDR 0018, #14, #15, #17, #142,
#143

## Checked

- 2026-12-18 #14: `TestTwoProcesses` kills the Servo while a session
  waits after its turn, and while a session has an open question and an
  event with no ack: both sessions end as done. The recordings of
  `TestClaudeCases` and `TestCodexCases` resume a session that a
  restart cut during a Bash call or a command, one with an open
  question, and one that waited. A tool call that the restart cut shows
  no result in the thread: the harness gives none for it after the
  resume.
