# Connect repositories and organizations, and clone them on the Servo: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** the person connects GitHub organizations and repositories to a workspace or a project on the page of its main agent, and a Servo clones a granted repository into its own data folder.

**Architecture:** the core holds the connectors as an embedded data file, checks grants by one general path rule, and gives the Servo a clone address in `Start`. The Servo clones into `<servo data>/repos/<connector>/<repository>`, and runs the list command of a connector for a fetch. The Mac app shows the grants on a new settings page of a main agent, adds them in a sheet with native suggestions, and removes them.

**Tech Stack:** Go (core, Servo, protocol generator), SwiftUI on macOS 27 (app), SQLite through modernc, the JSON-lines control protocol v1.

**Spec:** `docs/superpowers/specs/2026-12-18-connect-repositories-design.md`. Read it with this plan: the plan gives the names, the spec gives the reasons and the texts.

## Global Constraints

- Code, comments, commits: English. Commit subject `type: sentence`, no `Co-Authored-By`.
- Before each `.go` edit: the `craft:go-conventions` skill. Before each Swift edit: the skills of `apps/mac/AGENTS.md` (`swiftui-specialist` first).
- No Go or Swift code names GitHub: only `connectors.json`, `connectors_test.go` and the recordings in `servo/testdata`. Core tests name the connector `builtIn.list[0].ID`; store and Servo tests use a neutral id, as `acme-git`. The Swift tests are outside the check, as `apps/mac/Tests`.
- A path: at most 400 characters; a hint: at most 1000, as today; a connector id: 1 to 40 of `a-z`, `0-9`, `-`.
- The list command: at most 60 s, its stdout at most one part, 1 MiB (`partBytes`).
- Suggestions: at most 8 rows, the parents first.
- The sheet: 440 wide, as `NewProjectSheet`.
- git env: `GIT_TERMINAL_PROMPT=0`, `GIT_ALLOW_PROTOCOL=https` (tests: `https:file`).
- The repository's gate: `PATH=$HOME/go/bin:$PATH make check`.
- The texts of the app, verbatim: "Connected", "Connected to <project>", "From <workspace>", "Each project of <workspace> gets these.", "The agents of <project> use these first.", "Change in <workspace> ›", "Connect…", "Disconnect", "Nothing is connected to <name> yet.", "Each agent of <name> can work in what you connect here.", "Connect to <name>", "Hint for the agents", "Loading suggestions…", "No suggestions: <reason>", "The main agent of the workspace <workspace>", "The main agent of the project <project>, in <workspace>".

## Review Focus

1. A resource typed as `Acme/Shop ` (case, spaces): the core keeps `acme/shop`, and the app's row shows `acme/shop` before and after the next welcome. Test in Task 7.
2. The core restarts while the sheet waits: `addGrant` goes again after the welcome, `alreadyDone` closes the sheet. Test in Task 7.
3. A folder `repos/github/acme/shop` with no `.git` (a person deleted it by half): the session fails with "the folder <path> is no clone: delete it", it never runs in it. Test in Task 5.
4. `gh` lists nothing (a new account): no popup, no error line, Connect works as typed. Test in Task 7.
5. The same repository on the workspace and on the project: both pages show it; Disconnect on the project's row leaves the workspace's grant. Test in Task 7.

---

### Task 1: The protocol gets the connectors, the connector of a dispatch and the clone address

**Files:**
- Modify: `packages/protocol/schema.json` (the types `Welcome`, `Dispatch`, `Fetch`, `Start`, `Dispatched`)
- Modify: `packages/protocol/samples.jsonl` (the lines of `dispatch`, `entry` with `Dispatched`, `start`; new lines)
- Generated: `apps/magos/internal/protocol/protocol.go`, the Swift types of `packages/protocol/Sources`

**Interfaces:**
- Produces, in `schema.json` `types`:
  - `"Connector": {"id": "string", "title": "string", "resource": "string?", "example": "string?", "help": "string?", "many": "string?", "one": "string?", "list": "bool?"}`
  - `Welcome` + `"connectors": "[Connector]?"`
  - `Dispatch` + `"connector": "string?"`; `Dispatched` + `"connector": "string?"`
  - `Start` + `"connector": "string?", "clone": "string?"`
  - `Fetch` + `"connector": "string?", "command": "[string]?"`
- Go: `protocol.Connector`, and the new optional fields as pointers, as `Welcome.Servos` is (`*[]protocol.Connector`, `*string`, `*[]string`).

- [ ] **Step 1:** Add the fields and the type to `schema.json`.
- [ ] **Step 2:** Add to `samples.jsonl`: a `welcome` with `"connectors":[{"id":"github","title":"GitHub","many":"all repositories","one":"one repository","list":true}]`; a `dispatch` with `"connector":"github","repository":"magos-ai/magos"`; a `start` with `"connector":"github","clone":"https://github.com/magos-ai/magos.git"`; a `fetch` with `"connector":"github"`, and one with `"command":["gh","api","user/repos"]`. Give the existing `dispatch` line at `:47` its connector.
- [ ] **Step 3:** Run `go -C apps/magos generate ./...`. Expected: the Go and Swift types change, no other file.
- [ ] **Step 4:** Run `PATH=$HOME/go/bin:$PATH make check-magos`, and `swift test --package-path packages/protocol`. Expected: PASS (the sample and generator tests read the new lines).
- [ ] **Step 5:** Commit: `feat: add connectors, the connector of a dispatch and the clone address to the protocol`.

### Task 2: The core reads its connectors and checks grants by a path rule

**Files:**
- Create: `apps/magos/internal/core/connectors.json` (the entry of the spec, verbatim)
- Create: `apps/magos/internal/core/connectors.go`
- Create: `apps/magos/internal/core/connectors_test.go`
- Modify: `apps/magos/internal/core/workspaces.go:14-16,97-108,253-266` (drop `githubPattern` and `githubResource`, add `cleanPath`)
- Modify: `apps/magos/internal/core/store_workspaces.go:135-148` (`covers`)
- Modify: `apps/magos/internal/core/clients.go:55-74` (the welcome)
- Modify: `apps/magos/internal/core/core.go:48-80` (`Run` returns the load error)
- Test: `apps/magos/internal/core/workspaces_test.go`

**Interfaces:**
- Produces:
  - `type connectorEntry struct { ID, Title string; Resource, Example, Help, Many, One *string; Clone string; List []string }` (JSON names of the spec's file).
  - `type connectors struct { byID map[string]connectorEntry; list []protocol.Connector }`
  - `func loadConnectors(data []byte) (connectors, error)`: refuses an id not `^[a-z0-9-]{1,40}$`, an empty title, a repeated id, a `clone` that does not start with `https://` or holds no `{path}`, and an empty `list` that is not absent. `list` of `protocol.Connector` is `true` when `List` is not empty.
  - `var builtIn, builtInErr = loadConnectors(connectorsFile)` with `//go:embed connectors.json`; `Run` returns `builtInErr` before it listens.
  - `func (c connectors) entry(id string) (connectorEntry, bool)`
  - `func (c connectors) cloneAddress(id, path string) (string, bool)`: `Clone` with `{path}` replaced by the parts, each `url.PathEscape`d, joined by `/`; false when the entry has no clone.
  - `func cleanPath(s string) (string, string)`: the trimmed, lower-case path and "" or the fixed reason: "it is empty", "a part is empty", "a part is . or ..", "it holds a \\, a space or a character that does not print", "it is longer than 400 characters". A character fails when `!unicode.IsPrint(r) || r == ' '`.
  - `func parents(path string) []string`: `a/b/c` → `["a", "a/b", "a/b/c"]`.
  - `func (s *store) covers(workspace uuid.UUID, project *uuid.UUID, connector, path string) (bool, error)`: `connector = ?` and `resource IN (` one `?` per parent `)`.
- Welcome: `welcome.Connectors = &builtIn.list` beside `Workspaces`.

- [ ] **Step 1: Write the failing tests**
  - `TestConnectorsFile`: `loadConnectors(connectorsFile)` has no error and one entry `github` with `Clone` `https://github.com/{path}.git`; `builtIn.cloneAddress("github", "acme/shop")` is `https://github.com/acme/shop.git`; `cloneAddress("github", "a b/c#d")` escapes to `https://github.com/a%20b/c%23d.git`.
  - `TestLoadConnectorsRefuses`: one row per refusal above, each `require.Error`.
  - `TestCleanPath`: `" Acme/Shop "` → `"acme/shop"`, ""; `"a//b"`, `"/a"`, `"a/"` → "a part is empty"; `"a/.."`, `"./a"` → "a part is . or .."; `"a b"`, `"a\\b"`, `"a\u200bb"`, `"a\u202eb"`, `"a\tb"` → the character reason; 401 × `a` → the length reason; `"gitlab-group/sub/proj"` → itself, "".
  - In `TestWorkspaceCommands`: the rows of a refused resource now want "refused: the resource is not a path: <why>"; a connector `"gitlab"` wants "refused: the core does not know the connector"; a resource `"a/b/c"` is done.
  - In `TestWorkspacesInTheWelcome`: the welcome holds `Connectors` with the one entry, `List` true, and no `clone` or command field exists on `protocol.Connector`.
  - Each `"github"` of the core's tests becomes `builtIn.list[0].ID`, and of `store_test.go` the neutral `"acme-git"`. A helper `withConnectors(t *testing.T, json string)` sets `builtIn` and puts it back with `t.Cleanup` (no test of the package runs in parallel); Tasks 3 and 4 use it with `[{"id":"plain","title":"Plain"}]`.
- [ ] **Step 2:** Run `go -C apps/magos test -count=1 ./internal/core -run 'Connectors|CleanPath|WorkspaceCommands|WorkspacesInTheWelcome'`. Expected: FAIL (undefined names).
- [ ] **Step 3:** Implement the interfaces above. `addGrant` checks `builtIn.entry(m.Connector)` in place of `m.Connector != "github"`, then `cleanPath(m.Resource)` with the prefix "the resource is not a path: ". The Kelvin comment and test row go.
- [ ] **Step 4:** Run the tests of Step 2. Expected: PASS.
- [ ] **Step 5:** Commit: `feat: check a grant of each connector of the core by one path rule`.

### Task 3: A dispatch names its connector, and the start carries the clone address

**Files:**
- Modify: `apps/magos/internal/core/workspaces.go:111-156` (`scope`)
- Modify: `apps/magos/internal/core/commands.go:128-133` (`Dispatched`), `:248-253` (`forwardOf`)
- Test: `apps/magos/internal/core/workspaces_test.go` (`TestDispatchScope`, `TestDispatchAfterTheGrant`)

**Interfaces:**
- Consumes: `builtIn.entry`, `builtIn.cloneAddress`, `cleanPath`, `store.covers` (Task 2).
- `scope` order for a repository: no connector → "a repository needs its connector"; unknown → "the core does not know the connector"; entry with no `Clone` → "the connector has no clone address"; `cleanPath` → "the repository is not a path: <why>"; then `covers`, else "no grant of the project or of its workspace covers <path>". `d.Repository` becomes the clean path.
- `Dispatched.Connector = d.Connector`. `forwardOf` sets `Start.Connector` and `Start.Clone` (from `builtIn.cloneAddress`) when the entry has a repository and a connector; else both nil.

- [ ] **Step 1: Write the failing tests.** In `TestDispatchScope` each dispatch with a repository gets `Connector: new("github")`; the wanted `Start` gets `Connector` and `Clone: new("https://github.com/" + repo + ".git")`; the wanted `Dispatched` gets `Connector`. New rows: "no connector" (repository, no connector) → "refused: a repository needs its connector"; "unknown connector" → "refused: the core does not know the connector"; "no clone address" (`withConnectors` with `plain` and `github`, a grant `W0 acme` of `plain`, a dispatch of `plain`) → "refused: the connector has no clone address"; "other connector" (the grant `W0 acme` of `plain`, a dispatch of `github` `acme/shop`) → no grant; "deep path" (grant `W0 acme`, repository `acme/group/proj`) → done; "sibling name" (grant `W0 acme/b`, repository `acme/bc`) → no grant. The rows "owner as repository" and "managed user" go (a path has no GitHub form; `magos-ai` alone is covered by a grant of `magos-ai`); the "Kelvin sign" row goes; "dot name" wants "refused: the repository is not a path: a part is . or ..".
- [ ] **Step 2:** Run `go -C apps/magos test -count=1 ./internal/core -run 'DispatchScope|DispatchAfterTheGrant'`. Expected: FAIL.
- [ ] **Step 3:** Implement as in Interfaces.
- [ ] **Step 4:** Run Step 2's command, then `go -C apps/magos test -count=1 ./internal/core`. Expected: PASS.
- [ ] **Step 5:** Commit: `feat: name the connector of a dispatch and send the Servo its clone address`.

### Task 4: The core forwards the list of a connector to a Servo

**Files:**
- Modify: `apps/magos/internal/core/fetch.go:20-57` (`startFetch`)
- Test: `apps/magos/internal/core/fetch_test.go`

**Interfaces:**
- A client's fetch names exactly one of `File`, `Session`, `Connector`, else "a fetch names one file, one session or one connector". A client's `Command` → "a client sends no command".
- A connector: `builtIn.entry` unknown → "the core does not know the connector"; no `List` → "the connector gives no list"; the Servo is the first of `slices.SortedFunc(maps.Keys(c.servos), uuid.UUID.Compare)`, none → `unavailable`, "no Servo is online". The forward is `protocol.Fetch{ID: id, Command: &argv}` with a copy of `List`. The rest of `fetch.go` is unchanged.

- [ ] **Step 1: Write the failing tests.** `TestFetchList`: a fake Servo gets `Fetch{Command: ["gh","api","--paginate","user/repos?per_page=100","--jq",".[].full_name"]}`, answers one last part `"Acme/Shop\n"`, and the client gets that part and `done`. `TestFetchListRefused`: rows for a client `Command`, two names (`File` and `Connector`), an unknown connector, a connector with no list (`withConnectors` with `plain`), each with its reason; no Servo → `unavailable`, "no Servo is online".
- [ ] **Step 2:** Run `go -C apps/magos test -count=1 ./internal/core -run FetchList`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run `go -C apps/magos test -count=1 ./internal/core`. Expected: PASS.
- [ ] **Step 5:** Commit: `feat: forward the list of a connector's resources to a Servo`.

### Task 5: The Servo runs commands in a group of their own, and clones a repository

**Files:**
- Create: `apps/magos/internal/servo/command.go`, `apps/magos/internal/servo/command_test.go`
- Create: `apps/magos/internal/servo/clone.go`, `apps/magos/internal/servo/clone_test.go`
- Modify: `apps/magos/internal/servo/process.go:54-150` (the `once` out, `loginPath` on `runCommand`)
- Modify: `apps/magos/internal/servo/folder.go` (drop `checkout`), `folder_test.go` (drop `TestCheckout`)
- Modify: `apps/magos/internal/servo/harness.go:65-72` (the call of `sessionDir`, a cancel during the clone)
- Modify: `apps/magos/internal/servo/servo.go:20-40,93-115` (`shell`, `gitProtocols`, the folder `repos`)
- Modify: `apps/magos/main_test.go:604` (`repos` among the folders of the Servo)

**Interfaces:**
- `func runCommand(ctx context.Context, dir string, argv, env []string, limit time.Duration) (stdout, stderr []byte, err error)`: `exec.LookPath(argv[0])` (its error wraps `exec.ErrNotFound`), `Setsid`, `Cancel` sends SIGTERM to the group, `WaitDelay` 1 s, SIGKILL to the group after the wait, as `loginPath` does now; `limit` 0 means none; `env` nil means `os.Environ()`. `loginPath` runs on it and keeps its tests.
- `func firstLine(b []byte) string` and `func lastLine(b []byte) string`: the first and the last line that is not empty, trimmed.
- servo fields: `shell string` (as `execStarter.shell`), `gitProtocols string` = `"https"`, `pathOnce sync.Once`.
- `func (s *servo) usePath()`: the body of the old `once.Do`, with `s.shell`, run once per servo. `execStarter` gets `usePath func()`, set by `newServo` to `s.usePath`, and calls it where the `once` was; its field `once` goes. (Not a package `sync.Once`: a test needs a servo with a shell of its own.)
- `func (s *servo) sessionDir(ctx context.Context, sid uuid.UUID, m protocol.Start) (string, error)`: no repository → `sessions/<sid>` as now; a repository with no `Clone` or no `Connector` → "the core sent no clone address: update the core"; else `s.cloneDir(ctx, *m.Connector, *m.Repository, *m.Clone)`.
- `func (s *servo) cloneDir(ctx context.Context, connector, repository, address string) (string, error)`: the checks of the spec (connector form; parts not empty, `.`, `..`, `.git`), `os.OpenRoot(<Dir>/repos)`; `.git` there → the folder; a folder there with no `.git` → "the folder <path> is no clone: delete it"; else `s.usePath()`, a new `repos/.clone-<uuid>`, `runCommand(ctx, <Dir>/repos, ["git","clone","--quiet","--",address,<temp>], env + GIT_TERMINAL_PROMPT=0 + GIT_ALLOW_PROTOCOL=<s.gitProtocols>, 0)`, then `MkdirAll` of the parent and `Rename` through the root; a failed rename with `.git` in place removes the temp and gives the folder. A failed clone removes the temp and gives `lastLine(stderr)`, or `err.Error()` when stderr is empty.
- `runProcess`: when `sessionDir` fails and `ctx` is done, the session ends as a stop before its start ends it (`sessions.go:182-190`); else as failed with the error.
- `newServo` makes `repos` and removes each `repos/.clone-*`.

- [ ] **Step 1: Write the failing tests.**
  - `TestRunCommand`: `sh -c 'echo out; echo err >&2; exit 3'` gives `out\n`, `err\n` and an exit error; a missing binary gives an error that `errors.Is(err, exec.ErrNotFound)`; `sh -c 'sleep 30 & wait'` with limit 200 ms ends in under 3 s and its child is gone (check with `kill -0` of the pid that it echoed).
  - `TestCloneDir` (needs `git`; `t.Skip` when `exec.LookPath("git")` fails): a bare repository made in `t.TempDir()` with one commit; `s.gitProtocols = "https:file"`; the first `cloneDir` with `file://<bare>` makes `repos/github/acme/shop/.git`; the second gives the same folder and runs no git (the bare is removed before it); two calls at once from two goroutines both give the folder, and `repos` holds no `.clone-*` after.
  - `TestCloneDirRefuses`: rows for the connector `Git Hub`, the parts `..`, `.git`, `a//b`; a link `repos/github/out` to a folder outside, then repository `out/x` → error, nothing made outside; a folder `repos/github/acme/half` with no `.git` → "the folder … is no clone: delete it"; an address `ext::sh -c touch%20/tmp/x` → git refuses (no file made); a bad `file://` path → git's last line of stderr, and no temp left.
  - `TestCloneStop`: with `s.gitProtocols = "ext"`, a `cloneDir` of the address `ext::sh -c sleep% 30` whose ctx is cancelled 100 ms in returns within 3 s, `errors.Is(err, context.Canceled)`, and leaves no temp.
  - `TestStartWithNoCloneAddress`: a `Start` with `Repository` and no `Clone` ends the session failed with "the core sent no clone address: update the core".
  - `TestCloneUsesLoginPath`: `s.shell` is a script that prints the marks of `loginScript` around a folder that holds a fake `git`, which writes a file and fails; `cloneDir` runs that `git` (the file exists), with no harness started before.
  - `TestNewServoRemovesOldClones`: a `repos/.clone-x` made before `newServo` is gone after it.
- [ ] **Step 2:** Run `go -C apps/magos test -count=1 ./internal/servo -run 'RunCommand|CloneDir|CloneStop|NoCloneAddress|OldClones'`. Expected: FAIL.
- [ ] **Step 3:** Implement the interfaces. Run `go -C apps/magos generate ./...` if the `starter` interface changed (it should not).
- [ ] **Step 4:** Run `go -C apps/magos test -race -count=1 ./internal/servo ./`. Expected: PASS, with `TestTwoProcesses` and the I-3 test.
- [ ] **Step 5:** Commit: `feat: clone a granted repository into the data folder of the Servo`.

### Task 6: The Servo runs the list command of a fetch

**Files:**
- Modify: `apps/magos/internal/servo/files.go:70-92` (`fetch`)
- Create: `apps/magos/internal/servo/list.go`, `apps/magos/internal/servo/list_test.go`

**Interfaces:**
- Consumes: `runCommand`, `s.usePath`, `firstLine` (Task 5).
- `const listWait = 60 * time.Second`.
- `func (s *servo) list(c *conn, m protocol.Fetch)`: its context ends at `c.done`; `s.usePath()`; `runCommand(ctx, s.cfg.Dir, *m.Command, nil, listWait)`; success with `len(out) <= partBytes` → `c.write(Part{ID, Data: out, Last: true})`; longer → error "the list is longer than 1 MiB"; `exec.ErrNotFound` → "<bin> is not on the PATH of the login shell"; another error → `firstLine(stderr)`, or `err.Error()` when stderr is empty. `fetch` calls it first when `m.Command != nil`.

- [ ] **Step 1: Write the failing tests** with a `conn` over `net.Pipe`, as `files_test`/`servo_test` read parts: `TestListOnePart` (`printf 'Acme/Shop\nacme/x\n'` → one last part with those bytes); `TestListFailure` (`sh -c 'echo "To get started with GitHub CLI, please run:  gh auth login" >&2; echo "Alternatively, populate the GH_TOKEN" >&2; exit 4'` → the error is the first line); `TestListTooLong` (`head -c 1048577 /dev/zero` → "the list is longer than 1 MiB"); `TestListNotFound` (`no-such-bin-37` → "no-such-bin-37 is not on the PATH of the login shell"); `TestListEndsWithItsConnection` (`sleep 30`, close the conn, the process is gone within 3 s).
- [ ] **Step 2:** Run `go -C apps/magos test -count=1 ./internal/servo -run List`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run `PATH=$HOME/go/bin:$PATH make check-magos`. Expected: PASS, lint at zero issues.
- [ ] **Step 5:** Commit: `feat: run the list command of a connector on the Servo`.

### Task 7: The app keeps the connectors, the lists and the grants

**Files:**
- Modify: `apps/mac/Sources/Magos/Helper/CoreLink.swift` (welcome, `part`, `fetch`)
- Modify: `apps/mac/Sources/Magos/Workspaces/WorkspaceStore.swift`
- Create: `apps/mac/Sources/Magos/Workspaces/Resources.swift` (the list and its kinds)
- Modify: `apps/mac/Sources/Magos/AppDelegate.swift:11` (the fetch closure)
- Test: `apps/mac/Tests/MagosTests/WorkspaceStoreTests.swift`, `apps/mac/Tests/MagosTests/CoreLinkTests.swift`, `apps/mac/Tests/MagosTests/ResourcesTests.swift`

**Interfaces:**
- `CoreLink.fetch(_ fetch: Fetch) async -> (CommandResult, Data)`: keeps a buffer by id, `case .part` appends `part.data`, the result ends it. At each welcome, before the resend of the pending commands, each buffer empties: the fetch goes again whole.
- `WorkspaceStore.init(send:fetch:)`, `fetch: @MainActor (Fetch) async -> (CommandResult, Data)`, default an `unavailable` result.
- `WorkspaceStore.replace(_ list: [Workspace], connectors: [Connector])`; `private(set) var connectors: [Connector]`.
- `enum GrantOwner: Hashable { case workspace(UUID), project(UUID) }`; `Sheet` + `case connect(GrantOwner)`.
- `func addGrant(to owner: GrantOwner, connector: String, resource: String, hint: String) -> UUID`: trims both, lower-cases the resource, sends `addGrant`; at `done`/`alreadyDone` appends `Grant(id:connector:resource:hint:)` to the owner's list unless it holds the id; else `refusals[id]`. Uses `finish(_:id:kind:append:)` with kind "grant".
- `func removeGrant(_ grant: UUID, from owner: GrantOwner)`: `removing` holds the grant id until the result; `done`/`alreadyDone` removes it from the list; else `refusals[grant]`.
- `struct ResourceList: Equatable { var paths: [String] = []; var loading = false; var failure: String? }`; `private(set) var resources: [String: ResourceList]` by connector id.
- `func loadResources() async`: for each connector with `list == true`, `loading = true`, keeps the old `paths`; at `done` the lines of the data, trimmed, lower-cased, unique, in order, and `failure = nil`; else `failure = result.reason ?? "the list did not come"`; `loading = false`.
- In `Resources.swift`: `func kind(of resource: String, in paths: [String], connector: Connector) -> String?` (`many` when a path starts with `resource + "/"`, `one` when `paths` holds it, else nil) and `func suggestions(for text: String, in paths: [String]) -> (many: [String], one: [String])` (the proper parents of the paths, unique, then the paths, each holding the lower-cased trimmed text; 8 at most, the parents first).

- [ ] **Step 1: Write the failing tests.**
  - `ResourcesTests`: with paths `["acme/shop","acme/shop-admin","ivan-k/dotfiles","magos-ai/magos"]`: `kind("acme")` = "all repositories", `kind("acme/shop")` = "one repository", `kind("other")` = nil; `suggestions(for: " SH")` = (many: [], one: ["acme/shop","acme/shop-admin"]); `suggestions(for: "")` = (many: ["acme","ivan-k","magos-ai"], one: the 4 paths); with 10 paths of one owner, `suggestions(for: "")` has 1 parent and 7 paths; a path `g/sub/proj` gives the parents `g` and `g/sub`.
  - `WorkspaceStoreTests`: `testAddGrantAppendsOnDone` (resource `" Acme/Shop "` → the workspace's grants hold `acme/shop` with the command id); `testAddGrantRefusalStays` (refused → `refusals[id]` is the reason, no grant); `testAddGrantAlreadyDoneAfterResend` (the fake answers `alreadyDone` → the grant is there once); `testRemoveGrantDropsRow` (a project and its workspace both hold `acme/shop`; removing the project's leaves the workspace's); `testLoadResources` (data `"Acme/Shop\nacme/shop\n\nivan-k/x\n"` → paths `["acme/shop","ivan-k/x"]`); `testLoadResourcesFailureKeepsPaths` (a second load refused with "To get started…" keeps the paths and sets `failure`); `testLoadResourcesEmpty` (data "" → paths empty, failure nil).
  - `CoreLinkTests`: `testFetchJoinsParts` over `FakeCore` (two parts then `done` → the data of both); `testFetchStartsAgainAfterWelcome` (one part, the link drops, a new welcome, the resend, two parts, `done` → only the second run's data).
- [ ] **Step 2:** Run `swift test --package-path apps/mac --filter 'ResourcesTests|WorkspaceStoreTests|CoreLinkTests'`. Expected: FAIL.
- [ ] **Step 3:** Implement the interfaces.
- [ ] **Step 4:** Run Step 2's command. Expected: PASS.
- [ ] **Step 5:** Commit: `feat: keep the connectors, the resource lists and the grants in the app`.

### Task 8: The settings page, the inspector row and the sheet Connect

**Files:**
- Modify: `apps/mac/Sources/Magos/Window/WindowPlaces.swift:202-204` (`Page.settings`)
- Modify: `apps/mac/Sources/Magos/Window/AgentInspector.swift`
- Create: `apps/mac/Sources/Magos/Window/AgentSettingsPage.swift`
- Create: `apps/mac/Sources/Magos/Workspaces/ConnectSheet.swift`
- Modify: `apps/mac/Sources/Magos/Window/MainView.swift:74-76,98-102,139-147`
- Test: `apps/mac/Tests/MagosTests/WindowPlacesTests.swift`

**Interfaces:**
- Consumes: Task 7's store API.
- `enum Page: Hashable { case task(UUID); case settings }`.
- `AgentInspector(showsChat:showsSettings:sessions:path:)`; row `Label("Settings", systemImage: "gearshape")` under Chat, lit when `path.last == .settings`; a click sets `path = [.settings]`. `showsSettings` is true only for a main agent.
- `struct AgentSettingsPage: View` with `workspace: Workspace`, `project: Project?`, `workspaces: WorkspaceStore`, `openWorkspacePage: () -> Void`; a `Form` with `.formStyle(.grouped)` as `TaskPage`; `.task { await workspaces.loadResources() }`.
- `struct ConnectSheet: View` with `workspaces: WorkspaceStore`, `owner: GrantOwner`: the layout and the waiting of `NewProjectSheet`; the resource field gets `.textInputSuggestions { … }` with `Section` per kind and `.textInputCompletion(path)` per row.
- `MainView`: `page(.settings)` shows `AgentSettingsPage`; `openWorkspacePage` does `places.choose(.main, in: workspace)`, then `places[path: workspace.mainAgent.id] = [.settings]`; the sheet `case .connect(let owner)` shows `ConnectSheet`.

- [ ] **Step 1: Spike (5 min); it decides the header rule of Step 4.** In `ConnectSheet` first draft, a field with `textInputSuggestions` holding two `Section("All repositories")`/`Section("One repository")` with fixed rows; `swift run --package-path apps/mac` against a scratch core; open the sheet. Record in the commit message whether macOS draws the headers. No header → the list is flat, the parents first (spec).
- [ ] **Step 2: Write the failing test.** `WindowPlacesTests.testSettingsPageStack`: `places[path: agent] = [.settings]`, then `back(for: agent)` empties it; `choose(.main, in: w)` then `[.settings]` on the main agent opens the settings of the workspace.
- [ ] **Step 3:** Run `swift test --package-path apps/mac --filter WindowPlacesTests`. Expected: FAIL.
- [ ] **Step 4:** Implement the page, the row and the sheet, with the texts of *Global Constraints* and the layout of the canvas, variant A. With no connector in the store (an older core), the page shows the grants by the connector's id and no Connect…. The rows of a project's "From <workspace>" group have no Disconnect. The head: `AgentFace` of the agent, its name in `.title2.weight(.semibold)`, and "The main agent of the workspace <workspace>" or "The main agent of the project <project>, in <workspace>" in `.secondary`. The kind comes from `kind(of:in:connector:)`. A section header of the suggestions is `many` or `one` with its first letter in upper case; an entry with neither gives a `Section` with no header. Disconnect keeps its width, its spinner in a reserved 16 pt slot; the refusal of a row under it in red.
- [ ] **Step 5:** Run `swift test --package-path apps/mac`, and `swift format lint --strict --recursive apps/mac/Sources apps/mac/Tests`. Expected: PASS.
- [ ] **Step 6:** Commit: `feat: show the connections on the settings page of a main agent, and connect in a sheet`.

### Task 9: Walk the app, and show the owner each screen

**Files:** none in the repository; screenshots in the session's scratchpad.

- [ ] **Step 1:** Run a scratch core and Servo: `go -C apps/magos run . serve --data ~/.magos-dev/core` and `go -C apps/magos run . servo --data ~/.magos-dev/servo --core ~/.magos-dev/core/magos.sock`.
- [ ] **Step 2:** Run the app on it: `MAGOS_CORE_DATA=$HOME/.magos-dev/core swift run --package-path apps/mac`, walked as the note *Walking the Mac app here* says (the active window, `screencapture -l`).
- [ ] **Step 3:** Capture each state of the canvas: the empty page of Work; Connect… with suggestions from the person's `gh` (loading, then the list); a typed name not in the list; the refusal of a duplicate; the page of Work with two grants; the page of a project with its own and "From Work"; Disconnect with its spinner; the page with no `gh` (Servo run with `PATH=/usr/bin:/bin` and a `SHELL` that gives that PATH).
- [ ] **Step 4:** Prove the clone by hand: a short script writes `hello` (role app) and a `dispatch` with `harness: "script"`, `connector: "github"`, `repository: "<a small public repository granted in Step 3>"` to the scratch socket; check `~/.magos-dev/servo/repos/github/<repository>/.git`.
- [ ] **Step 5:** Send the owner the screenshots, side by side with the canvas, before the review.

### Task 10: The documents

**Files:**
- Modify: `docs/adr/0009-where-the-core-keeps-workspaces-projects-and-grants.md`, `docs/adr/0012-how-the-servo-starts-a-harness-session.md`, `docs/adr/0003-control-protocol-v1.md`, `docs/adr/0008-a-client-gets-the-overview-at-connect.md` — each as *A changed ADR* of `craft:architecture` says, with a `## Updates` line `- 2026-12-18 #37: <section>. Was: "<old words>".`
- Modify: `docs/ARCHITECTURE.md` (`:59`; I-4; new I-10), `docs/PRODUCT.md:93`

- [ ] **Step 1:** Write each change that *Documents* of the spec lists, verbatim in meaning.
- [ ] **Step 2:** I-10: "No Go or Swift code names a service; a service is data, as `apps/magos/internal/core/connectors.json`." Its line: ``Check: grep `[Gg]it[Hh]ub([^.]|$)` in `apps/magos` `apps/mac/Sources` except `apps/magos/internal/core/connectors.json` `apps/magos/internal/core/connectors_test.go` `apps/magos/internal/servo/testdata`.`` The pattern skips `github.com/…`. ADR: 0009.
- [ ] **Step 3:** Run `bash ~/.claude/plugins/cache/kalinichenko/craft/2.14.0/skills/architecture/scripts/invariants.sh`. Expected: no hit of I-10, and no other new hit.
- [ ] **Step 4:** Run `PATH=$HOME/go/bin:$PATH make check`. Expected: PASS.
- [ ] **Step 5:** Commit: `docs: record connectors as data, the path rule and the clone of the Servo`.
