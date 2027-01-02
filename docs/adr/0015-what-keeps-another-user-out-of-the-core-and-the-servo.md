# 0015 The core and the Servo take only a private data folder, and the Servo only a core of its own user

- Status: accepted
- Date: 2026-12-17

## Updates

- 2026-12-18 #94: Decision. Was: "The core gives `core.db`, `core.db-wal` and `core.db-shm` the mode 0600 at each start" as the only rule of file modes.
- 2026-12-18 #14: Decision. Was: "The core gives `core.db`, `core.db-wal` and `core.db-shm` the mode 0600 at each start: SQLite gives the -wal and -shm files the mode of `core.db`."
- 2026-12-18 #14: Confirmation. Was: no test of the mode of `servo.db`.
- 2026-12-29 #41: Decision and Confirmation. Added: the same check by `magos mcp`.
- 2027-01-02 #198: Decision. Was: "Each folder above it must belong to the user or to root, and no other user may write it, but for a folder with the sticky bit, as `/tmp`."
- 2027-01-02 #198: Context, Options considered and Consequences. Added: the files that a harness reads above its folder, the options for them, and the cost of the refusal of `/tmp`.
- 2027-01-02 #198: Consequences. Was: "a data folder given through a link under `/tmp` or `/var` gets the 8 bytes of `/private` in its path".

## Context

`magos serve` and `magos servo` made their data folder with the mode
0700, but `MkdirAll` keeps the owner and the mode of a folder that
exists, and SQLite made `core.db` with the mode 0644 (#65). The commands
of `apps/magos/AGENTS.md` used `/tmp/magos`, which another user of the
Mac can make first, with the mode 0777. That user could then read
`core.db`, with each prompt of the log, or put a socket of their own in
place of `magos.sock`. The Servo would connect to it and start each
session that it sends as the person, against I-5. A check of the data
folder alone does not close this: the Servo dials the path that
`--core` gives, and a folder above a checked folder can let another
user move it after the check. The default folders, under
`~/Library/Application Support`, belong to the person and pass.

The sticky bit of `/tmp` stops another user from replacing a folder there,
but not from adding a file beside it. Claude Code looks for a `.mcp.json`
in each folder above its own, and starts its servers with no question. So
with a data folder in `/tmp`, another user who wrote `/tmp/.mcp.json` ran
a command as the person in each session (#198).

## Options considered

- A check of the data folder in `main.go`, and in the Servo a check of
  the user of the process at the other end of the socket, after each
  dial: chosen by the owner on 2026-12-17.
- A check of the data folder in `main.go`, and the same check of the
  folder of the socket in the Servo before each dial, from a package
  that both use: dropped. It trusts a path, not the process, and needs a
  case of its own while the folder of the core does not exist yet, as
  when launchd starts both roles at once.
- A raw `getsockopt` through `syscall.Syscall6` on darwin, with no
  dependency: dropped. Go calls libc on darwin, and a raw system call
  there has no support.

- A data folder under a folder with the sticky bit, as `/tmp`, passes:
  dropped on 2027-01-02 (#198). The sticky bit guards the entries that are
  there, not the files that a harness reads above its folder.
- `--strict-mcp-config` for each session, in place of the refusal: dropped.
  It also drops the MCP servers of the plugins of a session and the
  `.mcp.json` of the checkout, which both stay on purpose (ADR 0012). It
  covers no other file, as `CLAUDE.md`, and Codex has no such flag.
- The refusal of `/tmp` for the Servo only, as the core runs no harness:
  dropped. It needs two rules for one check.

## Decision

We will refuse each folder and each core that another user can reach:

- `main.go`, for both roles, checks the data folder after `MkdirAll`
  (`datafolder.go`). The folder must belong to the user and have no bit
  for the group or for others. Each folder above it must belong to the
  user or to root, and no other user may write it, also with the sticky
  bit, as `/tmp`. A refusal names the owner or the mode, and
  the next step: `chmod 700` only when others can open the folder and
  not write it. The role then uses the path with no symbolic link, so
  no link that the check did not read can point elsewhere later.
- The core gives `core.db`, and the Servo `servo.db` (ADR 0018), with
  their -wal and -shm files, the mode 0600 at each start, through
  `internal/sqlite`: SQLite gives the -wal and -shm files the mode of
  their database.
- The folder `extensions` of the Servo's data (ADR 0017) has two
  modes that differ from 0600. A file that git marks as executable gets
  0700, so a script of a plugin runs. The mirrors under
  `extensions/sources` hold git's own objects, with the modes that git
  gives them. Both are inside the folder that only the person can open.
  A folder of a tree gets 0700, and a file that is not executable 0600.
- After each dial, the Servo reads the user of the process at the other
  end of the socket: `LOCAL_PEERCRED` on darwin, through
  `golang.org/x/sys/unix`, added with `go get golang.org/x/sys@latest`,
  and `SO_PEERCRED` of `syscall` on Linux. A process of another user
  stops the Servo before its hello, with the name of that user.
  `magos mcp`, which sends the commands of an agent (ADR 0022), makes the
  same check after each of its dials, and the call fails.

## Consequences

Good: no other user of the computer reads the data of Magos, or starts
a session as the person, through a folder or a socket, whatever path a
flag gives; a refusal tells the person what to change.

Bad: `golang.org/x/sys` becomes a direct dependency, and the Servo has a
file for each system, `peer_darwin.go` and `peer_linux.go`; the check
reads the mode bits, not the ACL of a folder; no data folder can be in
`/tmp`, so the tests that start a role make theirs in the home folder; a
data folder given through a link under `/var` gets the 8 bytes of
`/private` in its path, which the limit of the socket path counts; the
check guards only a harness that runs under the data folder, so the list
of the models, which runs in the temporary folder, keeps its own guard
(ADR 0022); a refusal comes before the log opens, so under launchd it
shows in no log.

## Invariants

None.

## Confirmation

Tests: `TestPrivateFolder`, `TestPrivateFolderRefusesTmp`,
`TestPrivateFolderFollowsALink` and `TestOpenDataFolderIsRefused` in
`apps/magos`, `TestCoreDBIsPrivate` in `internal/core`, and `TestCoreOfAnotherUserStops`,
`TestMCP_coreOfAnotherUser` and `TestStoreFilesArePrivate` in
`internal/servo`.
