# A sheet makes a project with its name and the look of its main agent, and the window opens on it (#112)

**Problem:** the person cannot make a project in the app. The rail of
#103 has no "+", and the owner's core holds 1 workspace, 0 projects
and 0 grants, so the rail of projects stays empty.

**Touches:** `apps/mac/Sources/Magos/Workspaces/NewWorkspaceSheet.swift:5`
the sheet that makes a workspace, with its colour and glyph pickers,
the pattern of the new one;
`apps/mac/Sources/Magos/Workspaces/WorkspaceStore.swift:54` the add of
a workspace, and `:184` the pair of an agent;
`apps/mac/Sources/Magos/Characters/ThemeManifest.swift:34` the pair of
a slot; `apps/mac/Sources/Magos/Workspaces/WorkspaceRail.swift:43`
the tiles of the rail; `apps/mac/Sources/Magos/MagosApp.swift:50`
File › New Workspace…; `apps/mac/Sources/Magos/Window/WindowPlaces.swift:154`
the window that follows the select of an add;
`apps/mac/Sources/Magos/Window/AgentPane.swift:7` the centre of an
agent; `apps/magos/internal/core/workspaces.go:195` `addProject`, which
makes a project and its main agent, with the id of the project, in one
transaction (#119); `:87` `cleanLook`, the check of a workspace's
colour and glyph; `apps/magos/internal/core/store_workspaces.go:80`
`insertProject`; `apps/magos/internal/core/store_agents.go:42`
`readAgents`, the agents of the welcome;
`apps/magos/internal/core/migrations/0003_workspace_look.sql` the
look of a workspace; `packages/protocol/schema.json:23` and `:56`
`AddProject` and `Agent`.

**Verdict:** do it, with the name and the look of the main agent. Both
readers of `craft:product` (Opus and Codex) said "do it", and
recommended the sheet as the sketch draws it: `addProject`, then one
`addGrant` for each line of the repositories. The owner chose on
2026-12-08:
- the name with no repositories: the sheet connects no GitHub, and the
  repositories of a project come through the connectors, decided apart
  (#37);
- the shape and the colour of the main agent, picked in the sheet and
  kept by the core, so that each client shows the same pair (PDR 0023:
  "The pair of shape and colour names the agent").

**Touches decisions:** PDR 0017, PDR 0024 and PDR 0026 said that the
sheet asks the name and the repositories; PDR 0023 said that the agents
of the projects take the pairs of the slots, and that the person "can
pick another pair". ADR 0009 gets the look of an agent beside the look
of a workspace; ADR 0007 says that a kept pair wins over the slot.

## Intent

In M1 the person makes a project in the open workspace with a sheet,
and the project starts with its main agent, which takes its name (PDR
0024). The person picks the agent's shape and colour there, as a
workspace's colour and glyph are picked in its sheet. The Constructor,
which makes more agents of a project in a chat, comes in M2 (#108).

## Goals

- "+" on the rail, File › New Project… and a button in the centre of a
  workspace with no project open one sheet: "New project in <the
  workspace>", with the name, the colour and the shape.
- Create sends `addProject` for the open workspace, with the name and
  the two keys of the look. On its result the project's tile shows on
  the rail in the picked pair, and the window opens on the project's
  main agent.
- The core keeps the colour and the shape of an agent, and gives them
  in the welcome; every client shows the kept pair.
- A refusal of the core shows under the name, and the sheet stays open.

## Non-goals

- No repositories, no grant and no GitHub in the sheet: the
  connectors of a project are #37's.
- No change of the look, the name or the place after the add: no
  rename, no archive and no remove of a project (#121), and no pick of
  another pair later (#93, #115).
- No look picked for the main agent of a workspace: it stays the crown
  in the workspace's colour (PDR 0023).
- No Constructor, and no second agent of a project (#108).

## Approaches

The repositories:

1. The sketch's sheet, with existing commands: `addProject`, then one
   `addGrant` for each line of the repositories, each line checked in
   the app as the core checks it, with ids that the sheet keeps for a
   retry. Recommended by both readers. Dropped by the owner.
2. One command: `AddProject` gets the repositories, and the core makes
   the project and its grants in one transaction. Dropped with 1.
3. The name only: no grant from the sheet. **The owner's choice**, on
   2026-12-08: "давай пока создание проекта без github, репозитории
   будут через коннекторы-интеграции отдельно решать" (for now, make a
   project without GitHub; the repositories come through the
   connectors, decided apart).

The look of the main agent:

1. A pick in the sheet, kept by the core: two optional keys on
   `AddProject` and on `Agent`, two columns of `agents`. **The owner's
   choice**, on 2026-12-08, after "если у нас проект создается вместе с
   агентом, то мы же можем сразу выбрать форму и цвет агента?" (if a
   project is made with its agent, can we pick the agent's shape and
   colour at once?).
2. A preview only: the sheet shows the pair of the agent's slot, and
   the pick stays in #93. Cheap, but no pick.
3. A pick kept on each Mac: dropped, as ADR 0009 dropped it for the
   look of a workspace: a second Mac and the iPhone app (#26) would
   show another pair.

## The design

The look is the approved sketch
`2026-12-06-workspaces-projects-agents-sketches/f-new-project.png`,
with no Repositories field, and with the colour and shape rows of the
workspace sheet; `e-no-project.png` draws the button in the centre.

**The sheet.** `NewProjectSheet`, in `Workspaces/` beside
`NewWorkspaceSheet`, and built as it is: 440 wide, padding 20, a
corner of 18, the same field and the same rows of buttons.

- The head: a plate of 40, as the project's tile on the rail will be,
  with the agent's face in the picked pair (`AgentFace`, so the
  setting Agent icons shows the flame or the initials of the name), and
  the title "New project in <the workspace's name>".
- "Name": a field with the placeholder "For example, Shop". Return in
  it creates.
- "Colour": a circle for each colour of the theme's palette, nine in
  the built-in theme, the picked one ringed, as in the workspace sheet.
- "Shape": a square of 34 for each detail of the theme but the crown,
  five in the built-in theme, each with the flame of that detail in the
  picked colour; the picked one filled, as the glyph rows of the
  workspace sheet. The crown is the main agent of a workspace (PDR
  0023).
- The first sentence of the sketch, "The project starts with its main
  agent, named as the project.", in secondary text.
- The spinner in its reserved slot, Cancel, and Create, the default
  button, disabled while the trimmed name is empty or an add waits. A
  refusal shows in red under the field.

The sheet opens on the next free pair: the pair of the first slot,
from the slot after the last agent of the workspace on, that no agent
of the workspace wears (ADR 0007). The sheet closes itself when the
workspace in the list holds its project, as the workspace sheet does.
Cancel closes it; an add that waits goes on, and no longer opens its
project. With no theme manifest, the two rows do not show, and the
add sends no look.

**The entries.**

- "+" on the rail: a plate of 40 in a row of 48, as a project's tile,
  with a dashed border and a plus, after the last project; with no
  project, after the hairline under the main agent. It scrolls with the
  projects. Its help is "New Project · ⌘N". With no link to the core it
  is hidden (PDR 0026: a control that cannot be pressed is hidden).
- File › New Project…, ⌘N, after New Workspace…: dimmed with no link to
  the core, and at "Other", which has no workspace (PDR 0026: a command
  that cannot run is dimmed, never hidden). It opens the window too, as
  New Workspace… does. The command reads the places that the app holds
  (`AppDelegate.places`), not the focused value of the Go menu: with the
  window closed, as from the tray, it opens the sheet for the workspace
  that the window showed last. My call: #108 gives each window its own
  places and settles this again.
- The centre of a workspace's main agent while the workspace has no
  project: under the character and its line, the sketch's sentence
  "Make a project with “+” when a direction needs its own repositories,
  agents and memory." and the button New project. The sketch's title
  "Talk to <the workspace> right here" and its sentence on topics come
  with the chat of #15: until then there is nothing to talk in. With no
  link to the core, the sentence and the button are hidden. My call.

**The protocol.** Two optional fields, within v1 (ADR 0008), as the
look of a workspace: `AddProject.color` and `AddProject.detail`, the
look of the project's main agent; `Agent.color` and `Agent.detail`, in
the welcome. Each holds a key of the theme, as `teal` or `curl`. The
generator writes the Go and the Swift types; `samples.jsonl` gets the
two fields on its `addProject` and on the agent of a project in its
welcome. The generated Swift initialisers have no defaults, so each
`Agent(id:name:main:)` of the app and its tests gets the two fields.

**The core.** The migration `0005_agent_look.sql` adds to `agents` the
columns `color` and `detail`, NULL in an old row and for the main agent
of a workspace. `addProject` checks the two keys with `cleanLook`, as
`addWorkspace` checks its colour and glyph: it trims each, refuses one
longer than 32 characters, and stores an empty one as NULL. The core
keeps no list of keys. `insertProject` writes them on the main agent,
in its transaction, and `readAgents` gives them in the welcome. A core
of before this change skips the two fields (ADR 0003): its project gets
the pair of its slot. The app shows the picked pair until the next
welcome, then the slot's pair. That core runs only when an older copy
of the app started the helper last (#12), so the app does not test the
core for the fields. My call.

**The app.** `ThemeManifest` gives the pair of a detail and a colour
key, as it does for the entries of `order`, and the keys of its palette
and of its details but the crown. `Workspace.pair(of:)` gives the main
agent of the workspace the crown in its colour, as now; any other agent
the kept pair, when the agent has both keys, the theme has both, and
the detail is not the crown, which only the main agent of a workspace
wears (PDR 0023) and another client could send; else the pair of its
slot. The keys are those of the built-in theme: a theme without them
shows the slot's pair, as a client shows a workspace key that it does
not know as its default (ADR 0009). A pick for each theme is #93's.

Two agents of one workspace may wear one pair (the owner, 2026-12-08):
the sheet starts on a free pair, and the person may pick a worn one,
with the preview in sight. When every pair but the crown's is worn, 45
in the built-in theme, the sheet starts on the pair of the next slot.

**The state.** `WorkspaceStore` holds the open sheet in one value,
`sheet`, in place of the flag `composing`: none, the sheet of a
workspace, or the sheet of a project with the id of its workspace. So
two sheets are never asked at once, and an entry does nothing while a
sheet is open, as ⇧⌘N over the project sheet (my call: SwiftUI would
queue a second sheet). The entry of a project takes the shown
workspace, so a switch while the sheet is open does not move the
project. `addProject(name:look:in:)`, the look as the two keys,
sends `AddProject` with a
new id, the trimmed name and the two keys, and keeps the add in
`waiting` as an add of a workspace. On `done` or `alreadyDone` it
appends the project to its workspace, unless the list holds it, with
its main agent: the id and the name of the project (ADR 0009) and the
two keys; and it asks the window to open the project, unless a cancel
came. On a refusal it keeps the reason by the id of the add. The next
welcome gives the project in its stored form.

**The window.** `selectRequest` holds the id of a workspace or of a
project that an add made. `WindowPlaces.follow()` opens a workspace by
its id, as now, or the workspace of a project and the project's rail
item. A choice of the person beats it, as now.

**Tests.**

- The core: `addProject` with a look keeps it on the main agent, and
  the welcome gives it; with none, or with empty keys, the two are nil;
  a key longer than 32 characters is refused; the migration leaves the
  old agents with no look.
- `WorkspaceStoreTests`: the add sends `AddProject` with the
  workspace's id, the trimmed name and the two keys; `done` and
  `alreadyDone` append the project once, with its main agent in its
  look, and ask to open it; a refusal keeps its reason and appends
  nothing; a cancel keeps the add but not the open; a second entry
  while a sheet is open changes nothing.
- The pair: a kept pair wins over the slot; a key that the theme does
  not have gives the slot's pair; the main agent of a workspace stays
  the crown, and a kept crown gives the slot's pair; the next free pair
skips a pair that an agent wears, and with all of them worn is the
pair of the next slot.
- `WindowPlacesTests`: the select of a project add opens its workspace
  and its rail item.

**Docs.** PDR 0017, PDR 0024 and PDR 0026: the sheet asks the name and
the look, with no repositories. PDR 0023: the person picks the pair of
a project's main agent in its sheet. ADR 0009: the look of an agent,
its migration, its check and the welcome. ADR 0007: a kept pair wins
over the slot, as keys of the built-in theme. ADR 0009's Confirmation
names the test of the migration. `docs/ARCHITECTURE.md`: the codemap of
`Workspaces/` names the sheet of a project, and that of `Characters/`
says that `ThemeManifest.swift` gives a kept pair too. Each ADR and PDR
gets a line under Updates.

## Left to the builder

The exact dash and colour of the "+" plate, from the sketch and the
tiles beside it; the order of the code inside the files.
