# Workspaces, projects and grants in the core (#8)

- Date: 2026-12-03
- Issue: #8 Store workspaces, projects, grants and runs in SQLite
- Status: approved by the owner on 2026-12-03

## The start of the feature

**Problem:** The core does not know the workspace, the project or the
repository of a session: a dispatch names only a harness, a prompt and
a Servo, so any session starts, and the app (#37) has no place in the
core to keep what the person connected.

**Touches:**

- `apps/magos/internal/core/store.go:26`: the store, the only code that
  touches `core.db`; `migrations/0001_log.sql` holds the log, the core's
  id and the acks of the Servos.
- `apps/magos/internal/core/fetch.go:22`: a command of a client that
  runs outside `run` and sends its own result.
- `apps/magos/internal/core/commands.go:107`: `check` accepts a
  dispatch, and only picks its Servo.
- `apps/magos/internal/core/clients.go:42`: `helloClient` puts the
  overview in the welcome (ADR 0008).
- `packages/protocol/schema.json:17`: `Dispatch` names no workspace, no
  project and no repository.
- `apps/magos/internal/protocol/fold.go:19`: the fold of the log into
  the overview, in Go and in Swift; it does not change.

## The product report

The full depth: two readers, Fable and Codex, each with a web search.

**Verdict:** do it another way (Fable) · do it (Codex)

**Why:** #37 and #14 are blocked by #8, and the done-when of M1 names
the refusal of a session on a repository with no grant (#8, #37). In
the 7 recorded cases, 0 of 23 `dispatched` events name a workspace or a
repository (Codex). In M1 the wall between workspaces is in Magos's
data only (PDR 0003), and the five tasks of #17 run in one repository,
so the refusal fires for 0 of them: its worth is the shape that #37,
#10 and #15 build on (Fable). Tables of threads and runs would be a
second record of what the log holds: a session is made at the dispatch
and kept in `log`, and ADR 0008 refused a second copy of the state
(Fable).

**Readers disagree:** tables of threads and runs. Codex: yes, the link
of a thread to its run written in the transaction of the dispatch.
Fable: no, a run is the session of the log, and a thread of several
sessions comes with #41 in M2.

**Rests on:** in M1 a thread is one session, and the person connects
the repositories of the tasks first. Cheapest test: the matrix of
*How we know it works*.

**Touches decisions:** PDR 0009 holds, and names the resource, not the
folder of a session: how a repository gets its checkout is for #37 and
#10. PDR 0003 gets its first code, in data only. ADR 0001's "keeps the
threads and the runs in SQLite" holds through the table `log`. ADR 0003:
a command that makes a row needs the same rule of ids as the log.
`docs/PRODUCT.md:21`: a session may run with no repository, so the rule
for a dispatch with none must be written.

**Questions:** a lawyer, before a release to other people: the terms of
the providers for private repositories (Q-1 of `PRODUCT.md` already).

**Could not assess:** the hours of work; real use, as the app sends no
dispatch yet.

## The owner's decisions

On 2026-12-03 the owner decided:

- Three tables: workspaces, projects and grants. Threads and runs get
  no tables of their own: a run is a session of the log, and in M1 a
  thread is one session. #14 adds the harness session id that it needs.
- #8 brings the commands of the protocol that make a workspace and a
  project and add and remove a grant, and the list of them in the
  welcome. #37 is the app's screen on them.
- A grant of a workspace covers all of its projects; a grant of a
  project adds to that project only. A choice of repositories in each
  project, or a switch of the workspace for it, comes later as a
  column, with no new model.
- Magos is broad from the start: a workspace may have no GitHub at all.
  So a grant is not tied to GitHub: it names its connector, its
  resource and its hint, and mail or a calendar come into the same table
  later. Hard rules now would make it hard to give agents freedom later.
- A session may run with no repository; then the core checks nothing.
  The core refuses only a session that names a repository that no grant
  of its project or of its workspace covers. Later that refusal can
  become a question to the person, or more freedom for an agent, in one
  function, with no change of the tables.

## Intent

The person connects GitHub resources to a workspace or to a project, and
a session that names a repository starts only when one of those grants
covers it. The core keeps the workspaces, the projects and the grants
across a restart, and gives them to the app at connect, so #37 can draw
them and #15 can offer them in a new thread.

## Goals

1. `core.db` has the tables of workspaces, projects and grants, with
   UUID ids, added by migration 0002 to a database of version 1 with its
   log intact.
2. A client makes a workspace and a project, and adds and removes a
   grant, through commands of the protocol. A resend of a command after
   a lost result changes nothing and gets `alreadyDone`.
3. A client that asks for the overview gets the workspaces, with their
   projects and the grants of each, in the welcome.
4. A dispatch may name a workspace, a project and a repository. The
   core refuses, before a session starts, a dispatch whose repository
   no grant of its project or its workspace covers, and stores nothing
   for it. `dispatched` records the three.

## Non-goals

- The app's screen (#37) and the choice in a new thread (#15).
- The checkout of a repository, and the folder that the Servo gives the
  harness (#37, #10). `start` does not change.
- A new name for a workspace or a project, and their removal. The order
  of workspaces and the archive of threads (#52).
- A choice of repositories in each project, or a switch of the
  workspace that limits its projects.
- A live update of the list to a second client (*My calls*).
- The harness session id of a run (#14).
- A connector other than GitHub; a check of a name against GitHub.
- The workspace, the project and the repository of a session in the
  overview: no screen reads them yet (#15 adds them).

## Anti-goals

The work fails, even when it runs, if any of these happens:

- A session that names a repository that no grant covers reaches a
  Servo.
- A grant of a sibling project, or of another workspace, covers a
  session.
- A refused dispatch stores anything, so the same id fails after the
  person adds the grant.
- A resend of an add makes a second row.
- The tables hold the kinds of GitHub (repository, organization) as
  columns, so that a later connector needs a new table.
- The upgrade of a database of version 1 loses or changes its log.

## Constraints

- One connection to SQLite, rows closed before the next query, and the
  pragmas in the DSN (ADR 0005).
- The commands of a client run one at a time under `c.mu`
  (`commands.go:31`).
- Protocol v1: an older side skips a message kind and a field that it
  does not know, and an optional field raises no version (ADR 0003).
  The app sends no dispatch yet, so no released side reads a new field
  wrong.
- I-1, I-2 and I-8 keep their imports; nothing here touches the Servo.

## Approaches

- **Three tables, commands, the list in the welcome (chosen).** The
  tables sit beside the log, as `core` and `servos` do; the log keeps
  the sessions. The current state has its foreign keys, its checks and
  its unique indexes, and one query answers a dispatch. The ids of the
  rows are the ids of the commands that make them.
- **Five tables, as the issue was written:** the same, and tables of
  threads and runs that mirror the log, kept equal to it at each stop of
  the core. Dropped: a second record of what the log holds, and the
  model of a thread fixed before #41.
- **Events of the log:** a workspace, a project and a grant are entries
  of the log; no new table, a live update and a move by replay (#29)
  for free. Dropped: four new kinds of entry that each client reads or
  skips, a removal as an event, and a state that the core builds again
  from the log at each start, for state that changes rarely.

## The design

### The tables

`apps/magos/internal/core/migrations/0002_workspaces.sql`:

```sql
CREATE TABLE workspaces (id TEXT PRIMARY KEY, name TEXT NOT NULL);

CREATE TABLE projects (
	id TEXT PRIMARY KEY,
	workspace TEXT NOT NULL REFERENCES workspaces (id),
	name TEXT NOT NULL
);

-- A grant gives one resource of one connector to a workspace or to one
-- of its projects: exactly one of the two is set. A removed grant stays
-- as a row, so a late resend of its add finds it and does not give the
-- access back.
CREATE TABLE grants (
	id TEXT PRIMARY KEY,
	workspace TEXT REFERENCES workspaces (id),
	project TEXT REFERENCES projects (id),
	connector TEXT NOT NULL,
	resource TEXT NOT NULL,
	hint TEXT NOT NULL,
	removed INTEGER NOT NULL DEFAULT 0,
	CHECK ((workspace IS NULL) <> (project IS NULL))
);

-- One live grant of a resource for each workspace and each project.
CREATE UNIQUE INDEX grants_workspace ON grants (workspace, connector, resource)
	WHERE workspace IS NOT NULL AND NOT removed;
CREATE UNIQUE INDEX grants_project ON grants (project, connector, resource)
	WHERE project IS NOT NULL AND NOT removed;
```

The DSN gets `_pragma=foreign_keys(1)`. A list is in the order of
`rowid`, the order of the adds; the rows have no time.

A GitHub resource is `owner`, an organization or a user, which covers
all of its repositories, or `owner/name`, one repository. Which one it
is shows in the name; no column says it. GitHub's names do not differ
by case, so the logic stores a GitHub resource, and compares the
repository of a dispatch, in lower case. The table keeps no rule of
GitHub, and the list shows the name in lower case.

The checkout folder of a repository is no column here: an `owner` grant
covers many repositories, and each Servo has its own folder. #37 and
#10 keep it by Servo and repository, in a table of its own or in the
Servo's data.

### The protocol

`schema.json` stays version 1. New types:

```text
AddWorkspace   {id: uuid, name: string}
AddProject     {id: uuid, workspace: uuid, name: string}
AddGrant       {id: uuid, workspace: uuid?, project: uuid?, connector: string, resource: string, hint: string}
RemoveGrant    {id: uuid, grant: uuid}
Workspace      {id: uuid, name: string, grants: [Grant], projects: [Project]}
Project        {id: uuid, name: string, grants: [Grant]}
Grant          {id: uuid, connector: string, resource: string, hint: string}
```

- The union `Message` gets `addWorkspace`, `addProject`, `addGrant`
  and `removeGrant`. Each one gets a `result`, as the other commands.
- `Welcome` gets `workspaces: [Workspace]?`, set when the hello asks
  for the overview, and `[]` for a core with none. A removed grant is
  not in it.
- `Dispatch` and `Dispatched` get `workspace: uuid?`, `project: uuid?`
  and `repository: string?`. `Dispatched` holds the workspace of the
  project when the dispatch names only the project.

The id of `addWorkspace`, `addProject` and `addGrant` is the id of the
row that it makes. So a resend finds its row, also the row of a removed
grant: the core gives `alreadyDone` and changes nothing. A resend never
compares its fields with the row, as a resend of a dispatch does not.
An id is looked up only in the table of its own kind: a client makes a
new UUIDv7 for each command, and the core makes no rule for an id that
a client uses twice across kinds. The id of `removeGrant` is its own:
it removes the grant that it names, and a grant that is removed already
gets `alreadyDone`.

### The commands

The four new kinds run on a path of their own, as `fetch` does
(`clients.go:27`, `fetch.go:22`), not through `run`, which forwards to a
Servo. They run under `c.mu`, one at a time with the other commands.
Each one looks up its id first, with a select, as `run` does
(`commands.go:46`): an `INSERT OR IGNORE` would also swallow a unique
index and give `alreadyDone` for a refusal. An error of the store closes
the connection, as in `run`, and the client sends the command again.

A refused command gets `refused` with its reason:

- `addWorkspace`: a name of only white space, or longer than 100
  characters.
- `addProject`: a workspace that does not exist; a name as above.
- `addGrant`: not exactly one of `workspace` and `project`; a target
  that does not exist; a connector other than `github` ("the core does
  not know the connector …"); a resource that is not `owner` or
  `owner/name` by GitHub's characters; a hint longer than 1000
  characters; a live grant of the same resource on the same target.
- `removeGrant`: a grant that does not exist.

Names may repeat: two workspaces, or two projects of one workspace, may
have the same name. The limits of length keep each row small: a grant
at its longest is about 6 KB of JSON (a hint of control characters,
six bytes each), so about 2,700 of them fill the 16 MiB of a welcome
(corrected in review). The count of rows has no limit, as the count of
sessions in ADR 0008 has none; a `ponytail:` comment at the welcome
names that ceiling.

The SQL is in the store (*Files*); the rules above are in the logic.

### The check of a dispatch

`check` (`commands.go:107`) checks the scope of a dispatch before it
picks a Servo. `check` gets an error return for the store's error, and
`run` handles it as its other errors of the log: the connection closes,
and the client sends the command again.

1. A project that does not exist: refused. Its workspace is the
   workspace of the dispatch; a dispatch that names another workspace
   is refused ("the project is in another workspace").
2. A workspace that does not exist: refused.
3. A repository that is not `owner/name`, as `""`: refused. An absent
   field is no repository; an empty one is a wrong one.
4. A repository with no workspace, or one that no grant covers:
   refused, "no grant of the project or of its workspace covers
   owner/name".
5. No repository: nothing more is checked, with or without a
   workspace.

A grant covers the repository `owner/name` when it is not removed, its
connector is `github`, its target is the workspace or the project of the
dispatch, and its resource is `owner` or `owner/name`, both in lower
case. One query of the store answers it.

`Dispatched` carries the three fields, and the fold does not read them:
`Session` gets none (*Non-goals*), so the fold, the Swift fold and the
case files do not change.

### Files

- `apps/magos/internal/core/migrations/0002_workspaces.sql`: the
  tables.
- `apps/magos/internal/core/store_workspaces.go`: the store's methods
  on the three tables, the SQL only.
- `apps/magos/internal/core/workspaces.go`: the four commands, their
  rules, and the check of the scope of a dispatch.
- `commands.go`, `clients.go`, `store.go` (the pragma): the calls into
  the above.
- `packages/protocol/schema.json`, the generated Go and Swift types,
  and `samples.jsonl`: a line for each new message kind, and a welcome
  with workspaces.

### Docs and records in the same pull request

- ADR 0009 *Where the core keeps workspaces, projects and grants*: the
  tables beside the log, the runs and the threads in the log, the id of
  a row from its command and its limit (a removed grant stays a row),
  the list in the welcome, no live update, and the checkout folder out
  of `grants`. It adds to ADR 0003's list of commands and to the
  meaning of `alreadyDone` and `done` there (`0003:106-117`), and to
  ADR 0008's `overview` of the hello (`0008:57-60`), as ADR 0008 added
  to ADR 0003. Its line in the index of `docs/ARCHITECTURE.md`.
- ADR 0005: a line under `## Updates` for the third pragma,
  `foreign_keys` (`0005:40-41`).
- `docs/ARCHITECTURE.md`: the core keeps the workspaces, the projects
  and the grants (not "will keep"), and the log of the sessions beside
  them (`:17-19`); the data layer is the type `store` (`:96-97`), so a
  new file of it does not make the sentence false. The comment of
  `store` (`store.go:23`), which calls it the log.
- PDR 0009 rewritten by the owner's decisions above: the grant of a
  workspace covers its projects, a grant names a connector and a
  resource, a session with no repository runs, and the refusal is
  narrow. A line under `## Updates`.
- The doc comment of `package core` (`core.go:1`): "keeps", not "will
  keep".
- A subagent finds each other passage that the change makes false, as
  in ADR 0003 or `AGENTS.md`.

## My calls, for the owner to check

- The ids of a new workspace, project and grant come from the client,
  as the ids of its commands: a resend is safe with no table of
  commands.
- The core checks only the form of a GitHub name, and never asks GitHub
  whether it exists: no network on the path of a dispatch.
- A GitHub name is kept and compared in lower case, as GitHub does not
  tell names apart by case; the list shows it in lower case.
- A removed grant stays as a row with `removed`, so a late resend of
  its add cannot give the access back; a new add of the same resource
  makes a new row.
- A second client sees a change at its next connect. In M1 one app
  makes the changes and knows them from its own results. A live update
  comes with the iPhone app (#26): the whole list to each client after
  each command, under `c.mu`.
- A dispatch with a workspace and no repository is checked for the
  workspace only, so the app can start a free conversation in a
  workspace.
- The hint may be empty: the person can add it later in #37.
- A name has at most 100 characters and a hint at most 1000, counted as
  Unicode code points after the white space at both ends is cut off;
  the core stores the cut name. Names may repeat.
- `Dispatched` records the repository in lower case, the form of the
  grant that covers it.

## Left to the builder

- The names of the Go functions, and how the store builds the nested
  list (three queries, or one).
- The exact text of each reason.
- The regular expression of a GitHub name, from GitHub's rules: an
  owner of letters, digits, hyphens and `_` (a managed user of GitHub
  Enterprise, added in review), up to 39; a repository of
  letters, digits, `.`, `-` and `_`, up to 100.

## How we know it works

- A Go test of the core with two workspaces, each with two projects:
  - a grant of the repository or of its owner, on the workspace or on
    the project, lets the dispatch start (four ways);
  - a grant of the sibling project, a grant of the other workspace, a
    removed grant and no grant refuse it, with no entry in the log and
    no `start` to the Servo; after the grant is added, the same id
    starts the session;
  - `Magos-AI/Magos` matches a grant of `magos-ai`;
  - a dispatch with no repository starts, with a workspace and without;
  - a project of the other workspace is refused.
  - an empty `repository` is refused.
- A Go test of the commands: each refusal above; a resend of each add
  gets `alreadyDone` and makes no row, also after a restart of the core;
  a resend of an add after its grant is removed gets `alreadyDone`, and
  the grant stays removed; the same resource can be added again after a
  removal.
- A Go test of the welcome: a client that asks for the overview gets the
  workspaces, their projects and the live grants of each, in the order
  of the adds, and `[]` from an empty core; a client with a cursor gets
  none.
- A Go test of the store: a `core.db` of version 1 with entries in its
  log opens at version 2 with the same entries.
- `samples.jsonl` holds each new message kind, and the existing test
  decodes and encodes it back in Go and in Swift.
- `make check`.
