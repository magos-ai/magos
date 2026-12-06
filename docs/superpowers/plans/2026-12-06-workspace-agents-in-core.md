# The core keeps the agents of each workspace and project: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** the core keeps a main agent for each workspace and each
project, records the agent of each dispatch, and gives the agents in
the welcome and in each session (#104).

**Architecture:** a fourth table `agents` beside `workspaces`,
`projects` and `grants` (ADR 0009). `addWorkspace` and `addProject`
insert the main agent with its place in one transaction, with the id
of the add. `check` records the main agent of the dispatch's project,
or of its workspace, in `Dispatched`; both folds copy it into
`Session`.

**Tech Stack:** Go (core, `modernc.org/sqlite`, testify), the schema
generator `apps/magos/cmd/protocolgen`, Swift 6 (`MagosProtocol`, the
Mac app, Swift Testing).

**Spec:** `docs/superpowers/specs/2026-12-06-workspace-agents-in-core-design.md`

## Global Constraints

- Before the first edit of a `.go` file, load `craft:go-conventions`;
  before a Swift edit, the skills that `apps/mac/AGENTS.md` names.
- Every new protocol field is optional (`?`), added at the end of its
  type in `packages/protocol/schema.json`; after each schema change run
  `go -C apps/magos generate ./...` and commit the generated files.
- The id of a main agent is the id of the add that made its place. The
  core finds a main agent by a query, never by that equality.
- Refusal text, exact: `the id is in use`.
- No `Dispatch.agent`, no `addAgent`, no column for a rule, an archive
  or a look: #105, #108, #114, #103.
- The Go check: `PATH=$HOME/go/bin:$PATH make check-magos`; the whole
  check: `PATH=$HOME/go/bin:$PATH make check`. One commit per task,
  `type: sentence`, no `Co-Authored-By`.

## Review Focus

1. A name with white space at its ends, as `"  Work  "`: the main agent
   takes the cut name, `"Work"`. Test in Task 3.
2. A dispatch that names both a workspace and a project records the
   project's main agent, not the workspace's. Test in Task 3.
3. A welcome of an older core, with no `agent` and no `agents`, decodes
   in the app with `nil`. Test in Task 1.
4. A `core.db` of version 3 keeps the ids and names of its places, and
   each agent takes them. Test in Task 2.
5. The first-run "Personal" that a second copy of the app adds gets
   `alreadyDone`, and the app's list still has its main agent. Test in
   Task 4.

---

### Task 1: The protocol carries the agents, and both folds copy the agent of a session

**Files:**
- Modify: `packages/protocol/schema.json` (`Dispatched` :41, `Session`
  :52, `Workspace` :54, `Project` :55, a new type `Agent` after
  `Project`)
- Generated: `apps/magos/internal/protocol/protocol.go`,
  `packages/protocol/Sources/MagosProtocol/` generated file
- Modify: `apps/magos/internal/protocol/fold.go:32`,
  `packages/protocol/Sources/MagosProtocol/Fold.swift:11`
- Modify: `packages/protocol/samples.jsonl`
- Create: `packages/protocol/cases/hand-agent.json`
- Modify (compile only, pass `nil`): `apps/mac/Sources/Magos/Workspaces/WorkspaceStore.swift:67`,
  `apps/mac/Tests/MagosTests/WorkspaceStoreTests.swift:37` and `:46`,
  `CoreLinkTests.swift:12`, `WorkspaceAgentTests.swift:17`,
  `NoticesTests.swift:13`, `SessionStoreTests.swift:12`
- Modify: `docs/adr/0008-a-client-gets-the-overview-at-connect.md`

**Interfaces:**
- Produces, in `schema.json`:
  `"Agent": {"id": "uuid", "name": "string", "main": "bool"}`;
  `Dispatched.agent: "uuid?"`, `Session.agent: "uuid?"`,
  `Workspace.agent: "Agent?"`, `Project.agents: "[Agent]?"`, each last
  in its type.
- Produces, in Go: `protocol.Agent{ID uuid.UUID; Name string; Main bool}`,
  `Dispatched.Agent *uuid.UUID`, `Session.Agent *uuid.UUID`,
  `Workspace.Agent *Agent`, `Project.Agents *[]Agent`.
- Produces, in Swift: the same fields, last in each memberwise
  initializer: `Workspace(…, projects:, agent:)`,
  `Project(…, grants:, agents:)`, `Session(…, workspace:, agent:)`.

- [ ] **Step 1: Write the failing case** `packages/protocol/cases/hand-agent.json`:
  one `dispatched` entry with `workspace`
  `019ac6a0-0000-7000-8000-000000000050`, `project`
  `019ac6a0-0000-7000-8000-000000000051` and `agent`
  `019ac6a0-0000-7000-8000-000000000051`, folded into one session whose
  `workspace` is `…0050` and `agent` is `…0051`. Copy the shape of
  `hand-turn-and-message.json`.
- [ ] **Step 2: Add sample lines** to `samples.jsonl`: a `dispatched`
  entry with `agent`, and a `welcome` whose workspace has `agent`
  `{"id": …0050, "name": "Work", "main": true}` and whose project has
  `agents` `[{"id": …0051, "name": "Magos", "main": true}]`.
- [ ] **Step 3: Run the Go tests and see them fail**
  Run: `go -C apps/magos test -count=1 ./internal/protocol`
  Expected: FAIL in `TestCases` (the session has no `agent`) and in the
  sample round trip (the field is unknown).
- [ ] **Step 4: Change `schema.json`** as *Interfaces* says, run
  `go -C apps/magos generate ./...`, and make both folds copy
  `Dispatched.agent` into `Session.agent` beside `workspace`.
- [ ] **Step 5: Pass `nil` for the new arguments** at each Swift call
  in *Files*, so the app and its tests compile; `WorkspaceStore` gets
  its real agent in Task 4.
- [ ] **Step 6: Add the test of Review Focus 3** in `CoreLinkTests.swift`:
  `aWelcomeOfAnOlderCoreHasNoAgents` decodes a `welcome` line whose
  workspace and project have no `agent` and no `agents`, and expects
  `workspace.agent == nil` and `project.agents == nil`.
- [ ] **Step 7: ADR 0008**: a sentence and an Updates line each: a
  session carries its agent, from `Dispatched.agent`, and the welcome
  carries the agents of each workspace and project (#104).
- [ ] **Step 8: Run the checks**
  Run: `PATH=$HOME/go/bin:$PATH make check-magos && make check-mac`
  Expected: both pass.
- [ ] **Step 9: Commit**: `feat(protocol): carry the agent of a session, and the agents of each workspace and project`

### Task 2: The table of agents, its migration and the store

**Files:**
- Create: `apps/magos/internal/core/migrations/0004_agents.sql`
- Modify: `apps/magos/internal/core/store_workspaces.go` (`insertWorkspace`
  :56, `insertProject` :65, `workspaces` :125), or a new
  `store_agents.go` for the new functions
- Test: `apps/magos/internal/core/store_test.go`

**Interfaces:**
- Consumes: `protocol.Agent`, `Workspace.Agent`, `Project.Agents` (Task 1).
- Produces:
  - `func (s *store) insertWorkspace(id uuid.UUID, name string, color, glyph *string) error`
    and `func (s *store) insertProject(id, workspace uuid.UUID, name string) error`,
    same signatures, now each in one transaction with its main agent
    (`id` = the place's id, `name`, `main` = 1);
  - `func (s *store) agentExists(id uuid.UUID) (bool, error)`;
  - `func (s *store) mainAgent(workspace uuid.UUID, project *uuid.UUID) (uuid.UUID, error)`:
    the main agent of `project` when it is not nil, else of
    `workspace`; no row is an error;
  - `s.workspaces()` fills `Workspace.Agent` and `Project.Agents`
    (in the order of `rowid`), reading the agents after the projects as
    `readGrants` does.

- [ ] **Step 1: Write the failing tests** in `store_test.go`:
  - `TestVersionThreeGetsMainAgents`: build a version 3 `core.db` with
    the files `0001` to `0003` and SQL, as
    `TestVersionTwoKeepsItsWorkspaces` does, with workspace `w`
    named `old` and project `p` named `proj` in it; after `openStore`,
    `ws[0].Agent` is `&protocol.Agent{ID: w, Name: "old", Main: true}`
    and `*ws[0].Projects[0].Agents` is
    `[]protocol.Agent{{ID: p, Name: "proj", Main: true}}`.
  - `TestOneMainAgent`: after `insertWorkspace` and `insertProject`,
    an `INSERT` of a second agent of that workspace fails, an `INSERT`
    of a second `main = 1` agent of that project fails, an agent with
    `main = 0` of that project passes, and an agent of a workspace or of
    a project that does not exist fails (foreign keys).
  - Extend `TestWorkspacesInOrder` (:252): each workspace and project
    in its list has its main agent, with its id and name.
  - `TestMainAgent`: `mainAgent(w, &p)` gives `p`, `mainAgent(w, nil)`
    gives `w`, and an unknown workspace gives an error.
- [ ] **Step 2: Run them and see them fail**
  Run: `go -C apps/magos test -race -count=1 -run 'TestVersionThreeGetsMainAgents|TestOneMainAgent|TestWorkspacesInOrder|TestMainAgent' ./internal/core`
  Expected: FAIL (no table `agents`).
- [ ] **Step 3: Write `0004_agents.sql`** with the SQL of the spec,
  *The table*, as it is.
- [ ] **Step 4: Change the two inserts** to run both statements on one
  `tx` (`store.go:215` shows the pattern; no statement on `s.db` while
  the `tx` is open), and add `agentExists`, `mainAgent` and the reader
  of the agents.
- [ ] **Step 5: Run the tests and see them pass** (the command of Step 2).
- [ ] **Step 6: Commit**: `feat(core): keep a main agent for each workspace and project`

### Task 3: The commands make and guard the main agents, and a dispatch records its agent

**Files:**
- Modify: `apps/magos/internal/core/workspaces.go` (`addWorkspace`
  :159, `addProject` :186)
- Modify: `apps/magos/internal/core/commands.go:113-125` (`check`)
- Test: `apps/magos/internal/core/workspaces_test.go`
- Modify: `docs/adr/0009-where-the-core-keeps-workspaces-projects-and-grants.md`,
  `docs/ARCHITECTURE.md` (bird's-eye view :9-10, :19-20; index line :205)

**Interfaces:**
- Consumes: `agentExists`, `mainAgent`, the two inserts (Task 2);
  `Dispatched.Agent` (Task 1).
- Produces: `Dispatched{…, Project: d.Project, Agent: &agent}` from
  `check`, where `d` is the result of `scope` and `agent` comes from
  `mainAgent(*d.Workspace, d.Project)` when `d.Workspace != nil`.

- [ ] **Step 1: Write the failing tests**:
  - In `TestWorkspaceCommands`: after the add of `w`, the welcome's
    workspace `w` has `Agent` `{ID: w, Name: "Work", Main: true}`
    (Review Focus 1, from the name `"  Work  "`); a project `p` added
    to `w` has `Agents` `[{ID: p, Name: "p", Main: true}]`; a resend
    of each leaves one agent; `AddProject{ID: w, Workspace: w, Name: "x"}`
    gives `refused: the id is in use`, and so does
    `AddWorkspace{ID: p, Name: "x"}`.
  - In `TestDispatchScope`, the want of each done row gets
    `want.Agent = d.Project`, or `want.Workspace` when `d.Project` is
    nil, and `want.Project` is the project of `scope`; the row
    "workspace and project" then expects the agent `P00`
    (Review Focus 2); the row "nothing" expects no agent.
  - In `TestWorkspacesInTheWelcome`: each workspace and project of the
    welcome has its main agent.
- [ ] **Step 2: Run them and see them fail**
  Run: `go -C apps/magos test -race -count=1 -run 'TestWorkspaceCommands|TestDispatchScope|TestWorkspacesInTheWelcome' ./internal/core`
  Expected: FAIL.
- [ ] **Step 3: In `addWorkspace` and `addProject`**, after the lookup
  that gives `alreadyDone`, refuse `the id is in use` when
  `agentExists(m.ID)`. In `check`, record the agent and the project of
  `scope` as *Interfaces* says; a `mainAgent` error is a store error,
  returned as `err`.
- [ ] **Step 4: Run the tests and see them pass** (the command of Step 2),
  then `PATH=$HOME/go/bin:$PATH make check-magos`.
- [ ] **Step 5: Rewrite ADR 0009 in place**: read *A changed ADR* in
  `adrs.md` of `craft:architecture` first, then follow *The documents*
  of the spec: the title "The core keeps workspaces, projects, their agents
  and grants in tables beside its log", the sections it lists, an
  Updates line for each with the old words, and the confirmation names
  the new tests. Then the bird's-eye view and the index line of
  `docs/ARCHITECTURE.md`.
- [ ] **Step 6: Commit**: `feat(core): make the main agent with its place, and record the agent of each dispatch`

### Task 4: The app gives a workspace that it adds its main agent

**Files:**
- Modify: `apps/mac/Sources/Magos/Workspaces/WorkspaceStore.swift:67`
- Test: `apps/mac/Tests/MagosTests/WorkspaceStoreTests.swift`
- Modify: `docs/pdr/0024-projects-and-agents.md`, `docs/pdr/0007-agents.md`

**Interfaces:**
- Consumes: `Workspace(…, agent:)` and `Agent(id:name:main:)` (Task 1).

- [ ] **Step 1: Write the failing tests** in `WorkspaceStoreTests.swift`:
  - In `firstRunAddsPersonalOnce` (:80): `store.workspaces.first?.agent`
    is `Agent(id: WorkspaceStore.personal, name: "Personal", main: true)`.
  - `anAlreadyDoneAddKeepsItsAgent` (Review Focus 5): the core answers
    the first-run add `.alreadyDone`, and the appended "Personal" has
    the same agent.
- [ ] **Step 2: Run them and see them fail**
  Run: `make check-mac`
  Expected: FAIL in the two tests (`agent` is nil).
- [ ] **Step 3: In `add(id:name:color:glyph:select:)`**, build the
  workspace with `agent: Agent(id: id, name: <the cut name>, main: true)`.
- [ ] **Step 4: Run `make check-mac`** and see it pass.
- [ ] **Step 5: PDR 0024 and PDR 0007**, with an Updates line each:
  in PDR 0024 (:55-57), "Until then, the app shows one agent for each
  workspace, Development" names #103; in PDR 0007 (:23-24), "Until the
  core keeps agents (#104), each workspace has one agent, Development,
  which the app shows from the sessions of the workspace" becomes "The
  core keeps the agents since #104; until the window of #103, the app
  shows one agent for each workspace, Development, from the sessions
  of the workspace".
- [ ] **Step 6: Run the whole check**
  Run: `PATH=$HOME/go/bin:$PATH make check`
  Expected: pass.
- [ ] **Step 7: Commit**: `feat(mac): give a workspace that the app adds its main agent`
- [ ] **Step 8: After the last push of the pull request**, run
  `PATH=$HOME/go/bin:$PATH make signoff` on the Mac, with a clean tree.
  Expected: `✓ Signed off on <HEAD> for mac`.
