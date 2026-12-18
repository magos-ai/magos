# 0009 The core keeps workspaces, projects, their agents and grants in tables beside its log

- Status: accepted
- Date: 2026-12-03

## Updates

- 2026-12-03 #81: Decision, *The tables*. Was: "The rows have no time: a list is in the order of `rowid`, the order of the adds. The DSN turns on `foreign_keys` (ADR 0005)."
- 2026-12-03 #81: Decision, *The list goes in the welcome*. Was: "A client that asks for the overview (ADR 0008) gets `Welcome.workspaces`: each workspace with its projects, and the live grants of each, in the order of the adds."
- 2026-12-03 #81: Decision, *No live update*. Was: "In M1 one app makes the changes, and knows from its results which of them the core took. A result gives no stored value: the core trims a name and a hint and writes a resource in lower case, and the app sees that form in the list of its next welcome."
- 2026-12-03 #81: Decision, *The scope of a dispatch*. Was: "The fold does not read the three fields."
- 2026-12-03 #81: Decision, *The id of a row is the id of its command*. Was: "So a resend is safe with no table of commands."
- 2026-12-06 #104: Title. Was: "The core keeps workspaces, projects and grants in tables beside its log".
- 2026-12-06 #104: Options considered. Was: "Three tables beside the log, commands of a client, and the list in the welcome: chosen."
- 2026-12-06 #104: Context. Was: the context ended at "The rules of access that the person sees are in PDR 0009."
- 2026-12-06 #104: Decision. Was: "We will keep the workspaces, the projects and the grants in three tables of `core.db`, beside the log, and the runs and the threads in the log."
- 2026-12-06 #104: Decision, *The commands*. Was: "the removal of a grant that does not exist." as the last reason to refuse, and no main agent.
- 2026-12-06 #104: Decision, *The id of a row is the id of its command*. Was: "An add looks up its id first, with a select, in the table of its own kind only."
- 2026-12-06 #104: Decision, *The scope of a dispatch*. Was: "The Go fold and the Swift fold read only the workspace, into the session (ADR 0008)."
- 2026-12-06 #104: Decision, *The list goes in the welcome*. Was: "each workspace with its colour, its glyph, its projects, and the live grants of each, in the order of the adds."
- 2026-12-06 #104: Decision, *No live update*. Was: "appends a workspace that it adds from its own result, with the trimmed name and the two keys,"
- 2026-12-06 #104: Consequences. Was: "An id is looked up only in the table of its own kind, so the core makes no rule for an id that a client uses twice across kinds.", and "The welcome holds every workspace, project and live grant"
- 2026-12-06 #104: Confirmation. Was: no test of the agents.
- 2026-12-08 #112: Decision, *The agents*. Was: no look of an agent.
- 2026-12-08 #112: Decision, *The list goes in the welcome*. Was: "its main agent, its projects with their agents,".
- 2026-12-08 #112: Decision, *No live update*. Was: "appends a workspace that it adds from its own result, with the trimmed name, the two keys and its main agent (the id of the add, the trimmed name, and `main`), until the next welcome gives the stored form."
- 2026-12-08 #112: Confirmation. Was: no test of the look of an agent.
- 2026-12-18 #94: Decision, *The tables*. Was: no table of items of a library.
- 2026-12-18 #94: Decision, *The scope of a dispatch*. Was: "`Dispatched` records the workspace and the project, and the repository in lower case."
- 2026-12-18 #94: Decision, *The list goes in the welcome*. Was: "and the live grants of each, in the order of the adds."

## Context

A workspace holds one area of the person's life, and a project lives
inside a workspace (PDR 0003). Access is granted per resource, to a
workspace or to one of its projects (PDR 0009). Until #8, a dispatch
named only a harness, a prompt and a Servo, so any session started. The
app (#37) had no place in the core to keep what the person connected.
The done-when of M1 names the refusal of a session on a repository with
no grant.

The log holds the sessions already: the core makes a session at its
dispatch and keeps it in the table `log` (ADR 0003). ADR 0008 dropped a
second copy of the state of the sessions, as it can disagree with the
core.

On 2026-12-03 the owner chose in #8: three tables, for the workspaces,
the projects and the grants, and no tables for the threads and the
runs; the commands of the protocol that make a workspace and a project
and add and remove a grant; and the list of them in the welcome. The
rules of access that the person sees are in PDR 0009.

On 2026-12-06 (#104) the owner chose a table of agents. Magos has three
levels (PDR 0024): a workspace, its projects, and the agents of each
project. A workspace has a main agent, a project has a main agent with
its name, and a session belongs to an agent. The window of #103 shows
them, and a project gets more agents in M2 (#108).

## Options considered

- Four tables beside the log, for the workspaces, the projects, their
  agents and the grants, commands of a client, and the list in the
  welcome: chosen. #8 chose the first three, and #104 added the agents. The current state has its foreign keys, its
  check and its unique indexes, and one query tells whether a grant
  covers the repository of a dispatch.
- Five tables, as #8 was first written: the same, and tables of threads
  and runs that mirror the log, kept equal to it at each stop of the
  core. Dropped: a second record of what the log holds, and the model of
  a thread fixed before #41.
- Events of the log: a workspace, a project and a grant are entries of
  the log, with no new table, and a live update and a move by replay
  (#29) for free. Dropped: four new kinds of entry that each client
  reads or skips, a removal as an event, and a state that the core
  builds again from the log at each start, for state that changes
  rarely.
- A workspace with a name only, as #8 made it: dropped in #81, as the
  rail of the Mac app shows each workspace as a tile with a colour and
  a glyph that the person picks.
- The colour and the glyph as hex values and SF Symbol names: dropped
  for keys, as `green` and `sparkle`, as the iPhone app (#26) maps the
  same keys.
- The colour and the glyph kept on each Mac, not in the core: dropped.
  A second Mac and the iPhone app would show other ones; the core
  keeps them beside the name.
- No table of agents in M1, as #104 was first planned: the row of a
  workspace or of a project is its main agent, and a session gets only
  its project. Dropped in #104: the sessions of M1 would carry no
  agent in the log, which is permanent, and the window of #103 would
  move from places to agents in M2.
- Agents as entries of the log: dropped for the reasons that dropped
  the places as entries.
- No table for the items of a library, as #8 left it: dropped in #94, as
  the items of a place, their commits and their updates need the same
  checks, unique index and welcome list as a grant.

## Decision

We will keep the workspaces, the projects, their agents and the grants
in four tables of `core.db`, beside the log, and the runs and the
threads in the log.

- **The tables.** The migration `0002_workspaces.sql` adds
  `workspaces`, `projects` and `grants`. A project has one workspace. A
  grant has one connector, one resource and one hint, and goes to a
  workspace or to one of its projects: a check keeps exactly one of the
  two. A grant that is not removed is live. A unique index keeps one
  live grant of a resource for each workspace and each project. No
  column holds a kind of GitHub resource, so a later connector uses the
  same table. The rows have no time: a list is in the order of `rowid`,
  the order of the adds. The migration `0003_workspace_look.sql` adds
  to `workspaces` the columns `color` and `glyph`, both NULL in an old
  row. They hold a key that the person picks, as `green` or `sparkle`.
  `addWorkspace` trims each, refuses one longer than 32 characters, and
  stores an empty one as NULL. The core keeps no list of the keys: a
  client shows a key that it does not know as its default. The DSN
  turns on `foreign_keys` (ADR 0005).
- **The items of the library.** The migration `0006_extensions.sql`
  adds `extensions`, beside `grants` and in its shape: an item is a git
  source, a path in it (`''` for none), a full commit id and a name, and
  goes to a workspace or to one of its projects, as a check keeps
  exactly one. A unique index keeps one live item of a source and a path
  for each workspace and each project. A removed item stays as a row, so
  a late resend of its add does not bring it back. The commands
  `addExtension` and `removeExtension` follow the rules of the grants.
  ADR 0016 has the rest.
- **The agents.** The migration `0004_agents.sql` adds `agents`. An
  agent has a name and is in a workspace or in a project: a check keeps
  exactly one of the two. An agent of a workspace is its main agent,
  and a second check keeps it so. A unique index keeps one agent for
  each workspace, and another one main agent for each project. The
  migration gives each workspace and each project of an older
  `core.db` its main agent, with the id and the name of the place. A
  `core.db` that holds a workspace and a project with one id fails the
  migration, and the core does not start. A later rename of a place
  writes its main agent too. The migration `0005_agent_look.sql` adds
  to `agents` the columns `color` and `detail`, the look of a project's
  main agent, as keys of the theme, as `teal` or `curl` (ADR 0007,
  #112). Both are NULL in an old row and for the main agent of a
  workspace, which wears the crown in the workspace's colour.
  `addProject` checks the two as `addWorkspace` checks its colour and
  glyph, and the core keeps no list of them either.
- **The runs and the threads.** A run is a session of the log, and in
  M1 a thread is one session. So they get no tables of their own. #14
  adds the harness session id that it needs, and a thread of several
  sessions comes with #41.
- **The commands.** A client sends `addWorkspace`, `addProject`,
  `addGrant` and `removeGrant`, each with an id that the client makes,
  and each gets one `result`. They add to the commands of ADR 0003.
  They run under `c.mu`, one at a time with the other commands, but not
  through `run`, as they forward nothing to a Servo. The rules of the
  commands are in the logic, and their SQL is in the store. The core
  refuses a command, and gives the reason, for:
  - an empty name, a name of only white space, or a name longer than
    100 characters;
  - a workspace or a project that does not exist;
  - a grant that names both a workspace and a project, or neither;
  - a connector other than `github`;
  - a resource that is not a GitHub `owner` or `owner/name`;
  - a hint longer than 1000 characters;
  - a live grant of the same resource on the same workspace or project;
  - the removal of a grant that does not exist;
  - an add of a workspace or a project whose id an agent has
    ("the id is in use").

  `addWorkspace` inserts the workspace and its main agent in one
  transaction, and `addProject` the project and its main agent. No
  command adds an agent in M1: #108 adds one for a second agent of a
  project.

  A length counts Unicode code points, after the white space at both
  ends is cut off, and the core stores the cut text. Names may repeat,
  and a hint may be empty.
- **The id of a row is the id of its command.** An add looks up its id
  first, with a select, in the table of its own kind. When the row
  exists, the add gets `alreadyDone` and changes nothing. An add of a
  workspace or a project then looks its id up in `agents`, and is
  refused when an agent has it. The main agent that the add makes has
  the id of the add, so a client knows it with no new field in the
  command or its result. The core itself finds a main agent by a query
  on its place, never by that equality, so a later main agent, after
  an archive (#114), can have an id of its own. It does not
  compare its fields with the row, as a resend of a dispatch does not.
  The core does not use `INSERT OR IGNORE` here: it would also swallow
  a unique index, and give `alreadyDone` for a refusal. The id of
  `removeGrant` is its own, and the core does not store it: a grant
  that is removed already gets `alreadyDone`. So a resend is safe with
  no table of commands. The Mac app gives its first-run "Personal" one
  fixed id, so two copies of the app on one empty core make one
  workspace: the second add gets `alreadyDone`. This adds to the
  meaning of `alreadyDone` and `done` in ADR 0003.
- **A removed grant stays a row.** The removal sets `removed` on the
  row. So a late resend of its add finds the row, and does not give
  the access back. An add of the same resource with a new id makes a
  new row.
- **GitHub names.** A GitHub resource is `owner`, an organization or a
  user, which covers all of its repositories, or `owner/name`, one
  repository. The core checks only the form of the name, by GitHub's
  characters, and never asks GitHub, so a dispatch needs no network.
  GitHub's names do not differ by case. So the core stores a resource,
  and compares the repository of a dispatch, in lower case, and the
  list shows it in lower case.
- **The scope of a dispatch.** `Dispatch` may name a workspace, a
  project and a repository. One function, `scope`, checks them: `check`
  calls it before it picks a Servo. It refuses:
  - a project that does not exist, or a project in another workspace
    than the workspace that the dispatch names;
  - a workspace that does not exist;
  - a repository that is not `owner/name`, also an empty one;
  - a repository that no live `github` grant of the project or of its
    workspace covers, also a repository with no workspace.

  A dispatch with no repository runs, with a workspace or without one:
  no grant is checked for it. A refused dispatch stores nothing, so the
  same id starts its session after the person adds the grant.
  `Dispatched` records the workspace and the project, and the
  repository in lower case. It records the items that the session gets
  too: the live items of the project, then those of its workspace that
  the project does not repeat, each with its commit, so `forwardOf` makes
  `start` from the entry alone (ADR 0016). When the dispatch names only
  the project,
  `Dispatched` records the workspace of the project. `Dispatched` also
  records the agent: the main agent of the project, or of the workspace
  when the dispatch names no project. A dispatch with neither has no
  agent. The Go fold and the Swift fold read the workspace and the
  agent into the session (ADR 0008). A `Dispatched` entry from before
  #104 has no agent, and its session has none.
- **The refusal is narrow** (PDR 0009). It is in `scope` only. So it
  can become a question to the person, or more freedom for an agent, in
  that one function, with no change of the tables.
- **The list goes in the welcome.** A client that asks for the overview
  (ADR 0008) gets `Welcome.workspaces`: each workspace with its
  colour, its glyph, its main agent, its projects with their agents and
  the colour and the detail of each,
  and the live grants and the live items of each, in the order of the
  adds. A core with none sends `[]`. A client that does not
  ask for the overview gets no list. This adds to the welcome of ADR
  0008.
- **No live update.** A second client sees a change at its next
  connect. In M1 the Mac app makes the changes, and knows from its
  results which of them the core took; two copies of it can run on one
  core. The Mac app (#81) reads the list of the
  welcome, and appends a workspace that it adds from its own result,
  with the trimmed name, the two keys and its main agent (the id of the
  add, the trimmed name, and `main`), and a project in the same way,
  with its main agent in the two keys of its look (#112), until the
  next welcome gives the stored form. A result gives no stored value: the core trims a name
  and a hint and writes a resource in lower case, and the app sees that
  form in the list of its next welcome. A live update
  comes with the iPhone app (#26): the whole list to each client after
  each command, under `c.mu`.
- **The checkout folder is not in `grants`.** An `owner` grant covers
  many repositories, and each Servo has its own folder. #37 and #10
  keep the folder by Servo and repository, in a table of its own or in
  the data of the Servo.

## Consequences

Good:

- A session that names a repository reaches a Servo only when a grant
  of its project or of its workspace covers that repository. A grant of
  a sibling project or of another workspace never covers it.
- A resend of a command, also after a restart of the core, makes no
  second row. A late resend of an add never gives a removed access
  back.
- One query of the store tells whether a grant covers the repository
  of a dispatch, with no network.
- A new connector needs new rules in the logic, not a new table.
- Each session of a dispatch that names a place carries its agent from
  its first entry, so each client folds the same agent for it.

Bad:

- The welcome holds every workspace, project, agent and live grant, beside the
  sessions of ADR 0008, in one message of at most 16 MiB. A grant with
  a hint of 1000 control characters as U+0001, which JSON writes as
  `\u0001` in six bytes each, is about 6 KB of JSON, so about 2,700
  such grants fill the message. The count of rows has no limit. Past
  the limit, the writer closes the connection at each connect, as in
  ADR 0008. The way past it: send the list apart, or in pages.
  `clients.go` marks it.
- A second client does not see a change until it connects again (#26).
- A removed grant never leaves its table.
- The core checks a grant only at the dispatch. A removed grant does
  not stop a session that started under it.
- An add of a workspace or a project looks its id up in its own table
  and in `agents`, so a workspace and a project never share an id. A
  grant id is looked up only in `grants`, so the core makes no rule for
  a grant id that a client also uses for a place.
- In M1 the wall between workspaces is in Magos's data only (PDR 0003).
  The core checks the repository that a dispatch names, and does not
  keep the session out of another repository.
- The check of a grant is only as strong as the access to the socket.
  Each process of the person can connect as an app (ADR 0003, #13),
  add a grant, and then dispatch under it.

## Invariants

None.

## Confirmation

`TestWorkspaceCommands`, `TestDispatchScope`,
`TestDispatchAfterTheGrant`, `TestWorkspacesInTheWelcome`,
`TestWorkspaceLook` and `TestAgentLook` in
`apps/magos/internal/core/workspaces_test.go`;
`TestVersionOneKeepsItsLog`, `TestVersionTwoKeepsItsWorkspaces`,
`TestVersionThreeGetsMainAgents`, `TestVersionFourKeepsAgentsWithNoLook`,
`TestForeignKeysHold`,
`TestWorkspacesInOrder`, `TestOneMainAgent`, `TestMainAgentOfAPlace`
and `TestLiveGrantIsUnique` in
`apps/magos/internal/core/store_test.go`; a line of each new message
kind in `packages/protocol/samples.jsonl`, which the Go and the Swift
tests decode and encode back; and `packages/protocol/cases/hand-agent.json`,
which both folds read.
