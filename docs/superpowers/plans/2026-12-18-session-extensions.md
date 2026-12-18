# Session extensions, part 1: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The core keeps a library of skills and plugins (a git link, a path, a pinned commit) for each workspace and project; a dispatch gives a Claude Code session exactly those items, and a client can inspect a link through a Servo.

**Architecture:** New protocol types and four message kinds; a table `extensions` in the core beside `grants`; `inspect` forwarded like a fetch; the Servo keeps a bare mirror of each source, writes a new tree of the pinned commit for each session, reads the standard files of a plugin or an Agent Skill, and gives them to Claude Code with `--plugin-dir` and `--add-dir`, with no `--strict-mcp-config` and with `disableClaudeAiConnectors`.

**Tech Stack:** Go (`apps/magos`, its pinned version), SQLite through modernc, testify and moq, `go.yaml.in/yaml/v3` for a frontmatter, the person's own `git`; Swift types generated from `packages/protocol/schema.json`.

**Spec:** `docs/superpowers/specs/2026-12-18-session-extensions-design.md`

## Global Constraints

- Before the first `.go` edit, load `craft:go-conventions`. Lint: `PATH=$HOME/go/bin:$PATH make check-magos`.
- Protocol v1: each new field is optional; a new message kind is skipped by an older peer; required fields are refused when missing (ADR 0003, #127).
- After each change of `schema.json`: `go -C apps/magos generate ./...`, and commit what it writes.
- The core and the Servo never import each other (I-1, I-2); they share only `internal/protocol`.
- Magos reads no login (I-4): the core refuses a source with a user and password or a token; git uses the person's own credentials.
- Files that the Servo writes in its data folder: folders 0700, files 0600, a file that git marks executable 0700.
- `commit` and `from`: `^[0-9a-f]{40}([0-9a-f]{24})?$`. Name of a plugin or a lone skill: `^[a-z0-9-]{1,64}$`.
- Limits: source ≤ 2,048 characters; each run of git ≤ 2 minutes; diff ≤ 4 MiB (`diffCut`); files ≤ 10,000 (`filesCut`); a message ≤ 16 MiB.
- Git runs with `GIT_ALLOW_PROTOCOL=https:ssh` (tests: `file:https:ssh`), `GIT_TERMINAL_PROMPT=0`, in a session of its own (`Setsid`), `--` before a source, `--end-of-options` before a ref or a commit.
- Commits: `type: sentence`, at most 5 bullets, no `Co-Authored-By:`. Code, names and comments in English.
- #37 is in progress on `workspaces.go`, `store_workspaces.go`, `schema.json`, `forwardOf`, the fetch map and git on the Servo. New code goes into files of its own. If #37 merges first, its migration may take the number 0006: take the next free number.

## Review Focus

1. **Git that hangs** (a silent server, a large source): the run ends at its limit, and the error names the limit. Test in Task 5.
2. **Two sessions at once on a new source**: one clone, and both get their trees, with no race. Test in Task 5.
3. **An item whose path is missing in the commit, or is a file**: the session fails and names the path. Test in Task 5.
4. **Bytes that are not UTF-8 in a diff or a file name**: the `inspected` still encodes, with U+FFFD in their place. Test in Task 7.
5. **A manifest key or a value form that the reader does not know**: it goes into `other`, and the inspection does not fail. Test in Task 6.

---

### Task 1: The protocol

**Files:**
- Modify: `packages/protocol/schema.json`
- Generated: `apps/magos/internal/protocol/protocol.go`, `packages/protocol/Sources/MagosProtocol/Protocol.swift`
- Modify: `packages/protocol/samples.jsonl`, `packages/protocol/refused.jsonl`
- Modify: each Swift call site of `Hello(`, `Workspace(`, `Project(`, `Start(`, `Dispatched(` in `apps/mac` and `packages/protocol/Tests` (33 sites in 6 files)

**Interfaces:**
- Produces, in Go package `protocol`: `Extension{ID uuid.UUID; Source string; Path *string; Commit string; Name string}`, `AddExtension`, `RemoveExtension{ID, Extension uuid.UUID}`, `Inspect`, `Inspected`, `Skill`, `Hook`, `Server`, `ExtensionFile`; the new optional fields `Hello.Extensions *[]string`, `Workspace.Extensions` and `Project.Extensions *[]Extension`, `Dispatched.Extensions` and `Start.Extensions *[]Extension`.

- [ ] **Step 1: Add the types.** Each new field goes last in its type, so a Swift call site only appends an argument. In `types`:

```text
"Extension": {"id": "uuid", "source": "string", "path": "string?", "commit": "string", "name": "string"},
"AddExtension": {"id": "uuid", "workspace": "uuid?", "project": "uuid?", "source": "string", "path": "string?", "commit": "string", "name": "string"},
"RemoveExtension": {"id": "uuid", "extension": "uuid"},
"Inspect": {"id": "uuid", "source": "string", "path": "string?", "ref": "string?", "from": "string?", "servo": "uuid?"},
"Inspected": {"id": "uuid", "commit": "string?", "kind": "string?", "name": "string?", "description": "string?", "version": "string?", "skills": "[Skill]?", "commands": "[string]?", "agents": "[string]?", "hooks": "[Hook]?", "servers": "[Server]?", "lsp": "[Server]?", "other": "[string]?", "files": "[ExtensionFile]?", "filesCut": "bool?", "diff": "string?", "diffCut": "bool?", "error": "string?"},
"Skill": {"name": "string", "description": "string", "tools": "[string]?"},
"Hook": {"event": "string", "type": "string", "run": "string"},
"Server": {"name": "string", "run": "string"},
"ExtensionFile": {"path": "string", "size": "int", "executable": "bool", "link": "string?"}
```

`Hello` gets `"extensions": "[string]?"`; `Workspace`, `Project`, `Dispatched` and `Start` get `"extensions": "[Extension]?"`. The union `Message` gets `"addExtension": "AddExtension"`, `"removeExtension": "RemoveExtension"`, `"inspect": "Inspect"`, `"inspected": "Inspected"`.

- [ ] **Step 2: Generate.** Run `go -C apps/magos generate ./...`. Expected: `protocol.go` and `Protocol.swift` change, with no error.

- [ ] **Step 3: Samples and refused lines.** In `samples.jsonl`, add one line of each new message: an `addExtension` with a path, a `removeExtension`, an `inspect` with `ref` and `from`, an `inspected` with each field set (one skill with tools, one hook, one server, one lsp, one file with a link), a `hello` of a Servo with `"extensions":["claude"]`, a `start` with two extensions, and a `welcome` whose workspace and project have `"extensions"`. In `refused.jsonl`, add one line for each required field of the new types: `Extension` (`id`, `source`, `commit`, `name`, inside a `start`), `AddExtension` (`id`, `source`, `commit`, `name`), `RemoveExtension` (`id`, `extension`), `Inspect` (`id`, `source`), `Inspected` (`id`), `Skill` (`name`, `description`), `Hook` (`event`, `type`, `run`), `Server` (`name`, `run`), `ExtensionFile` (`path`, `size`, `executable`), each nested in an `inspected`.

- [ ] **Step 4: Swift call sites.** Append `extensions: nil` to each call that the Swift build names. Run `make check-mac`. Expected: it passes.

- [ ] **Step 5: Run the Go protocol tests.** Run `go -C apps/magos test -count=1 ./internal/protocol/... .`. Expected: PASS (the samples decode; each refused line names its field).

- [ ] **Step 6: Commit.** `feat: add the protocol of the skills and plugins of a session`

### Task 2: The library in the core

**Files:**
- Create: `apps/magos/internal/core/migrations/0006_extensions.sql`
- Create: `apps/magos/internal/core/extensions.go`, `apps/magos/internal/core/store_extensions.go`
- Modify: `apps/magos/internal/core/workspaces.go` (`manage`: two cases), `apps/magos/internal/core/store_workspaces.go` (`workspaces`, `readWorkspaces`, `readProjects`)
- Test: `apps/magos/internal/core/extensions_test.go`

**Interfaces:**
- Consumes: Task 1 types; `cleanName`, `missingOwner`, `refuse`, `nullable`, `place`.
- Produces: `checkSource(s string) string` (the reason, or ""), `checkTreePath(p *string) (string, string)` (the path, `""` for none; the reason), `commitPattern *regexp.Regexp`; `(c *core) addExtension(m protocol.AddExtension) (protocol.Outcome, string, error)`, `(c *core) removeExtension(m protocol.RemoveExtension) (protocol.Outcome, string, error)`; store: `extensionState(id uuid.UUID) (found, removed bool, err error)`, `putExtension(e protocol.Extension, workspace, project *uuid.UUID) error`, `removeExtension(id uuid.UUID) error`, `readExtensions(out []protocol.Workspace, byID map[uuid.UUID]int, projects map[uuid.UUID]place) error`, `placeExtensions(workspace uuid.UUID, project *uuid.UUID) ([]protocol.Extension, error)`.

- [ ] **Step 1: Write the failing tests** in `extensions_test.go`, in the style of `TestWorkspaceCommands` (`newLayout`, `expect`):

  - `TestExtensionCommands`, with `sha := strings.Repeat("a", 40)`:
    - an add to `l.w[0]` of `https://example.com/a.git`, path `skills/x`, gives `done`, and again `alreadyDone`;
    - a remove gives `done`, and again `alreadyDone`;
    - a remove of a new id gives `refused: the extension does not exist`;
    - an add with both or neither place gives `refused: an extension names one workspace or one project`;
    - an unknown workspace gives `refused: the workspace does not exist`.
  - `TestExtensionSourceChecks`: each of these sources is refused with its reason:
    - `http://example.com/a.git`, `file:///tmp/a`, `/tmp/a`, `ext::sh -c x` and `-oProxyCommand=x`: `refused: the source is not a git URL of https or ssh, or user@host:path`;
    - `https://user:token@example.com/a.git`, `https://token@example.com/a.git` and `ssh://u:p@example.com/a.git`: `refused: the source holds a login`;
    - a source of 2,049 characters: `refused: the source is longer than 2048 characters`;
    - `https://example.com/a b`: the first reason.
    - Allowed: `https://example.com/a.git`, `ssh://git@example.com/a.git` and `git@example.com:o/a.git`.
    - Paths: `../x`, `/x`, `x/`, `x//y` and `.` give `refused: the path is not a folder inside the repository`.
    - Commits: `abc`, an upper-case id and a 41-digit id give `refused: the commit is not a full commit id`; 64 digits are allowed.
  - `TestExtensionUpdateTakesThePlace`:
    - add A at commit `a…`, then B with a new id at commit `b…`, with the same source and path in the same place: both `done`;
    - the welcome lists only B;
    - a resend of A gives `alreadyDone`, and the welcome still lists only B;
    - the same source and path in the other workspace is a separate item.
  - `TestWelcomeListsExtensions`:
    - each workspace and each project of the welcome has `Extensions` not nil, `[]` for none;
    - items come in the order of the adds, each under its own place, with the fields as sent;
    - `Path` is nil for none.

- [ ] **Step 2: Run them to see them fail.** Run `go -C apps/magos test -count=1 -run 'TestExtension|TestWelcomeListsExtensions' ./internal/core`. Expected: FAIL (the core does not know the command).

- [ ] **Step 3: The migration** `0006_extensions.sql`:

```sql
-- An extension is a skill or a plugin from a git link, pinned at a commit,
-- for a workspace or for one of its projects: exactly one of the two is
-- set. A removed or a replaced one stays as a row, so a late resend of its
-- add finds it and changes nothing.
CREATE TABLE extensions (
	id TEXT PRIMARY KEY,
	workspace TEXT REFERENCES workspaces (id),
	project TEXT REFERENCES projects (id),
	source TEXT NOT NULL,
	path TEXT NOT NULL,
	sha TEXT NOT NULL, -- the commit: COMMIT is a keyword of SQL
	name TEXT NOT NULL,
	removed INTEGER NOT NULL DEFAULT 0,
	CHECK ((workspace IS NULL) <> (project IS NULL))
);

-- One live item of a source and a path for each workspace and each project.
CREATE UNIQUE INDEX extensions_workspace ON extensions (workspace, source, path)
	WHERE workspace IS NOT NULL AND NOT removed;
CREATE UNIQUE INDEX extensions_project ON extensions (project, source, path)
	WHERE project IS NOT NULL AND NOT removed;
```

- [ ] **Step 4: The store** in `store_extensions.go`, on the model of the grants:
  - `putExtension` sets `removed = 1` on the live row of the same place, source and path, and inserts the new row, in one transaction.
  - `readExtensions` reads the live rows by `rowid` into `*w.Extensions` or `*p.Extensions`.
  - `placeExtensions` reads the live rows of the project and of the workspace in one query, `ORDER BY project IS NULL, rowid`. It drops a row whose source and path an earlier row has, and gives nil for none.
  - `readWorkspaces` and `readProjects` set `Extensions: &[]protocol.Extension{}`, and `workspaces()` calls `readExtensions` after `readGrants`.

- [ ] **Step 5: The checks and the commands** in `extensions.go`:
  - `checkSource` takes:
    - `https://`, with a host and no user;
    - `ssh://`, with a host and no password;
    - the scp form `^[A-Za-z0-9._-]+@[A-Za-z0-9.-]+:.+$`.
  - It refuses a space, a control character or a `-` first.
  - `checkTreePath` takes nil or `""` as none, and else needs `fs.ValidPath(p) && p != "."` and no control character.
  - `addExtension` runs these checks in order:
    1. an id that the store has: `alreadyDone`;
    2. exactly one place;
    3. `missingOwner`;
    4. the source, the path and the commit;
    5. `cleanName`.
    Then it calls `putExtension`.
  - `removeExtension` copies `removeGrant`.
  - `manage` gets the two cases.

- [ ] **Step 6: Run the tests.** Same command as Step 2. Expected: PASS. Then run `go -C apps/magos test -count=1 ./internal/core`. Expected: PASS.

- [ ] **Step 7: Commit.** `feat: keep the skills and plugins of each workspace and project in the core`

### Task 3: A dispatch takes the items of its place

**Files:**
- Modify: `apps/magos/internal/core/servos.go` (`servoConn.harnesses`, set in `serveServo`)
- Modify: `apps/magos/internal/core/commands.go` (`check` of a `Dispatch`; `forwardOf`)
- Modify: `apps/magos/internal/core/extensions.go` (`sessionExtensions`)
- Modify: `apps/magos/internal/core/core_test.go` (`resume.harnesses *[]string`, which `servo()` puts in the hello)
- Test: `apps/magos/internal/core/extensions_test.go`

**Interfaces:**
- Consumes: `placeExtensions` (Task 2), `pick`, `scope`.
- Produces: `servoConn.harnesses *[]string` (the hello's `extensions`; nil for an older build); `(c *core) sessionExtensions(d protocol.Dispatch, servo uuid.UUID, harness string) (*[]protocol.Extension, string, error)`.

- [ ] **Step 1: Write the failing tests:**

  - `TestDispatchTakesTheItemsOfItsPlace`:
    - project `l.p[0][0]` has item P (source S1); its workspace `l.w[0]` has W1 (S1, the twin of P) and W2 (S2);
    - the Servo's hello has `["claude"]`;
    - a dispatch of `claude` in the project: the Servo's `start` has `Extensions` `[P, W2]`, and the client's `dispatched` entry has the same;
    - a dispatch of `claude` in `l.w[1]`, which has no item: `Extensions` is nil;
    - a dispatch of `codex` in the project: `done`, and `Extensions` is nil.
  - `TestDispatchWithItemsToAnOlderServo`: the hello has no `extensions`.
    - A dispatch of `claude` in the project with items: `refused: the Servo cannot give the skills and plugins of this place: update it`.
    - A dispatch in a place with no item: `done`.
  - `TestForwardOfCarriesExtensions`: seed a `dispatched` entry with two extensions. Read it back with `store.after`. `forwardOf` gives a `Start` whose `Extensions` equal them.

- [ ] **Step 2: Run them to see them fail.** Run `go -C apps/magos test -count=1 -run 'TestDispatch.*Item|TestForwardOfCarriesExtensions' ./internal/core`. Expected: FAIL.

- [ ] **Step 3: Implement.**
  - `sessionExtensions`:
    - with no workspace it gives nil;
    - else it calls `placeExtensions`; none gives nil;
    - with `c.servos[servo].harnesses == nil` it gives the reason above;
    - for a harness that the list does not name it gives nil;
    - else it gives the items.
  - `check` calls it after `pick` and sets `Dispatched.Extensions`.
  - `forwardOf` copies `Extensions` into the `Start`.

- [ ] **Step 4: Run the tests.** Same as Step 2, then `go -C apps/magos test -count=1 ./internal/core`. Expected: PASS.

- [ ] **Step 5: Commit.** `feat: give a session the skills and plugins of its place`

### Task 4: The core forwards an inspection

**Files:**
- Modify: `apps/magos/internal/core/fetch.go` (`fetch.inspect bool`; `part` drops a part for an inspection)
- Create: `apps/magos/internal/core/inspect.go`
- Modify: `apps/magos/internal/core/clients.go` (route `protocol.Inspect`), `apps/magos/internal/core/servos.go` (`case protocol.Inspected`)
- Test: `apps/magos/internal/core/inspect_test.go`

**Interfaces:**
- Consumes: `checkSource`, `checkTreePath`, `commitPattern` (Task 2), `pick`, `servoConn.harnesses` (Task 3), `c.fetches`, `servoFetchesGone`, `clientFetchesGone`.
- Produces: `(c *core) startInspect(k *conn, m protocol.Inspect)`, `(c *core) inspected(sc *servoConn, m protocol.Inspected)`.

- [ ] **Step 1: Write the failing tests** (the helpers of `fetch_test.go`; a Servo whose hello has `["claude"]`):

  - `TestInspectIsForwarded`:
    - the Servo gets an `Inspect` with a new id, no `servo`, and the source, the path, the ref and the from of the client;
    - it answers `Inspected{Commit, Kind: "plugin"}`;
    - the client gets that `Inspected` with its own id, then `done`.
  - `TestInspectError`: the Servo answers with `Error: "no such ref"`. The client gets the `inspected`, then `unavailable: no such ref`.
  - `TestInspectEnds`:
    - when the Servo closes: `unavailable: the Servo went away`;
    - when the client closes before the answer, the late `inspected` is dropped with one `[WARN]`;
    - a `part` with the id of an inspection is dropped.
  - `TestInspectRefusedAndUnavailable`:
    - a bad source: refused with the reason of Task 2;
    - a ref `-x`, `a b` or 257 characters: `refused: the ref is not a branch, a tag or a commit`;
    - a `from` of `abc`: `refused: from is not a full commit id`;
    - no Servo: `unavailable: no Servo is connected`;
    - a Servo with no `extensions` in its hello: `unavailable: the Servo cannot inspect a link: update it`.

- [ ] **Step 2: Run them to see them fail.** Run `go -C apps/magos test -count=1 -run TestInspect ./internal/core`. Expected: FAIL.

- [ ] **Step 3: Implement.**
  - `startInspect` runs the checks, then `pick` (its reason gives `unavailable`), then the check of the hello.
  - It stores `&fetch{client: k, clientID: m.ID, servo: sc, inspect: true}` under a new UUIDv7, and sends `protocol.Inspect{ID: id, Source, Path, Ref, From}`.
  - `inspected` drops a message whose id is not an inspection of this connection, as `part` does.
  - Else it sends the client the message with `ID: f.clientID`, then `done`, or `unavailable` with `Error`.

- [ ] **Step 4: Run the tests.** Same as Step 2, then `go -C apps/magos test -count=1 ./internal/core`. Expected: PASS.

- [ ] **Step 5: Commit.** `feat: forward the inspection of a link to a Servo`

### Task 5: Git and the trees on the Servo

**Files:**
- Modify: `apps/magos/internal/servo/process.go` (`loginEnv`; `execStarter{login *loginEnv}`)
- Create: `apps/magos/internal/servo/git.go`, `apps/magos/internal/servo/extensions.go`
- Modify: `apps/magos/internal/servo/servo.go` (fields; `newServo` makes and sweeps `extensions`)
- Modify: `apps/magos/internal/servo/fake_harness_test.go` (`loginOn` sets `s.login`, `s.start` and `s.git.login`)
- Modify: `apps/magos/main_test.go` (`holdsOnly` of the Servo's folder gets `extensions`)
- Test: `apps/magos/internal/servo/git_test.go` (helper `gitRepo`), `apps/magos/internal/servo/extensions_test.go`

**Interfaces:**
- Produces:
  - `type loginEnv struct{ shell string; once sync.Once }`, with `(l *loginEnv) use()`: the `once.Do` body that is now in `execStarter.start`.
  - `type gitRunner struct{ login *loginEnv; allow string; limit time.Duration }`, with:
    - `(g *gitRunner) run(ctx context.Context, dir string, out io.Writer, args ...string) error`;
    - `(g *gitRunner) output(ctx context.Context, dir string, args ...string) (string, error)`.
  - Servo fields `login *loginEnv`, `git *gitRunner`, `mirrorMu sync.Mutex` and `mirrorLocks map[string]*sync.Mutex`.
  - `(s *servo) lockSource(source string) (unlock func())`: one lock for each source. Each caller holds it across all its runs of git on that mirror: `sessionTrees` for each item (`commitIn` and `writeTree`), and the inspection (fetch, `rev-parse`, archive and diff). `mirror`, `hasCommit`, `commitIn` and `writeTree` run under it and take no lock.
  - `(s *servo) extensionsPath(parts ...string) string`.
  - `(s *servo) mirror(ctx context.Context, source string, fetch bool) (string, error)`: the caller holds `lockSource`.
  - `(s *servo) hasCommit(ctx context.Context, mirror, id string) (bool, error)`.
  - `(s *servo) commitIn(ctx context.Context, source, commit string) (string, error)`: gives the mirror, after one fetch when the commit is missing.
  - `(s *servo) writeTree(ctx context.Context, mirror, commit, path, dir string) error`.
  - `untar(r io.Reader, dir string) error`.
  - Test helper `gitRepo(t) *testRepo`, with:
    - `commit(files map[string]string, exec ...string) string`: gives the sha; a value `link:<target>` makes a symbolic link;
    - `tag(name string)`;
    - `url string`: `file://` + its folder;
    - `allowFile(s *servo)`: sets `s.git.allow = "file:https:ssh"`.
    - It sets `GIT_CONFIG_GLOBAL` to an empty file, `GIT_CONFIG_NOSYSTEM=1` and `GIT_CONFIG_COUNT=0`, and commits with `-c commit.gpgsign=false` and a fixed name and address.

- [ ] **Step 1: Write the failing tests:**

  - `TestTreeOfACommit`: a repo with `plugin/.claude-plugin/plugin.json`, `plugin/run.sh` (executable) and `README.md`.
    - `commitIn` and `writeTree` with path `plugin` give a folder that holds `.claude-plugin/plugin.json` and `run.sh`, and no `README.md` and no `.git`.
    - The modes: folders 0700, `plugin.json` 0600, `run.sh` 0700.
  - `TestTreeRefuses`:
    - a link `evil` to `../../outside`: `the link evil leaves the tree`;
    - a commit id that names a tree (`git rev-parse HEAD^{tree}`): `is not a commit`;
    - a commit that is not in the source: `the source has no commit`;
    - path `missing`, and path `README.md`: `the commit has no folder`;
    - each leaves no folder behind.
  - `TestGitRefusesProtocols` (no `allowFile`):
    - the sources `file://…`, the repo's plain folder path, `ext::sh -c touch% <tmp>/ran` and `-uploadpack=touch <tmp>/ran2` fail;
    - neither `<tmp>/ran` nor `<tmp>/ran2` exists.
  - `TestMirrorSettings`: after `mirror`, `git config gc.auto` in the mirror gives `0`.
  - `TestGitLimit`: with `s.git.limit = time.Nanosecond`, `mirror` fails with `git ran longer than 1ns`.
  - `TestMirrorOnceForTwoCallers`: two goroutines take `lockSource` and call `commitIn` on a new source at once. Both get the same mirror, with no error, under `-race`.
  - `TestSweepAtStart`:
    - `extensions/sessions/x` and `extensions/inspect/y` exist before `newServo`; after it, both are gone;
    - `extensions/sources/z` stays;
    - the three folders have the mode 0700.

- [ ] **Step 2: Run them to see them fail.** Run `go -C apps/magos test -count=1 -run 'TestTree|TestGit|TestMirror|TestSweepAtStart' ./internal/servo`. Expected: FAIL.

- [ ] **Step 3: Implement.**
  - `loginEnv`: move the `once` of `execStarter`.
  - `gitRunner.run`:
    - calls `login.use()` and runs `exec.CommandContext(ctx, "git", args...)` in `dir`;
    - the env is `os.Environ()` with `GIT_ALLOW_PROTOCOL=<allow>` and `GIT_TERMINAL_PROMPT=0`;
    - it sets `Setsid`, `Cancel` that signals the group (`signalGroup`), `WaitDelay` of 1 s, and a timeout of `limit`;
    - its error holds the last line of stderr, or `git ran longer than <limit>` when the time ran out.
  - `newServo`:
    - makes `gitRunner{allow: "https:ssh", limit: 2 * time.Minute}` with the shared `loginEnv`;
    - removes `extensions/sessions` and `extensions/inspect`;
    - makes `extensions/sources`, `extensions/sessions` and `extensions/inspect` with 0700.
  - `mirror`:
    - the path is `extensions/sources/<hex sha256 of source>.git`;
    - when missing: `git clone --mirror -- <source> <path>` (on failure it removes the path), then `git -C <path> config gc.auto 0`;
    - else with `fetch`: `git -C <path> fetch origin`.
  - `hasCommit`: `git cat-file -t <id>`. An error gives false; `commit` gives true; any other type is the error `<id> is not a commit`.
  - `writeTree`:
    - `git archive --format=tar --end-of-options <commit>` (or `<commit>:<path>`) through an `io.Pipe` into `untar`;
    - a failed archive with a path is `the commit has no folder <path>`;
    - any error removes `dir`.
  - `untar`:
    - skips the pax global header;
    - each name must be `filepath.IsLocal`;
    - a folder gets 0700; a file gets 0600, or 0700 when `Mode&0o111 != 0`, and is opened with `O_EXCL`;
    - a link whose target is absolute or leaves the tree is `the link <name> leaves the tree`;
    - any other type is `<name> is no file, folder or link`.
  - `holdsOnly` in `main_test.go` gets `extensions`.

- [ ] **Step 4: Run the tests.** Same as Step 2, then `go -C apps/magos test -count=1 ./internal/servo .`. Expected: PASS.

- [ ] **Step 5: Commit.** `feat: fetch the pinned commit of a skill or a plugin into a new tree on the Servo`

### Task 6: The reader of a tree

**Files:**
- Create: `apps/magos/internal/servo/tree.go`
- Modify: `apps/magos/go.mod` (`go.yaml.in/yaml/v3` becomes a direct require: `go -C apps/magos mod tidy`)
- Test: `apps/magos/internal/servo/tree_test.go`

**Interfaces:**
- Produces:
  - `readTree(root string) (protocol.Inspected, error)`. It fills `Kind`, `Name`, `Description`, `Version`, `Skills`, `Commands`, `Agents`, `Hooks`, `Servers`, `Lsp` and `Other`, each list sorted. It leaves `ID`, `Commit`, `Files` and `Diff` unset.
  - `listFiles(root string, limit int) ([]protocol.ExtensionFile, bool, error)`.
  - `namePattern *regexp.Regexp`.

- [ ] **Step 1: Write the failing tests.** The test writes the trees with `os.WriteFile`; it needs no git.

  - `TestReadPluginDefaults`:
    - `plugin.json` is `{"name":"demo","version":"1.2.0","description":"d","author":{"name":"x"}}`.
    - The files:
      - `skills/one/SKILL.md`, whose frontmatter has `name: one`, `description: first` and `allowed-tools: Read, Bash(git add:*)`;
      - `commands/go.md` and `agents/helper.md`;
      - `hooks/hooks.json` with a `SessionStart` command hook `echo hi`;
      - `.mcp.json` `{"mcpServers":{"db":{"command":"node","args":["server.js"]}}}`;
      - `.lsp.json` `{"go":{"command":"gopls"}}`.
    - The result:
      - `Kind` `plugin`, `Name` `demo`, `Version` `1.2.0`;
      - `Skills` `[{one, first, [Read, Bash(git add:*)]}]`, `Commands` `[go]`, `Agents` `[helper]`;
      - `Hooks` `[{SessionStart, command, echo hi}]`;
      - `Servers` `[{db, node server.js}]`, `Lsp` `[{go, gopls}]`;
      - `Other` empty.
  - `TestReadPluginManifestPaths`:
    - `plugin.json` holds:
      - `"commands":"./cmds"` (`cmds/run.md`);
      - `"skills":["./more"]` (`more/two/SKILL.md`);
      - `"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"http","url":"https://h"}]}]}`;
      - `"mcpServers":"./servers.json"`, which has no `mcpServers` key: `{"api":{"url":"https://m"}}`;
      - `"outputStyles":"./styles"`, `"userConfig":{}` and `"agents":{"x":1}`.
    - The result:
      - `Commands` `[run]`, `Skills` `[two]`;
      - `Hooks` `[{PreToolUse, http, https://h}]`, `Servers` `[{api, https://m}]`;
      - `Other` `[agents, outputStyles, userConfig]`.
  - `TestReadSkill`: `SKILL.md` with `name: sketch`, a folded `description: >` of two lines, and `allowed-tools` as a YAML list. The result: `Kind` `skill`, `Name` `sketch`, `Skills` `[{sketch, <joined text>, [Read, Write]}]`.
  - `TestReadTreeRefuses`:
    - an empty folder: `the tree has neither .claude-plugin/plugin.json nor SKILL.md`;
    - a plugin `"name":"Bad Name"`: `the name "Bad Name" is not lower-case letters, digits and hyphens, at most 64`;
    - a `SKILL.md` with no `name`: `SKILL.md has no name in its frontmatter`;
    - `"commands":"../x"`: `the manifest path "../x" leaves the tree`.
  - `TestListFiles`:
    - a file of 3 bytes, an executable, and a link `l -> a`: each with its size and executable bit, and the link with `Link` `a`;
    - with the limit 2: two entries, and the cut true.

- [ ] **Step 2: Run them to see them fail.** Run `go -C apps/magos test -count=1 -run 'TestRead|TestListFiles' ./internal/servo`. Expected: FAIL.

- [ ] **Step 3: Implement** `readTree`.
  - A plugin when `.claude-plugin/plugin.json` exists, else a skill when `SKILL.md` exists.
  - The name of the plugin, and the name of a lone skill, must match `namePattern`.
  - The frontmatter is the text between a first line `---` and the next `---`, read with `go.yaml.in/yaml/v3`. `allowed-tools` is a string, which splits on commas and is trimmed, or a list.
  - The keys of the manifest that it reads:
    - `name`, `version`, `description`, `author`, `homepage`, `repository`, `license`, `keywords` and `$schema` (metadata: they load and run nothing, so they never go into `Other`);
    - `commands` and `agents` (a string or a list of paths to an `.md` file or a folder);
    - `skills` (a string or a list of folders: a skill folder, or a folder of skill folders);
    - `hooks` (a path, a list of paths, or an object, with or without its `hooks` key);
    - `mcpServers` and `lspServers` (a path, a list of paths, or an object; a path that is not `.json` is a server named by its path, and that path is its `run`).
  - Any other key, and any key whose value has another form, goes into `Other`.
  - A command or an agent is its path under its folder, with no `.md`.
  - `run` of a hook is its `command`, its `url`, or its `prompt`.
  - `run` of a server is `command` and `args` joined by spaces, or `url`.
  - The default places are added to the manifest's paths, and duplicates go.
  - A manifest path goes through `filepath.IsLocal` after it loses a leading `./`.
  - `listFiles` walks with `filepath.WalkDir` and does not follow links.

- [ ] **Step 4: Run the tests.** Same as Step 2. Expected: PASS.

- [ ] **Step 5: Commit.** `feat: read the parts of a plugin or a skill from its tree`

### Task 7: The Servo inspects a link

**Files:**
- Create: `apps/magos/internal/servo/inspect.go`
- Modify: `apps/magos/internal/servo/link.go` (`hello` sends `Extensions`; `serve` handles `protocol.Inspect` on a context that ends with the connection)
- Test: `apps/magos/internal/servo/inspect_test.go`

**Interfaces:**
- Consumes: `mirror`, `hasCommit`, `writeTree`, `gitRunner.output` (Task 5); `readTree`, `listFiles` (Task 6).
- Produces:
  - `var extensionHarnesses = []string{"claude"}`;
  - `(s *servo) inspect(ctx context.Context, c *conn, m protocol.Inspect)`;
  - `(s *servo) inspection(ctx context.Context, m protocol.Inspect) (protocol.Inspected, error)`;
  - the constants `maxDiff = 4 << 20` and `maxFiles = 10000`.

- [ ] **Step 1: Write the failing tests** (`connected` with `fakeHarness`-free `loginOn(t, "/usr/bin:/bin")` and `allowFile`). The repo has the plugin `demo` at commit A, tagged `v1`, and a change of `skills/one/SKILL.md` at commit B, the head.

  - `TestInspectHead`:
    - the `inspected` has the request's id, `Commit` B, `Kind` `plugin`, `Name` `demo`, the skills of the tree, and `Files` with `.claude-plugin/plugin.json`;
    - `extensions/inspect/<id>` is gone after the answer.
  - `TestInspectRefAndDiff`:
    - `Ref` `v1` gives `Commit` A;
    - `From` A gives a `Diff` that holds the changed line, with `DiffCut` unset;
    - with a 5 MiB file added at C, `From` B gives a `Diff` of 4 MiB with `DiffCut` true.
  - `TestInspectNotUTF8`: a file with the bytes `0xff 0xfe` in a text line changes between two commits. The `inspected` encodes, and its diff holds `U+FFFD`.
  - `TestInspectErrors`: each answer holds only `Error`.
    - a `Ref` `-x`: `the ref is not a branch, a tag or a commit`;
    - a `From` that the source does not have: `the source has no commit`;
    - a tree of neither kind;
    - a tree with a link out of it.
  - `TestHelloNamesItsHarnesses`: the hello of the Servo has `Extensions` `["claude"]`.

- [ ] **Step 2: Run them to see them fail.** Run `go -C apps/magos test -count=1 -run 'TestInspect|TestHelloNamesItsHarnesses' ./internal/servo`. Expected: FAIL.

- [ ] **Step 3: Implement.**
  - `inspection`:
    1. It checks `ref`: not `-` first, no space, no control character, at most 256. It checks `from` against the commit pattern.
    2. It holds `lockSource` until step 5 ends. It calls `mirror(ctx, source, true)`, then `git rev-parse --verify --end-of-options <ref or HEAD>^{commit}`.
    3. It writes the tree into `extensions/inspect/<id>`, and removes it after.
    4. It runs `readTree` and `listFiles(dir, maxFiles)`.
    5. With `from`: it calls `hasCommit`, then `git diff --no-color <from> <commit> -- <path or .>`, cut at `maxDiff`.
    6. Each text from git or the disk goes through `strings.ToValidUTF8`.
  - `inspect` sends the result. On an error, or when the encoded `inspected` is longer than `protocol.MaxBodyBytes`, it sends `Inspected{ID, Error}`; the second error is `the answer does not fit in a message`.
  - In `serve`, a `context.WithCancel(ctx)` is cancelled when `serve` returns, and `protocol.Inspect` runs `wg.Go(func() { s.inspect(cctx, c, m) })`.
  - `hello` sets `Extensions` to a copy of `extensionHarnesses`.

- [ ] **Step 4: Run the tests.** Same as Step 2, then `go -C apps/magos test -count=1 ./internal/servo`. Expected: PASS.

- [ ] **Step 5: Commit.** `feat: inspect a skill or a plugin from its link on the Servo`

### Task 8: A Claude Code session gets its items

**Files:**
- Modify: `apps/magos/internal/servo/harness.go` (the `harness` interface; `runProcess`)
- Modify: `apps/magos/internal/servo/extensions.go` (`sessionTrees`)
- Modify: `apps/magos/internal/servo/claude.go`, `apps/magos/internal/servo/claude_lines.go` (`claudeLine.Plugins`, `claudeLine.MCPServers`), `apps/magos/internal/servo/codex.go` (new `command` signature)
- Modify: `apps/magos/internal/servo/fake_claude_test.go` (the init line of `chat`)
- Modify: `apps/magos/internal/servo/claude_cases_test.go`, `apps/magos/internal/servo/claude_test.go` (the expected command line)
- Test: `apps/magos/internal/servo/claude_extensions_test.go`

**Interfaces:**
- Consumes: `commitIn`, `writeTree` (Task 5); `readTree` (Task 6); `extensionHarnesses` (Task 7).
- Produces:
  - `type extTree struct{ item protocol.Extension; dir, kind, name string }`;
  - `type sessionItems struct{ dir string; trees []extTree }`;
  - `(s *servo) sessionTrees(ctx context.Context, sid uuid.UUID, items []protocol.Extension) (sessionItems, error)`;
  - the harness method `command(m protocol.Start, dir string, items sessionItems) ([]string, error)`;
  - `claudeSettings(off []string) string`;
  - `checkoutPlugins(dir string) []string`;
  - `claudeHarness.plugins []string`;
  - `(c *claudeHarness) unloaded(l claudeLine) string`.

- [ ] **Step 1: Write the failing tests:**

  - `TestClaudeGetsItsExtensions`: plugin `demo` (repo 1) and skill `sketch` (repo 2); `fakeHarness(t, "claude", "chat")` and `allowFile`. The `start` has both items, and it runs.
    - `info.Args` is `claudeArgs`, then `--settings`, `claudeSettings(nil)`, `--plugin-dir`, `<ext>/<plugin id>`, `--add-dir`, `<ext>/skills`, `--session-id` and the session id. `<ext>` is `extensions/sessions/<sid>`.
    - `<ext>/skills/.claude/skills/sketch` links to `<ext>/<skill id>`.
    - The bodies are `Taken`, `Started`, `echo`, `TurnEnded`.
    - While it runs, the test writes `<ext>/<plugin id>/extra`. After a stop, `<ext>` is gone, and a second session with the same items has no `extra` in its plugin tree.
  - `TestClaudeTurnsOffTheCheckoutPlugins`: a checkout with `.claude/settings.json` `{"enabledPlugins":{"b@m":true,"a@m":true,"c@m":false}}`, listed in `<Dir>/checkouts`. The `--settings` value is `{"autoMemoryEnabled":false,"disableClaudeAiConnectors":true,"enabledPlugins":{"a@m":false,"b@m":false}}`.
  - `TestClaudeExtensionFailures`: each case is a `start` with items that ends `Ended{failed}`, its text holding the part shown, and that starts no `claude` (no `fake.json`):
    - a commit that the source does not have: `the extension <name>: the source has no commit`;
    - a source that git cannot read (a `file://` URL of a folder that does not exist): `the extension <name>:`;
    - a tree of neither kind: `neither`;
    - two plugins of one name: `two plugins are named demo`;
    - two skills of one name: `two skills are named sketch`;
    - an item path that is missing: `the commit has no folder`.
  - `TestClaudeInitChecks`:
    - with `MAGOS_FAKE_DROP_PLUGINS=1` and the plugin `demo`: `Ended{failed, "Claude Code did not load the plugin demo"}`;
    - with `MAGOS_FAKE_CONNECTOR=1` and no item: `Ended{failed, "Claude Code gave the session the connector claude.ai Mail of the claude.ai account: update Claude Code"}`.
  - `TestCodexSkipsExtensions`: a `codex` start with items. The command line of codex does not change, and the log has one `[WARN]` that names the skipped items.
  - `TestClaudeStartsIsolated` and `claudeRecordings.args`: the expected line is `claudeArgs` + `--settings` + `claudeSettings(nil)` + `--session-id` + the id.

- [ ] **Step 2: Run them to see them fail.** Run `go -C apps/magos test -count=1 -run 'TestClaude|TestCodexSkipsExtensions' ./internal/servo`. Expected: FAIL.

- [ ] **Step 3: Implement.**
  - `claudeArgs` loses `--strict-mcp-config` and the `--settings` pair.
  - `claudeSettings` writes `autoMemoryEnabled` false, `disableClaudeAiConnectors` true, and with `off`, `enabledPlugins` with each key `false`, in sorted order.
  - `checkoutPlugins` reads `<dir>/.claude/settings.json` and gives the sorted keys of `enabledPlugins` whose value is `true`. With no file or bad JSON it gives nil.
  - `command` appends:
    1. `--settings` and its JSON;
    2. `--plugin-dir <tree>` for each plugin, in item order;
    3. the links of the skills, and `--add-dir <items.dir>/skills` once when there is a skill;
    4. `--session-id`.
    It keeps the plugin names in `c.plugins`.
  - `line` checks `unloaded` on each `init` line before its events. A reason emits `failed(reason)` and gives false.
  - `sessionTrees`:
    - each item holds `lockSource` of its source, and goes through `commitIn`, then `writeTree` into `<ext>/<item id>`, which it removes first;
    - then `readTree` gives its kind and name;
    - an error becomes `the extension <item.Name>: <error>`;
    - then the duplicate checks.
  - `runProcess`:
    - with `m.Extensions` for a harness in `extensionHarnesses`, it calls `sessionTrees` before `command` and removes `<ext>` with `defer`;
    - for another harness it logs `[WARN] session <sid>: <harness> skips the <n> skills and plugins of its place`;
    - a failure emits `failed`, or nothing when `s.stopped(ctx, sid)`.
  - The fake `chat` writes `"plugins"`, with the `name` of each `--plugin-dir` tree's `plugin.json` unless `MAGOS_FAKE_DROP_PLUGINS=1`. With `MAGOS_FAKE_CONNECTOR=1` it writes `"mcp_servers":[{"name":"claude.ai Mail","status":"pending","source":"claudeai"}]`.

- [ ] **Step 4: Run the tests.** Same as Step 2, then `go -C apps/magos test -count=1 ./internal/servo`, including `TestClaudeCases` (replay). Expected: PASS.

- [ ] **Step 5: Commit.** `feat: give a Claude Code session the plugins and skills of its place, with no connector of the account`

### Task 9: The docs and the check

**Files:**
- Create: `docs/adr/0017-how-a-session-gets-skills-and-plugins.md`
- Modify: `docs/adr/0012-how-the-servo-starts-a-harness-session.md`, `docs/adr/0009-where-the-core-keeps-workspaces-projects-and-grants.md`, `docs/adr/0003-control-protocol-v1.md`, `docs/adr/0011-*.md`, `docs/adr/0015-what-keeps-another-user-out-of-the-core-and-the-servo.md`, `docs/ARCHITECTURE.md`

- [ ] **Step 1: Load `craft:architecture`**, and read its `adrs.md`: a changed ADR gets an `## Updates` line `- 2026-12-18 #94: <section>. Was: "<old words>".`, and the old choice goes into *Options considered*.

- [ ] **Step 2: Write ADR 0017** with the template, status `accepted`. It holds the part that is the same for each harness:
  - the library in the core and its two commands;
  - an update as a new add;
  - the Servo fetches and inspects;
  - the mirror with `gc.auto=0`, and a new tree for each session;
  - the checks of a source, a ref and a tree;
  - `Hello.extensions` as a list of harnesses;
  - git as a requirement of a Servo that gets items.

  *Options considered* takes the dropped approaches of the spec.

- [ ] **Step 3: Rewrite the changed ADRs:**
  - **ADR 0012:** the Claude Code flags. `--strict-mcp-config` is dropped for `disableClaudeAiConnectors`; `--plugin-dir` and `--add-dir` come in; the plugins that the checkout turns on go off; the `init` check is added; the login `PATH` is taken before the first git. Its *Context* and *Consequences* lines that the spec names change. The Codex line names #133.
  - **ADR 0009:** the table `extensions` joins the tables beside the log, and the `dispatched` entry records the items.
  - **ADR 0003:** the new commands, `inspect` with its outcomes, and why v1 holds.
  - **ADR 0011:** `go.yaml.in/yaml/v3` is a direct dependency, for a frontmatter.
  - **ADR 0015:** the modes of `extensions`: git's own objects, and 0700 for an executable file.
- [ ] **Step 4: Update `docs/ARCHITECTURE.md`:**
  - the codemap: `extensions.go`, `store_extensions.go` and `inspect.go` of the core; `git.go`, `extensions.go`, `tree.go` and `inspect.go` of the Servo;
  - the `extensions` folder of the Servo's data;
  - the bird's-eye view: a Claude Code session gets the skills and plugins of its place;
  - the exception to 0600 in *The data folders*;
  - the link of ADR 0017.

- [ ] **Step 5: Run the check.** Run `PATH=$HOME/go/bin:$PATH make check`. Expected: it passes, with the lines that say what Linux skips, if any.

- [ ] **Step 6: Commit.** `docs: record how a session gets the skills and plugins of Magos's library`

- [ ] **Step 7: The check by hand, once, on the owner's Mac.**
  1. Run a core and a Servo of the branch on `~/.magos-dev`, as `apps/magos/AGENTS.md` says. The file `~/.magos-dev/servo/checkouts` has the line `magos-ai/magos <the path of this worktree>`.
  2. Write JSON lines into `nc -U ~/.magos-dev/core/magos.sock`:
     1. a `hello` of the app;
     2. an `addWorkspace`;
     3. an `addGrant` of `github` `magos-ai/magos` to it;
     4. an `inspect` of `https://github.com/kalinichenko88/craft-skills.git` at the tag of its last release;
     5. an `addExtension` of it at the commit of that `inspected`;
     6. a `dispatch` of `claude`, with that workspace and the repository `magos-ai/magos`, and the prompt "List the skills whose names start with craft:, then stop."
  3. The `init` line in the harness log of the session (`~/.magos-dev/servo/logs/<session>.txt`):
     - lists the plugin `craft`, with source `craft@inline`, and its skills;
     - lists no server with the source `claudeai`;
     - lists no plugin, skill or server of the person's own install; a plugin with the source `@builtin` comes with Claude Code itself.
  4. The answer names `craft:` skills.
