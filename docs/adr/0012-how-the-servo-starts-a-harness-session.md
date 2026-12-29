# 0012 The Servo starts the person's own harness CLI in a folder that it chooses

- Status: accepted
- Date: 2026-12-04

## Updates

- 2026-12-17 TestLoginPathEndsAChildOfTheProfile: Decision. Was: "Only
  `PATH` comes from the login shell.", as the last sentence of the item.
- 2026-12-17 TestClaudeKilledAfterTheWait: Decision. Was: "Then the
  Servo kills it."
- 2026-12-17 TestClaudeEndsItsGroupWhenItEnds: Decision. Was: "A process
  that ends with no stop ends the session as failed, with its code and
  the last line of its stderr.", as the last sentence of the item.
- 2026-12-17 #11: Title. Was: "The Servo starts the person's own harness
  CLI, isolated, in a folder that it chooses".
- 2026-12-17 #11: Decision. Was: "Codex (#11) is one more name in
  `runHarness`."
- 2026-12-17 #11: Decision. Was: "Codex cannot drop the person's plugins
  for one session (#5, #11). Its part of this ADR comes with #11."
- 2026-12-17 #11: Decision, *The tests*. Was: "A test with the flag
  `-record-claude` records them again with the real `claude`, on Claude
  Haiku and the person's plan."
- 2026-12-17 #11: Consequences. Was: "#11 uses the folder, the start of a
  process, the reader of lines and the login `PATH` as they are."
- 2026-12-17 #11: Context. Was: "a session gets none of the person's
  plugins, skills, rules, hooks or MCP servers".
- 2026-12-17 #11: Options considered. Was: "The harness CLI with flags
  that drop the person's setup, in the adapter's files of the Servo
  package: chosen."
- 2026-12-17 #11: Consequences. Was: "Good: a session loads only what
  Magos gives it and what its repository holds" and "Until #94 a session
  has no plugin, runs on the defaults of Claude Code,".
- 2026-12-17 #11: Confirmation. Was: "Tests: `TestClaudeStartsIsolated`
  checks the command line, the folder and the environment;
  `TestClaudeCases` replays the recorded sessions;".
- 2026-12-18 #37: Decision. Was: "A session with a repository runs in the
  person's checkout, from the file `<servo data>/checkouts`: one line
  `owner/name /absolute/path` a repository. The Servo reads the file at
  each start. A repository with no line ends the session as failed,
  with the line to add."
- 2026-12-18 #37: Decision. Was: "Once, at its first harness process,
  the Servo takes the `PATH`".
- 2026-12-18 #37: Decision. Was: "the person listed the checkout in
  `checkouts`, and the session runs with full access anyway."
- 2026-12-18 #37: Consequences. Was: "two sessions of one repository
  share the person's working tree until craft makes a worktree."
- 2026-12-18 #37: Confirmation. Was: no test of the clone.
- 2026-12-18 #37: Invariants. Was: "None. I-4 and I-5 hold as they are
  written."
- 2026-12-18 #94: Context. Was: "Each Servo reports what is on its computer, and Magos picks what a session gets (#94)."
- 2026-12-18 #94: Decision, *Claude Code*. Was: "`--setting-sources project --strict-mcp-config`, `--settings {"autoMemoryEnabled":false}`," as the flags of the command line.
- 2026-12-18 #94: Decision, *Every harness*. Was: "Once, at its first harness process, clone or list command (#37), the Servo takes the `PATH` of the person's login shell".
- 2026-12-18 #94: Decision, *Codex*. Was: "Which parts a session gets is #94's."
- 2026-12-18 #94: Consequences. Was: "and a plugin that its settings turn on from the person's install." and "Until #94 a Claude Code session has no plugin and runs on the defaults of Claude Code,".
- 2026-12-18 #94: Options considered. Two options added: `--strict-mcp-config`, and a plugin that the checkout's settings turn on left as it is.
- 2026-12-18 #94: Confirmation. Was: "`TestLoginPath` and `TestHarnessEnv` check the environment; `TestSessionTakesNoDefaultFolder` checks the guard."
- 2026-12-18 #14: Decision, *Every harness*. Was: "A process that ends with no stop ends the session as failed, with its code and the last line of its stderr." with no wait for the stop of the Servo.
- 2026-12-18 #14: Decision, *Claude Code*. Was: "and `--session-id <session id>`."
- 2026-12-18 #14: Consequences. Was: "the session id of Magos is the session id of Claude Code, so #14 resumes a session with `--resume <id>`" and "the harness gets the end of its stdin and ends after its turn, and a process that it started can stay."
- 2026-12-18 #14: Confirmation. Was: no test of a resume.
- 2026-12-18 #14: Options considered. Two options added: `--session-id` at each start, and a harness that a signal ended that fails at once.
- 2026-12-18 #14: Decision, *Every harness*. One bullet added: the next start of the Servo stops the group of each harness that a dead Servo left, and then resumes its run.
- 2026-12-18 #14: Decision, *Codex*. One sentence added: a resume sends `thread/resume` in place of `thread/start`.
- 2026-12-25 #151: Decision, *Every harness*. Was: "A session with no repository runs in a new folder of its own, `<servo data>/sessions/<session id>`, mode 0700. It stays after the session ends. A session with a repository runs in its clone, `<servo data>/repos/<connector>/<path>` (#37).", "A later session of the repository uses the clone as it is. The clone is disposable: when the person deletes it, the next session clones again." and no pause.
- 2026-12-25 #151: Consequences. Was: "Two sessions of one repository share one clone until craft makes a worktree."
- 2026-12-25 #151: Options considered. One option added: a session of a repository in the clone itself.
- 2026-12-26 #129: Decision. Was: "Then the Servo sends SIGTERM to its
  process group. The harness leads a session of processes of its own,
  with no terminal, and each process that it starts is in its group,
  unless the process makes a group of its own."
- 2026-12-26 #129: Decision. Was: "no process that stays in the group
  outlives its session."
- 2026-12-26 #129: Decision. Was: "the next start of the Servo stops the
  group of each harness that it left".
- 2026-12-26 #129: Consequences. Was: "A child of the Bash tool, which
  runs in a process group of its own (#24), gets no signal from the
  Servo and can stay after its session, as a dev server that the agent
  starts." and "A process that it started in a group of its own can
  stay."
- 2026-12-26 #129: Options considered. Two options added: the group of
  the harness alone, and the OS session or the tree of the harness.
- 2026-12-26 #129: Invariants. I-4 amended again: the environment of the
  processes of the user.
- 2026-12-29 #41: Decision, *Claude Code*. Was: "`--add-dir <folder>` once when there is a lone skill, and `--session-id <harness id>`.", and no word on the server `magos` in the `init` line.
- 2026-12-29 #41: Decision, *Codex*. Added: the sentences for a step, the `model` and the `effort`.
- 2026-12-29 #41: Confirmation. Was: no test of a model, an effort or a step.

## Context

Until #10 the Servo ran only the scripted harness of the tests. #10 runs
the first real harness, Claude Code, and #11 runs Codex next. Each
harness session needs a CLI, a folder, an environment and a way to end.
I-4 says: "Magos never reads, stores or passes the login of a harness."
I-5 says: "Each Servo starts the unmodified CLI of a harness, under the
login of the person who owns that computer."

On 2026-12-04 the owner decided that the harness is the person's, but
Magos runs it: a Claude Code session gets none of the person's plugins,
skills, rules, hooks or MCP servers, and Magos gives it what it needs (PDR
0005). On 2026-12-18 the owner decided in #94 that nothing installed on
the computer reaches a session: Magos keeps a library of skills and
plugins, and the Servo gives a session the items of its place (ADR
0017). In the owner's 21 Claude Code sessions on this
repository, craft was in 20, other plugins of the person in 11, and MCP
servers of the person in 7.

Under launchd the Servo has the `PATH` `/usr/bin:/bin:/usr/sbin:/sbin`,
with no `claude`, `codex` or `gh` on it (#13). A session in the checkout
of Magos that runs `magos` with its default folders reaches the live core
and its socket (ADR 0003).

## Options considered

- The harness CLI with flags that drop the person's setup, in the
  adapter's files of the Servo package: chosen for Claude Code.
- One loop of a harness process, with a small interface that the
  adapter of each harness implements, and the script of the tests
  apart: chosen in #11.
- An interface of a harness with `script` and `claude` as its two
  implementations: dropped in #10, as it rewrites the script with no
  gain.
- Codex as one more name in `runHarness`, with a loop of its own:
  dropped in #11, as the start, the harness log, stderr, the writer of
  stdin and the stop would be a second copy that changes with the first.
- A package of its own for each harness, as `internal/servo/claude`:
  dropped, as it needs `emit` and the inbox of a session as exported
  types or callbacks, a second API inside the Servo for one caller.
- `--strict-mcp-config` to keep the connectors of the claude.ai account
  out of a session: dropped in #94. It also drops the MCP servers of a
  plugin of the library, and the Servo would have to copy the loader of
  Claude Code to pass them in `--mcp-config`. `disableClaudeAiConnectors`
  in `--settings` keeps the connectors out, and Claude Code loads the
  servers of the plugins itself.
- A plugin that the checkout's settings turn on left as it is: dropped
  in #94, as it comes from the person's install.
- The person's own setup as it is: dropped for Claude Code, as Magos
  then does not control what a session loads. Codex has no flag that
  drops it (#5), so a Codex session loads it.
- The whole environment of the login shell: dropped, as a profile can
  export `ANTHROPIC_API_KEY`, which moves a session from the plan to
  the API, and I-4 keeps Magos away from a login.
- A kill of the harness process alone, in the process group of the
  Servo: dropped, as a child of the harness then outlives the stop
  (`TestClaudeKilledAfterTheWait`). In a terminal, a process of a
  background group that reads `/dev/tty` stops, so the harness leads a
  session of its own, as under launchd, where it has no terminal.
- SIGKILL to the group at once after the wait: dropped, as a process of
  the group, as a server of a tool, then gets no time to clean up.
- The group of a harness left as it is when the harness ends by itself:
  dropped, as a process of the group that holds stderr then keeps the
  session from its end and the Servo from its stop
  (`TestClaudeEndsItsGroupWhenItEnds`); the person chose that the group
  of a harness ends with its session.
- The group of the harness alone, as #130 chose: dropped in #129. Claude
  Code starts each command of its Bash tool in an OS session of its own,
  so a dev server that the agent starts with `nohup … &` outlived its
  session. Measured with Claude Code 2.1.352: at a SIGTERM it ends its
  own background tasks, and leaves such a process.
- The processes of the OS session of the harness, or the tree of its
  children, as #129 proposed first: dropped. Such a process is in
  another OS session, and its parent is launchd.
- `MAGOS_SESSION` as the mark: dropped in #129. `open` passes it on, so
  an app that the session opened ended with its unsaved work. Its
  `XPC_SERVICE_NAME`, its parents and a compare of its identifier with
  that of the Servo do not tell each such process: macOS gives `0` to
  each child that a shell forks, a process that an app detached has
  launchd as its parent, and an app can have no identifier.
- The children of the login profile left running: dropped, as each one
  outlives the read for as long as it runs
  (`TestLoginPathEndsAChildOfTheProfile`).
- A session of a repository in the person's own checkout, from the file
  `checkouts` that the person writes, as #10 chose: dropped in #37, as
  the person then keeps a folder for each repository on each computer,
  and a session works in the person's own working tree. The person
  names a repository, and the Servo clones it into its data.
- A session of a repository in the clone of the Servo itself, as #37
  chose: dropped in #151, as two works on one repository then see the
  files of each other. The clone stays, and each task gets a worktree of
  it (ADR 0019).
- `--session-id <session id>` at each start of Claude Code, as #10
  chose: dropped in #14 for a resume. Claude Code refuses a
  `--session-id` that is in use, so a resume reads the session again
  with `--resume`, and a run that starts again before Claude Code made
  its session gets a new id (ADR 0018).
- A harness that a signal ended, which the Servo did not send, ends its
  session as failed at once: dropped in #14. At a restart or a logout
  of the Mac, the system can stop the harness before the Servo, and the
  session would not resume after the boot (ADR 0018).

## Decision

We will start each harness session this way.

**Every harness.**

- The Servo starts the person's own CLI, unmodified, on the person's
  login. The Servo reads no file of the harness's own folder, as
  `~/.claude` or `~/.codex`.
- One loop, `runProcess` of `harness.go`, runs the process of each
  harness: it starts it, writes each line of stdout whole into the
  harness log, keeps the last line of stderr, writes stdin from a
  goroutine of its own, and stops the process. The adapter of a harness
  gives the command line, turns each line of stdout into events, writes
  the sends and replies of the person, and interrupts a turn. A line
  can end the session as failed.
- A session runs in the folder of its task,
  `<servo data>/sessions/<task id>`, mode 0700, which each step of the
  task shares (ADR 0019). With no repository it starts empty. With one,
  it is a git worktree of the clone of the repository,
  `<servo data>/repos/<connector>/<path>` (#37). A run of an older build
  has no task, and keeps its folder. The first task of a repository
  clones it with `git clone` from the address that the core
  sends in `Start` (ADR 0009), into a folder `repos/.clone-<id>` that
  the Servo then renames. So a stop or a failure leaves no half clone,
  and two first tasks at once end in one clone; the Servo removes an
  old `.clone-*` at its start. A later task fetches
  the default branch into the clone. The clone is not disposable: it
  holds the commits and the branches of each task folder. A folder there with no `.git` ends
  the session as failed, and so does a link on its path: a repository
  can commit a link to the clone of another repository, which the grant
  does not cover. git runs with `GIT_TERMINAL_PROMPT=0` and
  `GIT_ALLOW_PROTOCOL=https`, and the person's credential helper of git
  gives the login. A `Start` with a repository and no clone address,
  from an older core, ends the session as failed.
- Once, at its first harness process, clone, list command (#37) or run
  of git for the library (ADR 0017), whichever comes first, the Servo
  takes the `PATH` of the
  person's login shell, `$SHELL -l -c`, with a limit of 10 s, and sets
  it in its own environment. Only `PATH` comes from the login shell. The
  shell leads a session of processes of its own, with no terminal. The
  end of the limit sends SIGTERM to its group, and the Servo kills the
  group after the read, so no child of the profile that stays in its
  group outlives it.
- Each harness process gets `MAGOS_SESSION=<session id>` and the mark of
  the session, `__CFBundleIdentifier=magos.session.<session id>`, and
  loses `CLAUDECODE` and each `CLAUDE_*` variable: Claude Code sets them
  for its own children, so a Servo that runs inside a Claude Code
  session passes none of them on. With `MAGOS_SESSION` set, `magos
  serve` and `magos servo` take no default folder, so a session does not
  reach the live core by mistake (#13).
- A stop interrupts the turn, closes stdin, and waits for the process
  to end, at most 10 s, or 5 s when the Servo stops. Then the Servo
  sends SIGTERM to its process group, and to each other group that holds
  a process with the mark of the session, but not to its own group. The
  harness leads a session of processes of its own, with no terminal. A
  process that it starts in another group or OS session inherits the
  mark. The Servo reads the mark from `sysctl kern.procargs2` on macOS
  and `/proc/<pid>/environ` on Linux, right before the signal, so a
  process that took the id of another one gets none (`marked.go`). An
  app that the session opened with `open` has no mark, nor has what
  comes from that app, so the person loses no work in it: macOS sets
  `__CFBundleIdentifier` to the identifier of the app, or removes it for
  an app with none. Measured in #129 for both. A command can also send
  its environment to an app that runs already, as `zed` does, and the app
  gives it to its shells. So a group gets no signal when it holds a
  process from outside the session (`foreign`): of the process and its
  parents, the last one that tells started with no mark. A process that
  a daemon from outside the session started for it, as `pm2`, gets none
  either. A group that got the SIGTERM gets the SIGKILL too, by its id:
  another group takes that id only when the ids wrap within 1 s.
  A stop while the session waits for the person after a turn ends it as
  done; any other stop ends it as cancelled. A process that ends with
  no stop ends the session as failed, with its code and the last line
  of its stderr. A process that a signal ended, which the Servo did not
  send, as at a restart of the Mac, first waits up to 5 s for the stop
  of the Servo, and so does a process that exits with code 143 or 0, as
  Claude Code and Codex do at a SIGTERM: when the Servo stops, the
  session emits nothing, and its run resumes at the next start
  (ADR 0018). Once the stdout of the harness closes, as at its end by a
  stop or by itself, these groups get SIGTERM, when none went out, and
  SIGKILL 1 s after the SIGTERM, so that their processes can clean up.
  This ends a shared daemon too that a session started first, as
  `gpg-agent`: the owner chose it.
- A pause and a stop of the Servo end these processes too, as a dev
  server, though the run goes on later: the agent starts it again.
- A pause ends the harness as a stop of the Servo does, with no event,
  and the run goes on later as after a restart (ADR 0019).
- When the Servo dies with no stop, the next start of the Servo stops
  the group of each harness that it left, by the record of its process
  id and its start time, and the other processes of its session, by
  the mark, and then resumes its run (ADR 0018).

**Claude Code.**

- The command line is `claude -p` with stream-json both ways and
  `--verbose`, `--setting-sources project`,
  `--settings {"autoMemoryEnabled":false,"disableClaudeAiConnectors":true}`
  with `false` added in `enabledPlugins` for each plugin that
  `.claude/settings.json` of the checkout turns on,
  `--permission-mode bypassPermissions`,
  `--permission-prompt-tool stdio --permission-prompts host`, then
  `--plugin-dir <tree>` for each plugin of the items of the session,
  `--add-dir <folder>` once when there is a lone skill,
  `--model=<model>` and `--effort=<effort>` when the start names them, and
  `--session-id <harness id>`. The first session of a task also gets
  `--mcp-config` with the server `magos`, whose tools start the steps
  (ADR 0022). Each other session of it, a step, gets
  `--disallowedTools=AskUserQuestion`, as the person talks to the agent
  only. The harness id is the id of the session
  of Magos, or a new id when a run starts again before Claude Code made
  its session. A resume gives `--resume <harness id>` in its place
  (ADR 0018). There is no `--strict-mcp-config`: Claude
  Code loads the MCP servers of a plugin as `plugin:<plugin>:<server>`,
  and under `--setting-sources project` the servers of the person stay
  out. The flags and the plugins that the checkout turns on go off for
  each session, with or without items, as the isolation does not depend
  on them.
- A lone skill is a symbolic link to its tree, as `.claude/skills/<name>`
  in a folder that the Servo makes, so it keeps its name with no prefix.
  `--add-dir` reads `.claude/settings.json` of its folder too, so it is
  never a folder of the person's.
- The checkout's own `CLAUDE.md`, skills, hooks and `.mcp.json` still
  load: it is what the repository gives any agent in it.
- Each `init` line is checked, in this order. A plugin of the items is
  not in its `plugins`: the session ends as failed with `Claude Code did
  not load the plugin <name>`. A plugin whose source ends in neither
  `@inline` nor `@builtin` comes from this computer or the account: `Claude
  Code gave the session the plugin <name> of this computer: update Claude
  Code`. A server with the source `claudeai`: a Claude Code that does not
  know `disableClaudeAiConnectors`. A plugin of source `<name>@builtin`
  is a part of Claude Code itself. When the first `init` line of the agent
  of a task does not show the server `magos` as connected, the log says so,
  and the session goes on. A probe of Claude Code 2.1.352 with
  these flags in an empty folder listed only such plugins, no claude.ai
  server, and nothing of the person's install.
- `turnEnded` means that a turn ended, not always that the session
  waits for the person: a background task starts a new turn with no
  message, and that turn begins with `started`.

**Codex.**

- The command line is `codex app-server --disable memories`, with
  JSON-RPC on stdin and stdout. The Servo writes `initialize` and
  `initialized`, then `thread/start` with no `cwd`, so the thread takes
  the folder of the process, with `approvalPolicy: "never"`,
  `sandbox: "danger-full-access"` and one sentence of Magos in
  `developerInstructions`: end the turn right after a question, as the
  answer comes as the next user message. A step gets two more sentences
  before it: ask the person nothing, and end the turn with the question
  (ADR 0022). A `model` of the start goes into `thread/start`, and its
  `effort` into each `turn/start`. Then `hooks/list`, then
  `turn/start` with the prompt. A send or a reply goes as `turn/start`:
  during a turn, Codex adds it to that turn. A resume sends
  `thread/resume` in place of `thread/start`, with the thread id, the
  same `approvalPolicy`, `sandbox`, `developerInstructions` and `model`, and
  `excludeTurns: true` (ADR 0018).
- Codex has no flag that drops the person's setup for one session
  (#5): a session loads the person's plugins, skills, hooks, MCP servers
  and `~/.codex/AGENTS.md`, as craft (PDR 0005). Only the memories of
  Codex are off. The Servo says in its hello that it gives Codex no
  items, so a Codex session gets none until #133.
- Each enabled hook whose `trustStatus` is neither `trusted` nor
  `managed` ends the session as failed before its first turn, with the
  paths of those hooks and the way to trust them in `codex`: Codex runs
  no such hook, and app-server has no person to ask.
- `thread/start` with a `cwd` in a git repository marks that folder as
  trusted in the person's `~/.codex/config.toml`. The Servo sends no
  `cwd`, and in the walk of #11 two sessions in a git checkout wrote
  nothing there. When a release of Codex writes it, the Servo lets it:
  the Servo clones only a repository that a grant covers, and the
  session runs with full access anyway.
- The harness log holds what Codex prints on stdout: the plan of the
  person, the host name, the installation id, the commands of the
  person's hooks and the names of their MCP servers.
- `turnEnded` of Codex is held while a sub-agent works: another thread
  that is active, or a sub-agent of a `subAgentActivity` that has no
  `completed` or `interrupted` yet. So a stop after `turnEnded` ends a
  Codex session as done, and a stop while it is held as cancelled. Codex
  ends its turn after a question, so the answer starts work again: once
  the Servo has written it, a stop ends the session as cancelled until
  the next `turnEnded`. A stop that comes before the Servo writes it
  ends the session as done, as Codex never got the answer.

**The tests.** They replay recorded sessions through a mock of the start
of the process (ADR 0001, ADR 0011). A test with the flag
`-record-claude` records them again with the real `claude`, on Claude
Haiku and the person's plan, and a test with the flag `-record-codex`
with the real `codex`, on `gpt-6-luna` at low effort and the person's
plan. The recorder of Codex keeps only the lines that the adapter reads.
The flags are off by default, and CI never sets them. They override the
rule of `craft:go-conventions` that no test starts a real model: only a
test drives the Servo as the replay runs it.

## Consequences

Good: a Claude Code session loads only what Magos gives it and what its
repository holds, and the `init` line proves it; a resume reads the
session of Claude Code again with `--resume`, and the thread of Codex
with `thread/resume` (ADR 0018); under launchd the Servo finds the
CLI that the person's terminal finds; Codex uses the folder, the loop of
a process, the reader of lines and the login `PATH` of Claude Code, and
a third harness adds only its adapter.

Bad: the repository's own setup loads: its `CLAUDE.md`, its skills, its
hooks and its `.mcp.json`. A new source of plugin in a Claude Code
release ends sessions as failed, visibly, until the check knows it.
Only the plan login is checked: a login through the API has no run yet.
The tasks of one repository share its clone, so a stash, the local
branches and the git config are common to them, and when the person
deletes the clone, their folders stop working (ADR 0019). A clone of a private repository needs the
person's credential helper of git, as `gh auth setup-git` writes; with
none, it fails with "terminal prompts disabled". A grant of an owner
covers each repository of it, also one made later, so the setup of a
repository that the person never opened loads in a session with full
access (ADR 0009). macOS hides the environment of its own programs, as
`/bin/sh` and `/bin/sleep`, and of a program signed with the flag
`restrict`, as Google Chrome, so such a program that is alone in its
group, outside the group of the harness, can stay after its session, and
so can a process that writes its title over its environment. A process
that drops the mark can stay too, and its whole group with it, when no
parent shows the mark: the parent ended before the stop, or it is a program
of macOS with no process below it that has the mark.
On Linux an app of the person
that the session opened ends with it, as nothing removes the mark. A process
that such an app as Zed detached with the mark, in a group of its own,
ends with the session, as no parent tells it. So does a job from a shell of
the app after the app ended. Below a `systemd --user` that
shows its environment, on Linux, a process that lost its parent gets that
manager as its parent, which has no mark, and stays, with its group. A tool
that the harness starts in the last moment before its SIGKILL can stay: Claude
Code 2.1.352 ended 0.7 to 0.9 s after the SIGTERM in three runs, and in one
of them its output had one more call of a tool. An app that takes the environment of a command, as Zed
does, and hides its own gets no protection; no such app is known.
A program that reads `__CFBundleIdentifier`, to know the app it runs in,
finds no app in a session.
When the Servo dies with no stop, as at a panic or a SIGKILL, launchd
kills the process group of the Servo, and the harness is not in it: the
harness gets the end of its stdin, and ends after its turn, or when the
next start of the Servo stops its group, whichever comes first (ADR
0018).
With
`bypassPermissions` a session can do what the person can: the guard of
`MAGOS_SESSION` stops a mistake, not a session that wants to reach the
core (#24). A `claude` that only a shell alias reaches is not found. A
recording of the tests runs on the person's plan. A Codex session loads
the person's whole setup until #133, and a hook of the person that is not
trusted stops it. Its `turnEnded` waits for a sub-agent that never ends
until a stop. A
`CLAUDE_*` variable of the person, as `CLAUDE_CONFIG_DIR`, does not
reach a session; under launchd the Servo has none anyway, as only `PATH`
comes from the login shell.

## Invariants

I-4, amended: Magos never reads, stores or passes the login of a harness
or of a tool, as `gh` or `git`. The clone and the list command of a
connector run with the person's own login of git and of `gh`, which the
Servo does not read. I-5 holds as it is written.

I-4, amended in #129: the Servo reads the environment of the processes
of the user in memory, to find the mark of a session. A variable there
can hold a login, as `ANTHROPIC_API_KEY`: the Servo keeps, logs and
passes nothing of it.

## Confirmation

Tests: `TestClaudeStartsIsolated` and `TestCodexStarts` check the
command line, the folder and the environment; `TestClaudeCases` and
`TestCodexCases` replay the recorded sessions; `TestCodexFilter` checks
the lines that a recording of Codex keeps;
`TestRecordingsHoldNoPrivateText` checks the recordings;
`TestLoginPath` and `TestHarnessEnv` check the environment;
`TestSessionTakesNoDefaultFolder` checks the guard; `TestCloneDir`,
`TestCloneDirAtOnce`, `TestCloneDirRefuses`, `TestCloneStop`,
`TestCloneUsesLoginPath`, `TestSessionDirClones`,
`TestNewServoRemovesOldClones` and `TestStartWithNoCloneAddress` check
the clone; `TestClaudeResumeArgs`, `TestCodexResumeRequests` and
`TestKillOldKillsOnlyItsProcess` check the resume and the stop of an
old harness; `TestSignalMarked`, `TestSignalMarkedSparesTheServo`,
`TestSignalMarkedSparesAnOpenedApp`,
`TestSignalMarkedSparesAShellOfAnApp`,
`TestSignalMarkedSparesTheGroupOfAnApp`,
`TestSignalMarkedSparesAJobOfAnApp`,
`TestSignalMarkedEndsAGroupInTwoSignals`,
`TestSignalEndsAHarnessThatStartsTools`,
`TestSignalMarkedSparesAnAppBelowAManager`,
`TestSignalMarkedWithAChildThatDropsTheMark`, `TestSignalMarkedBelowAShell`,
`TestClaudeEndsItsStraysWhenItEnds` and
`TestKillOldStopsTheStraysOfAnEndedHarness` check the stop of the
processes by their mark; `TestRunCommand` and `TestRunCommandEnd` check
the run of a command in its own group; `claude_extensions_test.go` checks the flags
of the items and the three cases of the `init` line;
`TestClaudeHarness_command`, `TestCodexHarness_stepParams` and
`TestClaudeWithNoMagosServerGoesOn` check the model, the effort, the tools of
Magos and the rules of a step.
