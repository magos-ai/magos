# The core keeps the agents of each workspace and project (#104)

**Problem:** the window of #103 shows the main agent of a workspace and
the agents of a project as tabs, with the count of what waits on each.
But the core knows no agent: a session carries only its workspace, and
the app makes one agent, "Development", for each workspace from its
sessions.

**Touches:** `apps/magos/internal/core/migrations/0002_workspaces.sql`
the tables of workspaces, projects and grants;
`apps/magos/internal/core/workspaces.go:159` and `:186`
`addWorkspace` and `addProject`;
`apps/magos/internal/core/store_workspaces.go:56` and `:65` their
inserts, and `:125` the list of the welcome;
`apps/magos/internal/core/commands.go:122` the `Dispatched` entry;
`packages/protocol/schema.json:41`, `:52` to `:55` `Dispatched`,
`Session`, `Workspace` and `Project`;
`apps/magos/internal/protocol/fold.go:21` and
`packages/protocol/Sources/MagosProtocol/Fold.swift:8` the fold of a
dispatch; `apps/mac/Sources/Magos/Workspaces/WorkspaceStore.swift:67`
the workspace that the app appends from its own result;
`apps/mac/Sources/Magos/Characters/WorkspaceAgent.swift:5` the one
agent of a workspace in the app.

**Verdict:** do it, as a table of agents. The first report of this
issue, from the readers of `craft:product`, came when a project was an
agent (PDR 0024 before #116). It recommended no new table: the row of a
workspace or a project as its agent, and only `Session.project`. On
2026-12-06 the owner made a project and its agents separate entities
(#116), and then chose the table over that thin way.
**Why:** the log is permanent, so the agent of each session must be in
its `Dispatched` entry before the first real dispatch; the app sends
none yet, and the cores hold almost nothing to fill in. The window of
#103 is then built in M1 on agents, with no second rewrite in M2, when
a project gets a second agent (#108), a rule for a new topic (#105) and
an archive (#114).
**Touches decisions:** ADR 0009 is rewritten with the table of agents;
ADR 0008 gets the new optional fields of the welcome and of a session;
PDR 0024 and PDR 0007 say "until then, the app shows Development", and
#103 now ends that, not this issue.

## Intent

Magos has three levels (PDR 0024): a workspace, its projects, and the
agents of each project. Each workspace has a main agent, and each
project has a main agent, which takes its name. A session belongs to an
agent. Each client shows the same agents and the same sessions of each,
so the core keeps them, and a client gets them at connect (ADR 0008).

## Goals

- The core keeps each agent: its id, its name, where it is (a
  workspace, for the main agent of a workspace, or a project), and
  whether it is the main agent of its project.
- A new workspace gets its main agent, and a new project gets its main
  agent, in the same command that makes it.
- The workspaces and projects of an existing `core.db` get their main
  agents in the migration.
- The core records the agent of each dispatch that names a workspace or
  a project, and the session carries it.
- The welcome gives the agents of each workspace and each project.

## Non-goals

- A dispatch that names its agent, and a command that adds a second
  agent to a project: #108, in M2. In M1 each workspace and each
  project has only its main agent, so the place of a dispatch gives its
  agent.
- The archive of an agent (#114), its rule for a new topic (#105), its
  prompt, rules and own connectors (#39), and its settings page (#115).
  No column waits for them.
- The window, its tabs, its counts and the look of each agent: #103.
  This issue changes no screen of the app.
- A live update of the list to a second client (#26).
- A rename of a workspace, a project or an agent.

## Anti-goals

- A count of what waits, stored in the core: a client counts it from
  the sessions of each agent, as the app counts the questions now.
- A second record of the sessions by agent: the log keeps them, and the
  fold gives the agent of each one.
- A new session whose dispatch named a workspace or a project, but that
  belongs to no agent.

## Constraints

- Protocol v1: a new field is optional, and a peer of an older build
  skips it (ADR 0003, ADR 0008). The Swift initializers that the
  generator writes have no default values, so each Swift call that
  makes a `Workspace`, a `Project` or a `Session` gets the new
  argument.
- The rules of ADR 0009 for the commands hold: the id of a row is the id
  of its command, a resend gets `alreadyDone`, and a name is cut and
  checked by `cleanName`.
- The live core on the owner's Mac holds 0 workspaces, 0 projects and
  0 dispatches (counted on 2026-12-06), and the Mac app sends no
  dispatch yet.

## Approaches

- **A table of agents** (chosen by the owner on 2026-12-06). Each agent
  is a row, with a flag for the main agent. The commands that make a
  workspace and a project make its main agent. The `Dispatched` entry
  and the session name the agent. Cost now: one table, one migration,
  one new type and a field in four types of the protocol, in Go and in
  Swift. The next change, a second agent (#108), is one new command and
  `Dispatch.agent`.
- **No table in M1.** The row of a workspace or of a project is its main
  agent, and a session gets only its project. Cost now: about half.
  Dropped: the window of #103, built on projects, would move to agents
  in M2, and the sessions of M1 would carry no agent.
- **The protocol of the first approach over the rows of the second:**
  `Session.agent` and the agents in the welcome, made from the places
  with no table. Dropped: #108 pays the same migration later, and the
  core would then give an id to an agent that it does not keep.
- **Agents as entries of the log.** Dropped for the reasons of ADR 0009:
  new kinds of entry that each client reads, and a state that the core
  builds again from the log at each start.

## The design

### The table

The migration `0004_agents.sql`:

```sql
CREATE TABLE agents (
	id TEXT PRIMARY KEY,
	workspace TEXT REFERENCES workspaces (id),
	project TEXT REFERENCES projects (id),
	name TEXT NOT NULL,
	main INTEGER NOT NULL DEFAULT 0,
	CHECK ((workspace IS NULL) <> (project IS NULL)),
	CHECK (project IS NOT NULL OR main = 1)
);

-- A workspace holds only its main agent; a project holds one main agent.
CREATE UNIQUE INDEX agents_of_workspace ON agents (workspace)
	WHERE workspace IS NOT NULL;
CREATE UNIQUE INDEX agents_main_of_project ON agents (project)
	WHERE project IS NOT NULL AND main = 1;

INSERT INTO agents (id, workspace, name, main)
	SELECT id, id, name, 1 FROM workspaces ORDER BY rowid;
INSERT INTO agents (id, project, name, main)
	SELECT id, id, name, 1 FROM projects ORDER BY rowid;
```

- An agent is in a workspace or in a project, never both, as a grant is
  (ADR 0009). An agent of a workspace is its main agent; PDR 0024 gives
  a workspace no other agent.
- **The main agent that an add makes has the id of the add**, which is
  the id of the workspace or the project (ADR 0009: the id of a row is
  the id of its command). This is a contract of `addWorkspace` and
  `addProject`: a client that adds a place knows its main agent at
  once, with no new field in the command or in its result. The
  migration uses the same rule. The core itself finds a main agent by a
  query on `workspace`, or on `project` and `main`, never by the
  equality, so a later main agent, after an archive (#114), can have an
  id of its own.
- **One id for one place.** `addWorkspace` and `addProject` look the id
  up in `agents` too, and refuse "the id is in use" when an agent has
  it: a workspace and a project with one id would need two agents with
  one id. The Mac app makes a new id for each add, so it never gets
  this refusal. A `core.db` that already holds a workspace and a project
  with one id fails the migration, and the core does not start: no core
  is known to hold one, as the app has made no project yet.
- The name of a main agent is the name of its place when the agent is
  made. A rename does not exist yet; when it comes, it writes both rows.
- The order of the agents is the order of the adds (`rowid`), as for the
  other tables.

### The commands

- `addWorkspace` inserts the workspace and its main agent in one
  transaction, and `addProject` the project and its main agent. Both
  inserts run on the transaction, as `store.go:215` does, and inside
  `insertWorkspace` and `insertProject`, so the tests that call those
  two functions make places with their agents.
- A resend finds the workspace or the project and gets `alreadyDone`,
  as now, and makes no second agent.
- No command adds an agent in M1. #108 adds one, for a second agent of
  a project. Its lookup by id must cover the places too, so that an
  `addAgent` with the id of a place gets a refusal, not `alreadyDone`.

### The dispatch

`Dispatch` does not change, and `scope` does not change: it gives the
workspace and the project of a dispatch, as now
(`workspaces.go:114`). Then `check` (`commands.go:122`) finds the main
agent of that project, or of that workspace when there is no project,
and records it in `Dispatched`, which gets `agent: uuid?`. A dispatch
with no workspace and no project gets no agent, as it runs now. A
dispatch with only a project already records the workspace of that
project; it records the project too, from `scope`.

### The session

`Session` gets `agent: uuid?`. The Go fold (`fold.go:21`) and the Swift
fold (`Fold.swift:8`) copy `Dispatched.agent` into it, as they copy the
workspace. A `Dispatched` entry from before this change has no agent,
and its session has none. No core is known to hold one, so the fold
derives nothing, and the log keeps its entries as they are (ADR 0006).
On a core that holds one, the session still has its workspace, and #103
shows it with the main agent of that workspace.

### The welcome

- `Agent` is a new type: `{"id": "uuid", "name": "string", "main": "bool"}`.
- `Workspace` gets `agent: Agent?`, its main agent.
- `Project` gets `agents: [Agent]?`, its agents in the order of the
  adds; in M1, only its main agent.
- Both fields are optional for an older core. The core of this change
  always sends them. The store reads the agents after the projects, as
  it reads the grants (`store_workspaces.go:206`).

### The app

- The generated Swift types get the new fields. Each call that makes a
  `Workspace`, a `Project` or a `Session` in the app and in its tests
  passes them.
- When the app appends a workspace from its own result
  (`WorkspaceStore.swift:67`), it gives it its main agent by the
  contract above: the id of the add, the cut name, and `main`.
- Nothing else in the app changes. The app keeps its one agent
  "Development" for each workspace until the window of #103 shows the
  main agents and the tabs. The look of each agent (ADR 0007) is
  #103's matter too.

## The documents

- ADR 0009 is rewritten in place (`adrs.md` of `craft:architecture`),
  with an Updates line for each changed section:
  - the title names the agents;
  - *The tables*: the table `agents`, its checks and its indexes;
  - *The commands*: the main agent in the same transaction, and the
    refusal "the id is in use";
  - *The id of a row is the id of its command*: the main agent takes
    the id of its add;
  - *The scope of a dispatch*: `Dispatched` records the agent;
  - *The list goes in the welcome* and *No live update*: the agents, and
    the app gives a place that it adds its main agent;
  - *Consequences*, the line on ids across kinds: an id is now looked
    up in two tables for an add;
  - *Confirmation*: the new tests.
- `docs/ARCHITECTURE.md`: the bird's-eye view says that the core keeps
  the agents too, and the index line of ADR 0009 gets its new title.
- ADR 0008: a session carries its agent, and the welcome carries the
  agents of each workspace and project.
- PDR 0024 and PDR 0007: the sentences on the one agent "Development"
  of a workspace name #103, the window, as the end of it; PDR 0007 also
  says that the core keeps the agents since #104.

## The checks

- `store_test.go`: a `core.db` of version 3, with a workspace and a
  project, gets a main agent for each, with the same id and name; the
  unique indexes refuse a second agent of a workspace and a second main
  agent of a project; the foreign keys refuse an agent of a workspace
  or a project that does not exist.
- `workspaces_test.go`: `addWorkspace` and `addProject` make the main
  agent, and a resend makes no second one; an add with the id of an
  agent is refused; a dispatch with a project records the project's
  main agent, with only a workspace the workspace's main agent, and
  with neither no agent; the welcome lists the agents.
- `packages/protocol/samples.jsonl`: a `dispatched` with `agent`, and a
  `welcome` with the agents. A new case in `cases/`: a `dispatched`
  with an agent folds into a session with that agent, in Go and in
  Swift.
- The app's tests: a workspace that the app appends from its result
  has its main agent.
- `make check`, and `make signoff` on a Mac.

## Left to the builder

- The names of the functions and the tests, and the split of the store
  code between `store_workspaces.go` and a new file for the agents.
- The text of the reasons to refuse, within the forms above.
- Whether the migration test builds the version 3 file with the
  migrations of this repository or with SQL in the test, as
  `TestVersionTwoKeepsItsWorkspaces` does.
