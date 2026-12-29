# 0008 A client gets the overview of the sessions at connect

- Status: accepted
- Date: 2026-12-02

## Updates

- 2026-12-03 #8: Decision. Was: "`Hello.overview` asks for it.", before ADR 0009 added `Welcome.workspaces`.
- 2026-12-03 #81: Decision. Was: "A `Session` carries what the list shows: its title, the first line of the prompt, cut at 100 scalars; the model; the time of its start and of its end."; the welcome had no list of the Servos.
- 2026-12-18 #37: Decision. Was: no `Welcome.connectors`.
- 2026-12-06 #104: Decision. Was: "and its workspace, which both folds take from `Dispatched.workspace`", and "for the workspaces of ADR 0009 in `Welcome.workspaces`."
- 2026-12-18 #94: Decision. Was: "the address of the web page of a path, and `list` when the core can fetch the paths of one".
- 2026-12-25 #151: Decision. Was: no field of a task, and no `Welcome.settings`.
- 2026-12-29 #41: Decision, the title of a session. Was: "its title, the first line of the prompt, cut at 100 scalars;".

## Context

The Mac app connects to the core for the first time in #16. It shows
the state of every session: in the window, the tray, the Dock badge and
the notifications. Until #16, a client with no cursor read the whole
log, and the core folded its whole log at each start, with a copy of
the list of sessions at each entry (ADR 0003). The log only grows.

The measure, on a copy of the module outside the repository, on
2026-12-02, on the owner's Mac:

| What | Entries | Sessions | Time |
|---|---|---|---|
| Go `Fold` | 10,000 | 100 | 31 ms |
| Go `Fold` | 100,000 | 1,000 | 1.3 s |
| Go `Fold` | 1,000,000 | 1,000 | 10.7 s |
| The start of the core (`load`), tool results of 1 KiB | 100,000 | 1,000 | 2.2 s; the read of SQLite alone 0.36 s |
| Go fold in place, with a map by id | 1,000,000 | 10,000 | 57 ms |
| Swift `fold`, release | 100,000 | 1,000 | 2.4 s |
| Swift decode of the lines (71 MB) | 100,000 | | 0.68 s |

The cost is the copy of the list of sessions at each entry, not the
read. In place, the fold costs about 5 % of the read.

The same measure on the branch of #16, in the same sitting as `main`:

| What | `main` | #16 |
|---|---|---|
| The start of the core, 100,000 entries and 1,000 sessions | 2.29 s | 0.37 s (the read alone 0.36 s) |
| `BenchmarkFold`, 100,000 entries over 1,000 sessions | | 6.8 ms |
| Swift, release: decode a welcome of 1,000 waiting sessions, each with one open question and a step of 100 scalars (0.8 MB) | | 12 ms |
| Swift, release: decode and fold 1,000 entries into it | | 42 ms |

## Options considered

- The overview at connect: a client asks for it in its hello, and the
  welcome carries the overview and the number of the last entry that it
  holds. The stream starts after that number. Chosen.
- The whole log at each connect, with a fast fold: about 1 to 1.5 s for
  100,000 entries in the app, and 10 s and 700 MB for a million; the
  app's start grows with the log.
- A cursor and an overview on the app's disk: a fast start, but a second
  copy of the state that can disagree with the core, and a reset path
  for when it does.
- For the Servos online (#81), the app reads only the entries
  `servoConnected` and `servoLost`, with no list in the welcome.
  Dropped for `Welcome.servos`: the overview does not say which Servos
  are connected, and the stream starts after the welcome, so at connect
  the app cannot tell an idle runner from no runner.

## Decision

We will send the overview of the sessions in the welcome to a client
that asks for it. This adds to the hello, the welcome and the cursors of
ADR 0003: a client that does not ask gets what ADR 0003 says.

- `Hello.overview` asks for it, and for the workspaces of ADR 0009 in
  `Welcome.workspaces`, each with its main agent and the agents of
  each of its projects. The core reads it only in the hello of a
  client; it then does not read the cursor, and `reset` is false.
- `Welcome.overview` is a copy of the overview of the core, and
  `Welcome.stored` is the number of the last entry that it holds. The
  core reads both and registers the stream under one lock, so no entry
  falls between them. The stream starts with entry `stored + 1`; the
  client checks that each entry has the next number, and connects again
  at a gap.
- The core folds in place, with a map from a session to its place
  (`protocol.Folder`), and copies the overview only for a welcome.
- A `Session` carries what the list shows: its title, the first line
  of the prompt, cut at 100 scalars, until `TaskNamed` gives the task a
  name (ADR 0022); the model; the time of its start
  and of its end, and its workspace and its agent, which both folds
  take from `Dispatched.workspace` and `Dispatched.agent` (a session of
  a dispatch with none has none). Its task, the name of its step, its
  project, its connector and its repository come from `Dispatched` too,
  and `paused` and `taskPaused` say that it, or the task that it
  started, is paused (ADR 0019).
  The Go fold and the Swift fold give the same overview on each case
  file.
- `Welcome.servos` is the list of the Servos that are connected now, in
  the order of their ids. The core sends it with the overview, and a
  core with none sends `[]`. So an app can tell an idle runner from no
  runner at connect. Like each new field, it is optional.
- `Welcome.connectors` is the list of the connectors of the core
  (ADR 0009), with the texts of their form, the address of the web page
  of a path, the addresses of the web pages of a commit and of a tag,
  which make each commit id and tag of a skill or a plugin a link in
  the app, and `list` when the core can
  fetch the paths of one (ADR 0003), and with no clone address and no
  command. The core sends it with the overview, as `Welcome.servos`. An
  app that gets none, from
  an older core, offers no Connect….
- `Welcome.settings` holds the settings of the core, as the days that a
  finished task stays (ADR 0019).

## Consequences

Good: the app starts at any size of the log with one message, and the
start of the core costs about the read of SQLite.

Bad:

- The welcome holds every session and every open question. A welcome of
  1,000 waiting sessions with one question each is 0.8 MB, so it passes
  the limit of 16 MiB of a message near 15,000 to 20,000 sessions. A
  question can take up to `MaxBodyBytes`, so two open questions of 9 MiB
  pass it too; the questions in the log on 2026-12-02 are at most 178
  bytes. Past the limit, the writer closes the connection at each
  connect, and the app gets no overview until the sessions or questions
  leave. The way past it: send only the sessions that have not ended,
  pages, or the questions apart. `clients.go` marks it.
- The overview carries the open questions whole and the first lines of
  the prompts and of the steps. It is a second carrier of the text of a
  thread, beside `entry`, so the filter of #61 covers it too
  (ADR 0006).
- A new field of `Session` is optional, or it raises the version of the
  protocol: an app that is older than the core decodes the overview.

## Invariants

None.

## Confirmation

`TestOverviewAtConnect`, `TestOverviewWhileEntriesCome` and
`TestServosInTheWelcome` in `apps/magos/internal/core/core_test.go`,
and the case files in `packages/protocol/cases/`, which the Go and the
Swift fold both pass.
