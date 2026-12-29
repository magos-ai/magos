# Architecture

This file is the map of the code: its parts, their borders, and the
rules that the code keeps. The ADRs in `docs/adr/` record why.

## Bird's-eye view

Magos is one Go program, `magos`, and native apps (ADR 0001). The
program has two roles. `magos serve` is the core: it keeps the
workspaces, the projects, their agents and the grants in SQLite, and
the threads and the runs as the sessions of its log. `magos servo` is a Servo: it runs
the harness sessions, of Claude Code and of Codex, and works
with files. A third command, `magos mcp`, gives the agent of a task its
tools (ADR 0022). The Mac app shows the work to the person, and gives the macOS
capabilities to the core as MCP tools. The core, the Servo and the app
talk through a small versioned control protocol (ADR 0003).

So far the core and the Servo talk through protocol v1, over a socket
in the data folder of the core. The core keeps the log of the sessions
in SQLite (ADR 0005). Beside the log, it keeps the workspaces, their
projects, the main agent of each, and the grants, which a client makes
through commands. Each session of a dispatch that names a place
belongs to the main agent of that place. The
core refuses a dispatch whose repository no grant of its project or of
its workspace covers (ADR 0009). The core also keeps a library of
skills and plugins for each workspace and project, added from a git link
and pinned at a commit; the Servo fetches and inspects a link, and a
Claude Code session gets the items of its place and nothing of the
person's own install (ADR 0017). The Servo runs Claude Code sessions,
isolated from the person's own setup, and Codex sessions, with the
person's own setup of Codex (ADR 0012), and scripted sessions for the
tests. A session is a step of a task: the steps of one task share one
folder, a git worktree when the task has a repository, and the person
can pause a task and go on later (ADR 0019). The first session of a task
is its agent: it starts the other steps, on Claude Code or on Codex, and
gets the last text of each one as a message (ADR 0022). The Servo keeps its runs, and the events that the core
has not acked, in SQLite, and at its start it resumes each run that a
restart cut (ADR 0018). The Mac app
holds `magos` as its helper, and at its start registers the core and
the Servo as two LaunchAgents, so launchd runs them also when the app
is closed (#12). The app connects to the core, gets the overview of the
sessions in its welcome and each new entry after it (ADR 0008). Its
window has three levels (#103): a switcher of the workspaces on top of
a rail, the main agent and the projects of the open workspace on the
rail, and the agents of the open project as tabs. The open agent shows
in the centre, and its tasks, each with its sessions as steps, in an
inspector. The open tasks are in the tray, the open questions on the Dock badge, and each question has a
notification (#16). The window plays the agents' characters of the
built-in theme (ADR 0007) in the Rive runtime, on the rail, the tabs
and in the centre (ADR 0013).

## Codemap

- `apps/`: what is built and installed (ADR 0002).
  - `apps/magos`: the Go program, a Go module of its own. `main.go`
    reads the command and its flags, checks the data folder with
    `datafolder.go`, sets up the log, and runs one role, or the tools of
    an agent. `internal/core`
    is the core, and `internal/servo` is the Servo. In the Servo,
    `harness.go` is the loop of a harness process; `claude.go` and
    `codex.go` are the adapters of Claude Code and Codex, and
    `claude_lines.go` and `codex_lines.go` turn their lines into events;
    `jsonrpc.go` is the JSON-RPC of Codex; `questions.go` holds the rules
    of the questions of both;
    `process.go` starts a harness process with the login `PATH` and
    reads its lines; `marked.go` signals the processes of a session by
    the mark in their environment, which `procenv_darwin.go`
    and `procenv_linux.go` read; `command.go` runs a command in a process group of
    its own; `folder.go` gives the folder of a session, `worktree.go`
    makes the folder of a task, `clone.go` clones its repository,
    `sweep.go` removes the folder of a finished task, `store_tasks.go`
    keeps the row of each folder, and `pause.go` pauses a run and goes on
    in it (ADR 0019); `mcp.go` serves the tools of an agent, with
    `instructions.md`, `mcp_link.go` sends their commands to the core, and
    `models.go` asks the CLI of each harness for its models (ADR 0022);
    `list.go` runs the list command of a
    connector; and
    `script.go` is the scripted harness of the tests. In the core,
    `extensions.go` runs the commands of the library,
    `store_extensions.go` keeps its table, and `inspect.go` forwards an
    inspection to a Servo; `tasks.go` checks a step of a task and pauses
    a task, `steps.go` runs the commands of an agent and gives it the last
    text of a step (ADR 0022), `read_task.go` sends the entries of one, `settings.go`
    changes the settings, and `store_tasks.go` holds the SQL of both. In the Servo, `git.go` runs git in the
    mirrors of the library, and `worktree.go` in a clone and a task folder,
    `extensions.go` keeps the mirrors and writes a tree, `tree.go` reads
    a tree, and `inspect.go` answers an inspection; `store.go` keeps
    `servo.db`, `runs.go` holds the row of a run, `facts.go` holds the
    facts of a run and the state that they give for a resume,
    `resume.go` resumes a run and stops the harness that a killed Servo
    left, and `procstart_darwin.go` and `procstart_linux.go` read the
    start time of a process (ADR 0018).
    The data folder of the Servo holds its `id`, `servo.db`, the `files`
    and the harness `logs` of the sessions, the folders of the tasks
    in `sessions`, the clones of the repositories in
    `repos/<connector>/<path>`, which hold the branches of those folders
    (ADR 0012, ADR 0019), and the mirrors and the trees
    of the library in `extensions`. The core embeds its connectors in
    `internal/core/connectors.json` (ADR 0009). `internal/sqlite` opens
    a SQLite file and runs its migrations, for `core.db` and `servo.db`
    (ADR 0005).
    `internal/protocol` holds the types of the control protocol:
    the program in `cmd/protocolgen` generates `protocol.go` from the
    schema (ADR 0004). Its other files are written by hand: `generate.go`
    holds the doc of the package and its `go:generate` line; `line.go` reads
    and writes one message a line, and gives `MaxBodyBytes`; `name.go`
    gives the name of a message for a log line or an error; `fold.go`
    folds one entry of the log into the overview, in place, with a map
    from a session to its place (`Folder`), and the core keeps the
    state of its sessions with it.
  - `apps/mac`: the Mac app, a Swift package of its own, with the
    `Info.plist` of `Magos.app`, and in `LaunchAgents/` the plists of
    the core and the Servo. `Helper.swift` registers them.
    `Window/MainView.swift` holds the frame of the window: the rail,
    the tab row (`AgentTabs.swift`), the centre (`AgentPane.swift`)
    over a page stack for each agent, the list page of an agent
    (`ListPage.swift`), and the inspector (`AgentInspector.swift`). `WindowPlaces.swift` keeps where the
    window is: the open workspace, the rail item and the tab of each,
    and the page stacks. `Window/RunnersButton.swift` is the runners
    button, which the rail draws. `Workspaces/` holds the rail with its
    switcher, the face of a workspace (`WorkspaceTileFace.swift`),
    which the sheet that makes a workspace draws, the face of an agent
    on a tile (`AgentTileFace.swift`), which the rail and the sheet that
    makes a project draw, the sheet that makes a project
    (`NewProjectSheet.swift`), and `WorkspaceStore.swift`, the
    workspaces of the last welcome, the adds and the removes of grants
    and of skills and plugins, and the open sheet, with the look-ups of
    the sessions of each place in `SessionPlaces.swift` and the agents
    of a workspace or a project in `WorkspaceAgents.swift`. `Library/`
    holds the screens of Magos's library on the settings page of a main
    agent (`AgentSettingsPage.swift`): its sections and rows
    (`LibrarySections.swift`), the sheets of an add, of the contents and
    of an update with its diff, and `LibraryChecks.swift`, which keeps
    the last answer of the check of each item while the app runs. Its
    pure parts, the parse of a source and the links of its versions
    (`GitSource.swift`), the order of versions (`Versions.swift`), the
    counts of a diff (`DiffSummary.swift`), what runs (`Runs.swift`) and
    the groups of the contents (`Contents.swift`), import no SwiftUI.
    `Settings/` holds the Settings window, and the text size of the
    content (`TextSize.swift`): its steps, its one modifier, the grey of
    a secondary line and its commands. Its pane Tasks is `TasksPane.swift`.
    `Characters/` plays the Rive characters: `CharacterTheme.swift`
    loads the built-in theme, whose two files `flame/` links from
    `themes/flame/`, `AgentCharacter.swift` is the view of one
    character, and `Pointer.swift` follows the pointer in the window.
    It also holds the face of an agent on the rail and the tabs, its
    flame or its initials by the setting (`AgentFace.swift`), the pair
    of each slot and of a look that the core keeps
    (`ThemeManifest.swift`), and the state of an agent,
    made from its sessions and from the tasks that ask for nothing
    (`AgentStatus.swift`). `Sessions/` holds
    `SessionStore.swift`, the state of the sessions and of the Servos
    online that the views, the badge and `Notifier.swift` read, and
    which sends the pause and the finish of a task; which replies the
    person has seen (`SeenReplies.swift`); the order, the filter and the
    groups of the tasks (`TaskList.swift`); the words of a task
    (`SessionDisplay.swift`); and its row in the inspector
    (`TaskRow.swift`). `Talk/` holds the talk of a task and what the person
    sends: `Talk.swift` folds the entries of a task into rows and imports
    nothing of the app, `TalkStore.swift` reads those of the open page and
    follows them live, `TaskPage.swift` draws the page with its rows
    (`TalkPane.swift`), the line of a step in them (`StepRow.swift`), the
    page of a step (`StepPage.swift`), its field (`TaskField.swift`) and the open question
    (`QuestionCard.swift`), and `StartField.swift` is the field of the chat,
    with the place of a new task (`StartPlace.swift`).
    `SessionStore+Commands.swift` sends the start, a message and an answer.
    Each text of an agent goes through `MarkdownCleaner.swift` before
    `MarkdownBody.swift` draws it, and the messages to a step show as they
    were sent (ADR 0021). `CoreLink.swift` is its one connection to the
    core, and it gives the answer of an inspection to the library. `Notices.swift` decides which questions `Notifier.swift` posts
    and takes away, apart from the calls to macOS, so that `Tests/` can
    test it. It depends on
    `MagosProtocol`, on RiveRuntime (ADR 0013), and on MarkdownView and
    swift-markdown (ADR 0021). `skills.sh` installs the agent skills for Swift
    work and links them into each Swift folder, `skills-hook.sh` runs
    it from the hooks in
    `.claude/settings.json`, and `skills-test.sh` is their test.
- `packages/`: code that two directories of `apps/` or more use.
  - `packages/protocol`: the schema of the control protocol,
    `schema.json`; sample messages, one a line, in `samples.jsonl`; the
    messages that both sides refuse, each with the field that it misses,
    in `refused.jsonl`; the recorded cases, entries in and state out, in
    `cases/`; and the
    Swift package `MagosProtocol`, with the Swift types generated from
    the schema (ADR 0004) and three files by hand: `Fold.swift`, the
    same fold as `fold.go`, `TaskSummary.swift`, which groups the
    sessions into tasks (ADR 0019), and `LineCutter.swift`, which cuts a stream
    into lines as `line.go` reads them.
- `themes/`: the themes that this repository ships, as data (ADR 0007).
  `themes/flame/` is the built-in theme: its Rive source `scene.rml`,
  `manifest.json`, and the published `characters.riv` and
  `characters.rev`. `themes/flame-test.sh` is its test.
- `docs/`: this file, the ADRs in `docs/adr/`, and `PRODUCT.md`, with
  the decisions of the product in `docs/pdr/`. `docs/superpowers/`
  holds the designs of features in `specs/`, and their plans in
  `plans/`.
- `Makefile`: `make check`, the check of each directory in `apps/` and
  `packages/`, and of the built-in theme, `make signoff` (ADR 0014),
  and `make app`. `signoff-test.sh` is the test of `make signoff`.

## Modules

- **The core:** the package `apps/magos/internal/core`.
- **The Servo:** the package `apps/magos/internal/servo`.
- **The protocol:** `apps/magos/internal/protocol` and `packages/protocol`.
- **The Mac app:** `apps/mac`.

The API of the core and of the Servo is the exported names of its
package. The two know each other only through the control protocol, so
neither imports a package of the other (I-1, I-2). The protocol imports
neither of them (I-8), and neither does `internal/sqlite`, which both
use to open their SQLite file.

In Swift, each target is one module, and a folder inside a target is
no module. A new target or a new local package comes only for a gain
that a folder cannot give: code that the iPhone app (#26) and the Mac
app share, or a part that must build alone. The layout of the Swift
code inside a target is in `apps/mac/AGENTS.md`.

## Layers

In `apps/magos`, `main.go` is the edge: it reads the command and gives
the output. The logic of each role is in its package under `internal/`.
The data layer of the core is the type `store` in `internal/core`, the
only code that touches `core.db`, in SQLite, through sqlx (ADR 0005). The data layer
of the Servo is the type `servoStore` in `internal/servo`, the only code
that touches `servo.db` (ADR 0018), through sqlx too. Both open their
file through `internal/sqlite`.

## Cross-cutting concerns

- **Command output.** Each command of `magos` gives the result first,
  and the next step on its own line. With no command, `magos` prints
  its usage. A command that uses colour shows it only on a terminal,
  and never when `NO_COLOR` is set.
- **Inside a harness session** (ADR 0012). Each harness process gets
  `MAGOS_SESSION`, the id of its session. With it set, `magos serve`
  and `magos servo` take no default folder: `--data` must be given, and
  for the Servo `--core` too. `magos mcp`, which the harness itself starts,
  has no default at all: it takes `--core` and `--session`. So a session in the checkout of Magos does
  not reach the live core by mistake (#13).
- **The data folders** (ADR 0015). Each role takes only a data folder
  of its user that no other user can open. Each folder above it must
  belong to the user or to root, and no other user may write it, but
  for a folder with the sticky bit, as `/tmp`. The role uses the path
  with no symbolic link. The files that magos makes in a data folder
  have the mode 0600, `core.db` and `servo.db` too. The exception is
  `extensions` of the Servo: a file that git marks as executable gets
  0700, and the mirrors keep git's own modes (ADR 0015, ADR 0017).
  After each dial, the Servo reads the user of the process at the other
  end of the socket, and stops on another user.
- **The log** (ADR 0011). The core and the Servo log through the
  standard `log`, with the level first in the text: `[INFO]`, `[WARN]`
  or `[ERROR]`. `main.go` sets it up with lgr, which adds the time and
  writes to stderr, or to the file `log` of the data folder with
  `--log`. The Mac app logs to the unified log through `Logger`, with
  its bundle id as the subsystem, at `.notice` or higher: macOS keeps
  no lower level by default. It logs ids and errors, never the text of
  a thread or of a question.
- **The control protocol** (ADR 0003). A message is one JSON object a
  line, at most 16 MiB. A side never sends a longer line, and closes
  the connection on one. The two sides of a connection must have the
  same version. A side skips a field, a message kind or a body kind
  that it does not know. A side refuses a message that misses a field
  that is not optional in the schema, or gives it as null: the message
  does not decode, the error names the field, and the side closes the
  connection, as on each line that does not decode (#127). The core and
  the Servo log each message kind
  and body kind that they skip, and skip a field with no log line. A
  new field is added within v1 as an optional one, and a peer of an
  older build skips a field that it does not know (ADR 0008). The
  iPhone app (#26) and a remote core (#21) look at this again, with the
  rule of equal versions. Ids are UUIDs, as strings, and the core makes
  UUIDv7. A time is milliseconds since the Unix epoch, by the clock of
  the process that made the event.

## Invariants

- **I-1.** The core imports no package of the Servo.
  Check: grep `magos/apps/magos/internal/servo` in `apps/magos/internal/core`.
  ADR: 0001.
- **I-2.** The Servo imports no package of the core.
  Check: grep `magos/apps/magos/internal/core` in `apps/magos/internal/servo`.
  ADR: 0001.
- **I-3.** The core and the Servo share one file only: the socket of
  the core. Each one keeps its own data folder, and the socket is in
  the folder of the core. Its test: `TestTwoProcesses` in
  `apps/magos/main_test.go`.
  ADR: 0001, 0003.
- **I-4.** Magos never reads, stores or passes the login of a harness
  or of a tool, as `gh` or `git`.
  One exception: the core and the data folder of the Servo keep the
  text of a thread as it is, on the Mac of its session, also a login
  that a session printed in it. Before that text leaves the Mac, the
  filter of #61 takes the logins out.
  Another exception: the Servo reads the environment of the processes of
  the user in memory, to find the mark of a session, and keeps, logs
  and passes nothing of it.
  ADR: 0001, 0006, 0012, 0018.
- **I-5.** Each Servo starts the unmodified CLI of a harness, under the
  login of the person who owns that computer.
  ADR: 0001.
- **I-6.** This repository holds no code of a closed add-on.
  ADR: 0002.
- **I-7.** Everything in this repository is under Apache-2.0.
  ADR: 0002.
- **I-8.** `internal/protocol` imports neither the core nor the Servo.
  Check: grep `magos/apps/magos/internal/(core|servo)` in `apps/magos/internal/protocol`.
  ADR: 0004.
- **I-9.** A theme in this repository holds no script and no shader.
  Check: grep `<(Script|ShaderAsset|CodeFile|LibraryCodeFile|CodeComponent)` in `themes/`.
  ADR: 0007.
- **I-10.** No Go or Swift code names a service; a service is data, as
  `apps/magos/internal/core/connectors.json`.
  Check: grep `[Gg]it[Hh]ub([^.]|$)` in `apps/magos` `apps/mac/Sources` except `apps/magos/internal/core/connectors.json` `apps/magos/internal/core/connectors_test.go` `apps/magos/internal/servo/testdata`.
  ADR: 0009.
- **I-11.** No Go code outside the tests names a skill set.
  Check: grep `[Cc]raft` in `apps/magos` except `apps/magos/AGENTS.md` `apps/magos/.golangci.yml` `apps/magos/internal/core/extensions_test.go` `apps/magos/internal/servo/claude_codex_review_test.go`.
  ADR: 0019.

## Limits of decomposition

None yet: the code is too small to set them from its own sizes.

## ADRs

- [0001 One Go program for the core and the Servo, and native apps](adr/0001-one-go-program-and-native-apps.md)
- [0002 One repository for the core and the apps](adr/0002-one-repository-for-the-core-and-the-apps.md)
- [0003 Control protocol v1: one JSON object a line, cursors and command ids](adr/0003-control-protocol-v1.md)
- [0004 The protocol types come from one schema of our own, through a generator in Go](adr/0004-protocol-types-from-one-schema.md)
- [0005 The core keeps its data in SQLite through modernc.org/sqlite](adr/0005-sqlite-through-modernc.md)
- [0006 The core keeps the text of a thread as it is, on the Mac of its session](adr/0006-the-core-keeps-the-thread-as-it-is.md)
- [0007 Themes: a data-only folder on a view model contract](adr/0007-themes.md)
- [0008 A client gets the overview of the sessions at connect](adr/0008-a-client-gets-the-overview-at-connect.md)
- [0009 The core keeps workspaces, projects, their agents and grants in tables beside its log](adr/0009-where-the-core-keeps-workspaces-projects-and-grants.md)
- [0010 The Go code passes golangci-lint, the race detector and a check of go generate](adr/0010-how-the-go-code-is-checked.md)
- [0011 The Go program reads its flags with go-flags, logs through lgr, runs SQL through sqlx, reads YAML with yaml/v3, serves MCP through its Go SDK, and tests with testify and moq](adr/0011-the-libraries-of-the-go-program.md)
- [0012 The Servo starts the person's own harness CLI in a folder that it chooses](adr/0012-how-the-servo-starts-a-harness-session.md)
- [0013 How the Mac app plays the agents' Rive characters](adr/0013-how-the-mac-app-plays-the-agents-rive-characters.md)
- [0014 The Mac part of a pull request is checked on a Mac and signed off](adr/0014-where-the-mac-part-is-checked.md)
- [0015 The core and the Servo take only a private data folder, and the Servo only a core of its own user](adr/0015-what-keeps-another-user-out-of-the-core-and-the-servo.md)
- [0016 Which motion of the apps Rive draws](adr/0016-which-motion-of-the-apps-rive-draws.md)
- [0017 How a session gets the skills and plugins of Magos's library](adr/0017-how-a-session-gets-skills-and-plugins.md)
- [0018 The Servo keeps its runs and its events with no ack in SQLite, and resumes its runs at its start](adr/0018-how-the-servo-resumes-its-runs-after-a-restart.md)
- [0019 A task is folded from the log, and its steps share a folder of the Servo](adr/0019-tasks-and-steps.md)
- [0020 Agents describe screens and cards in A2UI, with a catalog of Magos](adr/0020-the-view-language-of-screens-and-cards.md)
- [0021 The talk draws the Markdown of an agent with MarkdownView, from a cleaned document](adr/0021-markdown-of-the-talk.md)
- [0022 The agent of a task reaches the core through an MCP server, and a step answers with a message](adr/0022-how-the-agent-of-a-task-reaches-the-core.md)
