# Workspaces, projects and grants in the core: Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The core keeps workspaces, projects and grants in `core.db`. Clients make them through four commands and get them in the welcome. The core refuses a dispatch whose repository no grant of its project or its workspace covers.

**Architecture:** Migration 0002 adds three tables beside the log. `store_workspaces.go` holds their SQL. `workspaces.go` holds the four commands, their rules and the scope check of a dispatch. The commands run on their own path under `c.mu`, as a fetch does. `check` calls the scope check before it picks a Servo. `helloClient` adds the list to the welcome of a client that asks for the overview. The fold does not change.

**Tech Stack:** Go 1.27 (`encoding/json/v2` through the generated code, the stdlib `uuid`, `regexp`, `unicode/utf8`), SQLite through modernc.org/sqlite; the generated Swift types of `MagosProtocol`.

**Spec:** `docs/superpowers/specs/2026-12-03-workspaces-projects-grants-design.md`

## Global Constraints

- Protocol v1 keeps version 1. Each new field of an existing type is optional (`?`). New types and new kinds of `Message` raise no version.
- One connection to SQLite. Close the rows before the next query. In a transaction, use only the transaction. The pragmas are in the DSN (ADR 0005).
- Each command of a client runs under `c.mu`. An error of the store closes the client's connection with `k.logClose` and `k.close`, as `command` does. The client then gets no result.
- An add selects by its id first. Never use `INSERT OR IGNORE` for the new tables.
- A name is at most 100 and a hint at most 1000 Unicode code points, counted after `strings.TrimSpace`. The core stores the trimmed name, and the trimmed hint too, as the spec counts both after the trim. Names may repeat. The hint may be empty.
- A GitHub resource is stored in lower case. The core compares the repository of a dispatch in lower case, and `Dispatched` records it in lower case.
- The only connector is `github`. The core never calls GitHub.
- After a schema change, run `go -C apps/magos generate ./...` and commit the files that it writes.
- Format with `gofmt -w apps/magos`. The Swift files are generated, so `swift format` needs no run unless `make check-mac` asks for it.
- The repository is public. No private names, paths or numbers go in code, tests, docs or commits.
- Code, comments and commit messages are English. A commit is `type: sentence` with no `Co-Authored-By:` trailer.

## Review Focus

1. A project, or a workspace with no projects, that has no grants. Go must write `"grants":[]` and `"projects":[]`, never `null`, because the Swift types hold `[Grant]` and `[Project]` as required fields. Pinned in Task 5, step 1.
2. A resource that is almost right: `magos-ai/`, `/magos`, `a/b/c`, `magos ai`, `magos-ai/..`, an owner of 40 characters, an upper-case `Magos-AI`. The first six are refused. The last one is stored as `magos-ai`. Pinned in Task 3, step 1.
3. A name of 100 Cyrillic letters (200 bytes) is taken, and one of 101 is refused. The limit counts code points, not bytes. Pinned in Task 3, step 1.
4. A late resend of an add after its grant is removed. It gets `alreadyDone`, and the grant stays out of the welcome and gives no access. Pinned in Task 3, step 1 and in the "removed grant" row of Task 4, step 1.
5. A refused dispatch, then the person adds the grant, then the same dispatch id. It starts, and the Servo gets exactly one start. Pinned in Task 4, step 1 (`TestDispatchAfterTheGrant`, and the probe dispatch after each refused row).

---

### Task 1: The protocol: four commands, the list in the welcome, the scope of a dispatch

**Files:**
- Modify: `packages/protocol/schema.json`
- Regenerate: `apps/magos/internal/protocol/protocol.go`, `packages/protocol/Sources/MagosProtocol/Protocol.swift`
- Modify: `packages/protocol/samples.jsonl`
- Test: `apps/magos/internal/protocol/protocol_test.go` (`TestSamplesRoundTrip`, existing), `packages/protocol/Tests/MagosProtocolTests/SamplesTests.swift` (`samplesRoundTrip`, existing)

**Interfaces:**
- Produces, in Go (the generator's names):
  - `protocol.AddWorkspace{ID uuid.UUID; Name string}`
  - `protocol.AddProject{ID, Workspace uuid.UUID; Name string}`
  - `protocol.AddGrant{ID uuid.UUID; Workspace, Project *uuid.UUID; Connector, Resource, Hint string}`
  - `protocol.RemoveGrant{ID, Grant uuid.UUID}`
  - `protocol.Workspace{ID uuid.UUID; Name string; Grants []Grant; Projects []Project}`
  - `protocol.Project{ID uuid.UUID; Name string; Grants []Grant}`
  - `protocol.Grant{ID uuid.UUID; Connector, Resource, Hint string}`
  - `Welcome.Workspaces *[]Workspace`
  - `Dispatch.Workspace, Dispatch.Project *uuid.UUID; Dispatch.Repository *string`
  - `Dispatched.Workspace, Dispatched.Project *uuid.UUID; Dispatched.Repository *string`
  - The `Message` cases `addWorkspace`, `addProject`, `addGrant` and `removeGrant`.

- [ ] **Step 1: Add the sample lines (the failing test)**

Append these lines to `samples.jsonl`. Each one must keep the member order of the schema in step 3:

```text
{"t":"addWorkspace","id":"019ac6a0-0000-7000-8000-000000000050","name":"Work"}
{"t":"addProject","id":"019ac6a0-0000-7000-8000-000000000051","workspace":"019ac6a0-0000-7000-8000-000000000050","name":"Magos"}
{"t":"addGrant","id":"019ac6a0-0000-7000-8000-000000000052","workspace":"019ac6a0-0000-7000-8000-000000000050","connector":"github","resource":"magos-ai","hint":"The repositories of Magos."}
{"t":"addGrant","id":"019ac6a0-0000-7000-8000-000000000055","project":"019ac6a0-0000-7000-8000-000000000051","connector":"github","resource":"magos-ai/magos","hint":""}
{"t":"removeGrant","id":"019ac6a0-0000-7000-8000-000000000053","grant":"019ac6a0-0000-7000-8000-000000000052"}
{"t":"dispatch","id":"019ac6a0-0000-7000-8000-000000000054","harness":"claude","prompt":"Fix the build.","workspace":"019ac6a0-0000-7000-8000-000000000050","project":"019ac6a0-0000-7000-8000-000000000051","repository":"magos-ai/magos"}
{"t":"entry","seq":24,"at":1795873033807,"session":"019ac6a0-0000-7000-8000-000000000012","body":{"kind":"dispatched","command":"019ac6a0-0000-7000-8000-000000000054","servo":"019ac6a0-0000-7000-8000-000000000001","harness":"claude","prompt":"Fix the build.","workspace":"019ac6a0-0000-7000-8000-000000000050","project":"019ac6a0-0000-7000-8000-000000000051","repository":"magos-ai/magos"}}
{"t":"welcome","version":1,"core":"019ac6a0-0000-7000-8000-000000000002","stored":0,"reset":false,"overview":{"sessions":[]},"workspaces":[{"id":"019ac6a0-0000-7000-8000-000000000050","name":"Work","grants":[{"id":"019ac6a0-0000-7000-8000-000000000052","connector":"github","resource":"magos-ai","hint":"The repositories of Magos."}],"projects":[{"id":"019ac6a0-0000-7000-8000-000000000051","name":"Magos","grants":[]}]},{"id":"019ac6a0-0000-7000-8000-000000000056","name":"Home","grants":[],"projects":[]}]}
```

- [ ] **Step 2: Run the test and see it fail**

Run: `go -C apps/magos test -count=1 -run TestSamplesRoundTrip ./internal/protocol/`
Expected: FAIL. The new lines hold an `UnknownMessage`, or they do not encode to the same bytes.

- [ ] **Step 3: Change `schema.json`**

- In `types`, after `Fetch`: `AddWorkspace {id: uuid, name: string}`, `AddProject {id: uuid, workspace: uuid, name: string}`, `AddGrant {id: uuid, workspace: uuid?, project: uuid?, connector: string, resource: string, hint: string}`, `RemoveGrant {id: uuid, grant: uuid}`.
- After `Overview`: `Workspace {id: uuid, name: string, grants: [Grant], projects: [Project]}`, `Project {id: uuid, name: string, grants: [Grant]}`, `Grant {id: uuid, connector: string, resource: string, hint: string}`.
- `Welcome`: append `"workspaces": "[Workspace]?"`.
- `Dispatch` and `Dispatched`: append `"workspace": "uuid?", "project": "uuid?", "repository": "string?"`.
- `Message` cases, after `fetch`: `"addWorkspace": "AddWorkspace"`, `"addProject": "AddProject"`, `"addGrant": "AddGrant"`, `"removeGrant": "RemoveGrant"`.
- `version` stays 1.

- [ ] **Step 4: Generate the types**

Run: `go -C apps/magos generate ./...`
Expected: `protocol.go` and `Protocol.swift` change. Nothing else changes.

- [ ] **Step 5: Run the tests and see them pass**

Run: `go -C apps/magos test -count=1 ./internal/protocol/ && make check-mac`
Expected: PASS. `make check-mac` runs `samplesRoundTrip` in Swift and builds the Mac app with the new `Message` cases (`CoreLink.take` has `default: break`).

- [ ] **Step 6: Commit**

```bash
git add packages/protocol apps/magos/internal/protocol
git commit -m "feat: add the commands and the welcome list of workspaces, projects and grants to protocol v1"
```

---

### Task 2: The tables and their store

**Files:**
- Create: `apps/magos/internal/core/migrations/0002_workspaces.sql`
- Create: `apps/magos/internal/core/store_workspaces.go`
- Modify: `apps/magos/internal/core/store.go:36-37` (the DSN), `store.go:23-25` (the comment of `store`)
- Test: `apps/magos/internal/core/store_test.go`

**Interfaces:**
- Consumes: `protocol.Workspace`, `protocol.Project`, `protocol.Grant` (Task 1).
- Produces, on `*store`. All ids go in and out of SQL as `id.String()` and come back through `uuid.Parse`, as `store.go` does:
  - `workspaceExists(id uuid.UUID) (bool, error)`
  - `projectWorkspace(id uuid.UUID) (workspace uuid.UUID, found bool, err error)`
  - `grantState(id uuid.UUID) (found, removed bool, err error)`
  - `insertWorkspace(id uuid.UUID, name string) error`
  - `insertProject(id, workspace uuid.UUID, name string) error`
  - `insertGrant(id uuid.UUID, workspace, project *uuid.UUID, connector, resource, hint string) error`: exactly one of `workspace` and `project` is not nil.
  - `liveGrant(workspace, project *uuid.UUID, connector, resource string) (bool, error)`: whether that target has a grant of that resource that is not removed. Write the target as `(workspace = ? OR project = ?)`, with the nil one bound as NULL. `workspace = ? AND project = ?` never matches, because one side is always NULL.
  - `removeGrant(id uuid.UUID) error`: sets `removed = 1`.
  - `covers(workspace uuid.UUID, project *uuid.UUID, owner, repository string) (bool, error)`: whether a `github` grant that is not removed, of the workspace or of the project, has the resource `owner` or `repository`. One query: `SELECT EXISTS (SELECT 1 FROM grants WHERE NOT removed AND connector = 'github' AND (workspace = ? OR project = ?) AND resource IN (?, ?))`. A nil project binds NULL, which matches no row.
  - `workspaces() ([]protocol.Workspace, error)`: each workspace with its projects and the live grants of each, all in `rowid` order. It never gives nil: a core with none gives `[]protocol.Workspace{}`. Three queries (workspaces, projects, live grants), each closed before the next, then join them in Go.

- [ ] **Step 1: Write the failing tests**

In `store_test.go`:

- `TestVersionOneKeepsItsLog`. Make a `core.db` of version 1 with `database/sql`: run the text of `migrations/0001_log.sql` (from `migrationFiles`), insert a row into `core`, insert two rows into `log` (`kind` `servoLost`, body `{"kind":"servoLost"}`, and one `dispatched` row with its `command`), and set `PRAGMA user_version = 1`. Then `openStore(dir)`. Assert: `PRAGMA user_version` is 2; `after(0, 10)` gives the same two entries with the same seqs; `byCommand` finds the `dispatched` entry; `workspaces()` gives an empty, non-nil slice.
- `TestForeignKeysHold`: `insertProject(uuid.NewV7(), uuid.NewV7(), "p")` returns an error, as its workspace does not exist.
- `TestWorkspacesInOrder`. Insert W2 before W1 (W2 gets the lower rowid). Give W1 projects P1 and P2, with P2 inserted first. Add a grant of W1, a grant of P2, and a removed grant of W1. Assert, with `same`, that `workspaces()` is `[W2 {grants [], projects []}, W1 {grants [the live one], projects [P2 {grants [its grant]}, P1 {grants []}]}]`.
- `TestLiveGrantIsUnique`: a second `insertGrant` of the same target, connector and resource fails while the first is live. After `removeGrant` of the first, it succeeds.

- [ ] **Step 2: Run the tests and see them fail**

Run: `go -C apps/magos test -count=1 -run 'TestVersionOneKeepsItsLog|TestForeignKeysHold|TestWorkspacesInOrder|TestLiveGrantIsUnique' ./internal/core/`
Expected: FAIL. The build fails, because the methods are not defined.

- [ ] **Step 3: Write the migration, the pragma and the store**

- `0002_workspaces.sql`: the SQL of *The tables* in the spec, word for word, with its two comments.
- The DSN: `?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)`.
- The comment of `store`: "store keeps the data of the core in SQLite: the log, and the workspaces, the projects and the grants. It is the only code that touches the database. …". Keep the rest of the comment.
- `store_workspaces.go`: the methods of *Interfaces*, SQL only, with no rule of the product.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go -C apps/magos test -count=1 ./internal/core/`
Expected: PASS. Every existing test passes too.

- [ ] **Step 5: Commit**

```bash
git add apps/magos/internal/core
git commit -m "feat: keep workspaces, projects and grants in core.db"
```

---

### Task 3: The four commands

**Files:**
- Create: `apps/magos/internal/core/workspaces.go`
- Modify: `apps/magos/internal/core/clients.go:27-31` (the loop of `serveClient`)
- Modify: `apps/magos/internal/core/commands_test.go:34-55` (`do`: the ids of the four new kinds)
- Create: `apps/magos/internal/core/workspaces_test.go`

**Interfaces:**
- Consumes: the `store` methods of Task 2 and the protocol types of Task 1.
- Produces, in `workspaces.go`:
  - `func (c *core) manage(k *conn, m protocol.Message) bool`: runs `addWorkspace`, `addProject`, `addGrant` or `removeGrant` under `c.mu` and sends the client one `CommandResult` with the command's id. It reports false for any other message. On a store error it does what `command` does (`commands.go:33-37`).
  - `func (c *core) addWorkspace(m protocol.AddWorkspace) (protocol.Outcome, string, error)`, and the same shape for `addProject`, `addGrant` and `removeGrant`: the outcome, the reason of a refusal (`""` otherwise), or an error of the store.
  - `func cleanText(s string, limit int, what string) (string, string)`: the trimmed text, and the reason when it is too long: `"the " + what + " is longer than <limit> characters"`. `addWorkspace` and `addProject` also refuse an empty name.
  - `func githubResource(r string) (string, bool)`: `r` in lower case, and whether it is `owner` or `owner/name`. The pattern is `^[A-Za-z0-9_-]{1,39}(/[A-Za-z0-9._-]{1,100})?$` on the text before it is lowered (ToLower makes the Kelvin sign an ASCII k; changed in review). The name part may not be `.` or `..`.
- In `serveClient`: `else if !c.command(k, m) && !c.manage(k, m) { skipped… }`.

The reasons, word for word (the tests assert them):

The reasons:

- `the name is empty`
- `the name is longer than 100 characters`
- `the workspace does not exist`
- `the project does not exist`
- `a grant names one workspace or one project`
- `the core does not know the connector` (no echo: a long connector would make the result pass MaxMessageBytes; changed in review)
- `the resource is not a GitHub owner or owner/name`
- `the hint is longer than 1000 characters`
- `the workspace or the project has a grant of this resource already`
- `the grant does not exist`

Each add first looks up its own id; a found id → `alreadyDone`. Then it runs its checks in the order of the spec, and the first one that fails gives the reason. Then it inserts (`done`):

- `addWorkspace`: the name (empty, then too long).
- `addProject`: the workspace exists, then the name.
- `addGrant`:
  1. exactly one target;
  2. that target exists, a workspace or a project;
  3. the connector is `github`;
  4. `githubResource`;
  5. the hint;
  6. `liveGrant`.

`removeGrant`: not found → refused; removed already → `alreadyDone`; else remove → `done`.

- [ ] **Step 1: Write the failing tests**

Extend `do` with the four kinds. In `workspaces_test.go`, add one helper, which Tasks 4 and 5 use too:

```go
// layout is two workspaces, each with two projects: p[i][j] is project j of
// workspace w[i].
type layout struct {
	w [2]uuid.UUID
	p [2][2]uuid.UUID
}

// newLayout makes the workspaces and the projects of a layout through client c.
func newLayout(t *testing.T, c *peer) layout
```

Then add `TestWorkspaceCommands` on one core with a client `c` and `l := newLayout(t, c)`. Assert with `show(c.do(…))`:

- `AddWorkspace{ID: w, Name: "  Work  "}` → `done`. The same message again → `alreadyDone`.
- A name of `"   "` → `refused: the name is empty`. `strings.Repeat("я", 100)` → `done`. `strings.Repeat("я", 101)` → `refused: the name is longer than 100 characters`.
- An `AddProject` to an unknown workspace → `refused: the workspace does not exist`. An `AddProject` to `l.w[0]` with the name `"   "` → `refused: the name is empty`. With 101 `я` → `refused: the name is longer than 100 characters`. The resend of a done `AddProject` → `alreadyDone`. The fields are not compared, so any name will do.
- `AddGrant{ID: g, Workspace: &l.w[0], Connector: "github", Resource: "Magos-AI"}` → `done`. Its resend → `alreadyDone`. A new id with `magos-ai` on `l.w[0]` → the "already" reason. The same resource on `l.p[0][0]` → `done`, because it is another target.
- Both targets set, and no target → `refused: a grant names one workspace or one project`. An unknown workspace → `refused: the workspace does not exist`. An unknown project → `refused: the project does not exist`. Connector `gitlab` → `refused: the core does not know the connector`. A hint of 1001 `я` → `refused: the hint is longer than 1000 characters`.
- Each of `""`, `"magos-ai/"`, `"/magos"`, `"a/b/c"`, `"magos ai"`, `"magos-ai/.."`, `strings.Repeat("a", 40)` → `refused: the resource is not a GitHub owner or owner/name`.
- `RemoveGrant{ID: r, Grant: g}` → `done`. `RemoveGrant{ID: uuid.NewV7(), Grant: g}` → `alreadyDone`. An unknown grant → `refused: the grant does not exist`.
- The resend of the add of `g` → `alreadyDone`. A new `AddGrant` of `MAGOS-AI` on `l.w[0]` → `done`.
- Stop the core. Open the store of `dir` (`st, err := openStore(dir)`), read `st.workspaces()`, and close `st` before the next start. The list holds `w` once, named `Work`. On `l.w[0]` it holds exactly one live grant, the new one, with the resource `magos-ai` in lower case.
- Start the core again on the same dir. The resend of the add of `w`, of a project of `l`, and of `g` each → `alreadyDone`.

- [ ] **Step 2: Run the test and see it fail**

Run: `go -C apps/magos test -count=1 -run TestWorkspaceCommands ./internal/core/`
Expected: FAIL. The core logs `skipped: a client sent the message AddWorkspace`. The first `c.do` of `newLayout` then fails with `no message: … i/o timeout` after the 5 s deadline of `peer.next`.

- [ ] **Step 3: Implement `workspaces.go` and the call in `serveClient`**

- [ ] **Step 4: Run the tests and see them pass**

Run: `go -C apps/magos test -count=1 ./internal/core/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/magos/internal/core
git commit -m "feat: make workspaces and projects, and add and remove grants, through commands of a client"
```

---

### Task 4: The scope check of a dispatch

**Files:**
- Modify: `apps/magos/internal/core/workspaces.go` (add `scope`)
- Modify: `apps/magos/internal/core/commands.go:45-91` (`run` handles the error of `check`), `commands.go:105-117` (`check`)
- Test: `apps/magos/internal/core/workspaces_test.go`

**Interfaces:**
- Consumes: `projectWorkspace`, `workspaceExists`, `covers` (Task 2); `githubResource` (Task 3); `layout`, `newLayout` (Task 3).
- Produces:
  - `func (c *core) scope(d protocol.Dispatch) (workspace *uuid.UUID, repository *string, why string, err error)`: the workspace of the dispatch (the project's workspace when only the project is named), the repository in lower case, or the reason, or an error of the store.
  - `check` becomes `func (c *core) check(m protocol.Message) (protocol.LogEntry, string, error)`. For a dispatch it calls `scope` before `pick`. `Dispatched` gets `Workspace`, `Project: d.Project` and `Repository` from `scope`. `run` returns the error, as it returns the other errors of the log.

`scope`, in this order:

1. A project is named and `projectWorkspace` does not find it → `the project does not exist`. A workspace is named and differs from the project's → `the project is in another workspace`. The workspace becomes the project's.
2. A workspace is named with no project and `workspaceExists` is false → `the workspace does not exist`.
3. A repository is named and `githubResource` fails, or gives no `/` → `the repository is not owner/name`.
4. A repository is named, and there is no workspace or `covers` is false → `no grant of the project or of its workspace covers <repository in lower case>`.
5. Otherwise no reason.

- [ ] **Step 1: Write the failing tests**

`TestDispatchScope` is a table. Each case starts its own core with a client, `newLayout`, its grants, and one Servo. Then it sends one dispatch with `Harness: "script"` and `Prompt: "[]"`. The repository is `magos-ai/magos`, unless the row says another. "P00" is `l.p[0][0]`; "W0" is `l.w[0]`.

| Case | Grants | Dispatch names | Want |
| --- | --- | --- | --- |
| repository on the workspace | W0 `magos-ai/magos` | P00 | done |
| owner on the workspace | W0 `magos-ai` | P00 | done |
| repository on the project | P00 `magos-ai/magos` | P00 | done |
| owner on the project | P00 `magos-ai` | P00 | done |
| other case | W0 `magos-ai` | P00, `Magos-AI/Magos` | done |
| workspace only | W0 `magos-ai` | W0 | done |
| workspace, no repository | none | W0, no repository | done |
| no repository | none | P00, no repository | done |
| nothing | none | no workspace, no project, no repository | done |
| sibling project | P01 `magos-ai` | P00 | `refused: no grant of the project or of its workspace covers magos-ai/magos` |
| other workspace | W1 `magos-ai` | P00 | the same refusal |
| removed grant | W0 `magos-ai`, then removed, then its add sent again (`alreadyDone`) | P00 | the same refusal |
| no grant | none | P00 | the same refusal |
| other owner | W0 `magos-ai` | P00, `other/magos` | `refused: no grant of the project or of its workspace covers other/magos` |
| no workspace | W0 `magos-ai` | only the repository | `refused: no grant of the project or of its workspace covers magos-ai/magos` |
| empty repository | W0 `magos-ai` | P00, `""` | `refused: the repository is not owner/name` |
| owner as repository | W0 `magos-ai` | P00, `magos-ai` | `refused: the repository is not owner/name` |
| project of the other workspace | none | W0 and `l.p[1][0]` | `refused: the project is in another workspace` |
| unknown project | none | a new id as project | `refused: the project does not exist` |
| unknown workspace | none | a new id as workspace, no repository | `refused: the workspace does not exist` |

For each `done` case, the Servo's next message is the `Start` of the dispatch. The `Dispatched` entry in `finalLog` has `Workspace`, `Project` and `Repository` as the row wants: W0 for a P00 dispatch, and `magos-ai/magos` in lower case in the "other case" row.

For each refused case, send a probe next: a dispatch with a new id and no scope → `done`. The Servo's next message must be the `Start` of the probe, so no start of the refused dispatch came before it. The only `Dispatched` in `finalLog` is the probe's.

`TestDispatchAfterTheGrant`: dispatch `d` with P00 and `magos-ai/magos` and no grant → refused. Add a grant of W0 `magos-ai`. Send `d` again with the same id → `done`. The Servo's next message is the `Start` of `d`. The kinds of `finalLog` are `ServoConnected Dispatched`.

- [ ] **Step 2: Run the tests and see them fail**

Run: `go -C apps/magos test -count=1 -run 'TestDispatchScope|TestDispatchAfterTheGrant' ./internal/core/`
Expected: FAIL. The refused rows get `done`.

- [ ] **Step 3: Implement `scope`, and the changes of `check` and `run`**

- [ ] **Step 4: Run the tests and see them pass**

Run: `go -C apps/magos test -count=1 ./internal/core/ ./internal/protocol/ && go -C apps/magos test -count=1 -run TestTwoProcesses .`
Expected: PASS. `cases/two-processes.json` does not change, because its dispatch names no scope.

- [ ] **Step 5: Commit**

```bash
git add apps/magos/internal/core
git commit -m "feat: refuse a dispatch whose repository no grant of its project or its workspace covers"
```

---

### Task 5: The list in the welcome

**Files:**
- Modify: `apps/magos/internal/core/clients.go:42-74` (`helloClient`)
- Test: `apps/magos/internal/core/workspaces_test.go`

**Interfaces:**
- Consumes: `store.workspaces()` (Task 2); `overviewClient` (`core_test.go:784`), `client`, `layout`, `newLayout`.
- Produces: `Welcome.Workspaces` is set in the `h.Overview` branch of `helloClient`, under the same `c.mu`. The branch reads it before it sends the welcome. A store error returns from `helloClient` as the error of `last` does. Next to it goes a comment: `// ponytail: the welcome holds every workspace, project and live grant; about 2,700 grants at their longest fill MaxMessageBytes; send them apart, or in pages, then.`

- [ ] **Step 1: Write the failing test**

`TestWorkspacesInTheWelcome`:

- On an empty core, `overviewClient` gets `Workspaces` not nil and of length 0. A client with a cursor, `client(t, sock, &protocol.Cursor{Core: w.Core})`, gets `Workspaces == nil`.
- After `newLayout`, add a grant of W0 (`magos-ai`), a grant of P00 (`magos-ai/magos`), and a grant of W1 that is then removed. A new `overviewClient` gets, by `same`, W0 with its one grant and the projects P00 (with its grant) and P01 (`grants: []`), then W1 with `grants: []` and its two projects, all in the order of the adds.
- `protocol.Marshal(protocol.Workspace{ID: id, Name: "a"})` gives `{"id":"<id>","name":"a","grants":[],"projects":[]}`. This proves that Go writes `[]` for a nil slice, which the Swift decoder needs (Review Focus 1).

- [ ] **Step 2: Run the test and see it fail**

Run: `go -C apps/magos test -count=1 -run TestWorkspacesInTheWelcome ./internal/core/`
Expected: FAIL. `Workspaces` is nil.

- [ ] **Step 3: Implement it in `helloClient`**

- [ ] **Step 4: Run the tests and see them pass**

Run: `go -C apps/magos test -count=1 ./internal/core/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/magos/internal/core
git commit -m "feat: give a client the workspaces, their projects and grants in the welcome"
```

---

### Task 6: The docs and the records

**Files:**
- Create: `docs/adr/0009-where-the-core-keeps-workspaces-projects-and-grants.md`
- Modify: `docs/adr/0003-control-protocol-v1.md`, `docs/adr/0005-sqlite-through-modernc.md`, `docs/adr/0008-a-client-gets-the-overview-at-connect.md` (their `## Updates`, by *A changed ADR*)
- Modify: `docs/ARCHITECTURE.md:9-10` ("will keep"), `:17-19` (the state now), `:96-97` (the data layer), and the index of ADRs (`:153-162`)
- Modify: `docs/pdr/0009-access.md`
- Modify: `apps/magos/internal/core/core.go:1-4` (the package doc: "keeps the workspaces, the projects and the grants, and the log of the sessions")

- [ ] **Step 1: Load the rules**

Load `craft:architecture` and read its `adrs.md` (the template and *A changed ADR*). Load `craft:product` and read its `store.md` (how a PDR is rewritten).

- [ ] **Step 2: Write ADR 0009**

Status `accepted`, Date 2026-12-03. Write it from *The design* and *My calls* of the spec:

- The tables beside the log. A run is a session of the log, and in M1 a thread is one session.
- The id of a row comes from its command. A removed grant stays a row.
- The list goes in the welcome. There is no live update until #26.
- The checkout folder is not in `grants`.
- The narrow refusal, in one function (`scope`).

Give the alternatives with the reasons that dropped them: five tables, and events of the log. It adds four commands to ADR 0003's list (`0003:106-117`) and to the meaning of `alreadyDone` and `done` there. It adds `workspaces` to ADR 0008's welcome (`0008:57-60`). Add a line under `## Updates` of ADR 0003 and of ADR 0008 that names ADR 0009. ADR 0008 has no `## Updates` section yet, so make it where ADR 0003 has its own: after the Status and Date lines. Add the ADR's line to the index in `docs/ARCHITECTURE.md`.

- [ ] **Step 3: Write the other edits**

- ADR 0005 `## Updates`: the third pragma, `foreign_keys`, in the DSN (`0005:40-41`). ADR 0005 has no such section yet: make it as in ADR 0003.
- `docs/ARCHITECTURE.md`:
  - "keeps", not "will keep", the workspaces, the projects and the grants;
  - the log of the sessions beside them (`:17-19`);
  - "The data layer of the core is the type `store` in `internal/core`, the only code that touches `core.db`" (`:96-97`). Name no file, so that the next file of the store keeps the sentence true.
- PDR 0009: rewrite it by the owner's decisions of the spec:
  - a grant of a workspace covers its projects, and a grant of a project adds to that project;
  - a grant names a connector, a resource and a hint;
  - a session with no repository runs;
  - the refusal is narrow.

  Add a line under `## Updates` with what the PDR said before. PDR 0009 has no such section yet: make it as `store.md` says.
- `core.go`: the package doc.

- [ ] **Step 4: Find the other false passages**

Send one `general-purpose` subagent with the range `$(git merge-base origin/main HEAD)..HEAD` and the list of files that the branch changes. It returns each passage that the change makes false as `file:line`. It searches `docs/`, `AGENTS.md`, the `AGENTS.md` of each project and `docs/PRODUCT.md:21`. Fix each passage it returns, or decline it with a reason.

- [ ] **Step 5: Run the architecture check, and commit**

Run: `bash <craft:architecture dir>/scripts/invariants.sh` (from `invariants.md`)
Expected: each invariant passes.

```bash
git add docs apps/magos/internal/core/core.go
git commit -m "docs: record where the core keeps workspaces, projects and grants"
```

---

### Task 7: The gate

- [ ] **Step 1: Run the whole check**

Run: `make check`
Expected: every part passes. On this Mac, that includes `check-mac`, the Swift tests and the theme. Give its real output.
