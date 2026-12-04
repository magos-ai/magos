# 0012 The Servo starts the person's own harness CLI, isolated, in a folder that it chooses

- Status: accepted
- Date: 2026-12-04

## Context

Until #10 the Servo ran only the scripted harness of the tests. #10 runs
the first real harness, Claude Code, and #11 runs Codex next. Each
harness session needs a CLI, a folder, an environment and a way to end.
I-4 says: "Magos never reads, stores or passes the login of a harness."
I-5 says: "Each Servo starts the unmodified CLI of a harness, under the
login of the person who owns that computer."

On 2026-12-04 the owner decided that the harness is the person's, but
Magos runs it: a session gets none of the person's plugins, skills,
rules, hooks or MCP servers, and Magos gives it what it needs (PDR
0005). Each Servo reports what is on its computer, and Magos picks what
a session gets (#94). In the owner's 21 Claude Code sessions on this
repository, craft was in 20, other plugins of the person in 11, and MCP
servers of the person in 7.

Under launchd the Servo has the `PATH` `/usr/bin:/bin:/usr/sbin:/sbin`,
with no `claude`, `codex` or `gh` on it (#13). A session in the checkout
of Magos that runs `magos` with its default folders reaches the live core
and its socket (ADR 0003).

## Options considered

- The harness CLI with flags that drop the person's setup, in the
  adapter's files of the Servo package: chosen.
- An interface of a harness now, with `script` and `claude` as its two
  implementations: dropped, as it rewrites the script with no gain
  today. Codex (#11) is one more name in `runHarness`.
- A package of its own, `internal/servo/claude`: dropped, as it needs
  `emit` and the inbox of a session as exported types or callbacks, a
  second API inside the Servo for one caller.
- The person's own setup as it is: dropped, as Magos then does not
  control what a session loads.
- The whole environment of the login shell: dropped, as a profile can
  export `ANTHROPIC_API_KEY`, which moves a session from the plan to
  the API, and I-4 keeps Magos away from a login.

## Decision

We will start each harness session this way.

**Every harness.**

- The Servo starts the person's own CLI, unmodified, on the person's
  login. The Servo reads no file of the harness's own folder, as
  `~/.claude`.
- A session with no repository runs in a new folder of its own,
  `<servo data>/sessions/<session id>`, mode 0700. It stays after the
  session ends. A session with a repository runs in the person's
  checkout, from the file `<servo data>/checkouts`: one line
  `owner/name /absolute/path` a repository. The Servo reads the file at
  each start. A repository with no line ends the session as failed,
  with the line to add.
- Once, at its first harness process, the Servo takes the `PATH` of the
  person's login shell, `$SHELL -l -c`, with a limit of 10 s, and sets
  it in its own environment. Only `PATH` comes from the login shell.
- Each harness process gets `MAGOS_SESSION=<session id>`, and loses
  `CLAUDECODE` and each `CLAUDE_*` variable: Claude Code sets them for
  its own children, so a Servo that runs inside a Claude Code session
  passes none of them on. With
  `MAGOS_SESSION` set, `magos serve` and `magos servo` take no default
  folder, so a session does not reach the live core by mistake (#13).
- A stop interrupts the turn, closes stdin, and waits for the process
  to end, at most 10 s, or 5 s when the Servo stops. Then the Servo
  kills it. A stop while the session waits for the person after a turn
  ends it as done; any other stop ends it as cancelled. A process that
  ends with no stop ends the session as failed, with its code and the
  last line of its stderr.

**Claude Code.**

- The command line is `claude -p` with stream-json both ways and
  `--verbose`, `--setting-sources project --strict-mcp-config`,
  `--settings {"autoMemoryEnabled":false}`,
  `--permission-mode bypassPermissions`,
  `--permission-prompt-tool stdio --permission-prompts host` and
  `--session-id <session id>`.
- `turnEnded` means that a turn ended, not always that the session
  waits for the person: a background task starts a new turn with no
  message, and that turn begins with `started`.

**The tests.** They replay recorded sessions through a mock of the start
of the process (ADR 0001, ADR 0011). A test with the flag
`-record-claude` records them again with the real `claude`, on Claude
Haiku and the person's plan. It is off by default, and CI never sets
it. It overrides the rule of `craft:go-conventions` that no test starts
a real model: only a test drives the Servo as the replay runs it.

Codex cannot drop the person's plugins for one session (#5, #11). Its
part of this ADR comes with #11.

## Consequences

Good: a session loads only what Magos gives it and what its repository
holds; the session id of Magos is the session id of Claude Code, so #14
resumes a session with `--resume <id>`; under launchd the Servo finds the
CLI that the person's terminal finds; #11 uses the folder, the start of a
process, the reader of lines and the login `PATH` as they are.

Bad: the repository's own setup loads: its `CLAUDE.md`, its skills, its
hooks, and a plugin that its settings turn on from the person's install.
Only the plan login is checked: a login through the API has no run yet.
Until #94 a session has no plugin, runs on the defaults of Claude Code,
and two sessions of one repository share the person's working tree until
craft makes a worktree. A kill after the wait can leave a child of the
Bash tool, which runs in a process group of its own (#24). With
`bypassPermissions` a session can do what the person can: the guard of
`MAGOS_SESSION` stops a mistake, not a session that wants to reach the
core (#24). A `claude` that only a shell alias reaches is not found. A
recording of the tests runs on the person's plan. A
`CLAUDE_*` variable of the person, as `CLAUDE_CONFIG_DIR`, does not
reach a session; under launchd the Servo has none anyway, as only `PATH`
comes from the login shell.

## Invariants

None. I-4 and I-5 hold as they are written.

## Confirmation

Tests: `TestClaudeStartsIsolated` checks the command line, the folder
and the environment; `TestClaudeCases` replays the recorded sessions;
`TestRecordingsHoldNoPrivateText` checks the recordings;
`TestLoginPath` and `TestHarnessEnv` check the environment;
`TestSessionTakesNoDefaultFolder` checks the guard.
