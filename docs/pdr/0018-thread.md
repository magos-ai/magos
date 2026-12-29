# 0018 What the thread shows in M1

- Status: accepted
- Level: feature
- Date: 2026-11-27

## Updates

- 2026-12-28 #15: Decision, Options considered, Revisit when and Links. Was: "A question from a session shows as a card with its options, the Recommended mark and a free-text answer (#4, #15).", "The thread shows it read-only: each tool call on one line, its output folded (#9, #15).", "The harness's own log of the session can be opened from the thread too.", "A message can carry images, such as a pasted screenshot (#15)." and "The UI of the thread is designed: the look may change then."
- 2026-12-18 #14: Decision. Was: "goes wrong (#14)."
- 2026-12-25 #151: Decision. Was: "Terminal in its worktree".
- 2026-12-29 #41: Decision. Added: the line of a step and its page.

## Decision

- The page of a task shows its talk, live: the messages of the person,
  the texts of the agent, and each question with its answer. The actions
  between two texts are one line, the one that runs or their count, which
  opens to a line for each action (#15).
- A step that the agent starts is one line of the talk, at its place: its
  name, its harness and model, and its state with the time. A click opens
  the talk of the step, one level down, with its brief first and no field
  (#41).
- A text of the agent shows as Markdown. Nothing in it runs or loads from
  the network, and only a web link opens (ADR 0021). What the agent told a
  step shows as it was sent (#41).
- An open question stands over the one field of the page, in the same
  frame, with its options and the Recommended mark. The recommended option
  is picked, so Return alone agrees; the field takes a comment or an answer
  in own words (#4, #15).
- The core keeps the full text of each thread: the messages, each tool
  call and its output (#9). The output shows from #186 on.
- The harness's own log of the session can be opened from the page too,
  from #186 on. The core copies it when it may; when it may not, the app
  loads it from the Servo that ran the session and shows it from there
  (#9).
- A message can carry images, such as a pasted screenshot (#90).
- The id of a session can be copied, and the session opened in
  Terminal in the folder of its task (PDR 0029), as a way out when Magos hangs or a session
  goes wrong (#142).
- The checks and the review verdicts on the merge question come in M2.
- One macOS notification for each question that waits, and a badge on
  the Dock icon. Other events and sounds come later (#16, #36).

## Rests on

- The owner's choice on 2026-11-26 and 2026-11-27 (#40, #53).

## Revisit when

The person reads the output of an action or the log in most tasks, or
misses a question on the page.

## Options considered

- One line for each tool call in the talk: dropped by the owner on
  2026-12-27 (#15). A task has 169 of them in the median, and they hide
  what the agent says.
- A card for each step, a plan with "Run?" and a filter over the talk:
  dropped by the owner on 2026-12-27 (#15), as it showed the inside of
  Magos. The filter comes with #186.
- A field inside the card of a question, beside the one of the page:
  dropped on 2026-12-27 (#15), because one page has one field.

## Links

ADR 0021, #4, #9, #14, #15, #16, #36, #41, #53, #90, #142, #186

## Checked

- 2026-11-28 #9: in M1 the harness log of a session has one path. The
  core copies none (Q-1): a client fetches the log, in parts, from the
  Servo that ran the session, as it fetches a file. With no Servo, the
  fetch gets `unavailable`, and the thread from the core still opens.
  An answer to a choice carries the chosen options and a comment.
  `TestTwoProcesses` and the tests of the core and the Servo show it.
- 2026-12-02 #16: the app posts one notification for each question of a
  waiting session, and the Dock badge counts the open questions, while
  the app runs.
- 2026-12-04 #10: a Claude Code session gives the thread the steps of
  its main agent; the steps of a sub-agent stay in the harness log of
  the session. A turn can start with no message, as when a background
  task ends: the session shows as working again. A stop while the
  session waits for the person after a turn ends it as done; any other
  stop ends it as cancelled. The recordings of `TestClaudeCases` show
  it.
- 2026-12-17 #11: a question of Codex is a message of the session with
  its questions, and the thread shows each as a card. The answer goes
  to Codex as the next user message, once each question of the message
  has its reply: one line `<question>: <label>` for each, and the
  comment as `Note: <comment>`. Codex runs each sub-agent in a thread of
  its own: its steps stay in the harness log, and the end of a turn of
  the main thread is held while a sub-agent works, so the session does
  not show as waiting for the person while a sub-agent works. The
  recordings of `TestCodexCases` show it.
