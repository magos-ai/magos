# The window of three levels: the switcher, the projects on the rail, the agents as tabs (#103)

**Problem:** the person who opens Magos.app sees one list of a
workspace's sessions and one "Development" flame. The projects of a
workspace and the agents of a project, which the core keeps since #119,
do not show, so the three levels of PDR 0024 do not exist on screen.

**Touches:** `apps/mac/Sources/Magos/Window/MainView.swift:21` the
window: the rail, the list of sessions (`:35`) and the agent in the
toolbar (`:105`); `apps/mac/Sources/Magos/Workspaces/WorkspaceRail.swift:6`
a tile for each workspace, "+", the runners;
`apps/mac/Sources/Magos/Workspaces/WorkspaceStore.swift:7` the
workspaces and the current one;
`apps/mac/Sources/Magos/Characters/WorkspaceAgent.swift:5` the one
agent "Development"; `apps/mac/Sources/Magos/Characters/AgentStrip.swift:7`
the flames in the toolbar;
`apps/mac/Sources/Magos/Characters/CharacterTheme.swift:128` the pair
of a slot, only the slots of `order`;
`apps/mac/Sources/Magos/MagosApp.swift:40` the menu commands;
`packages/protocol/schema.json:52` to `:56` `Session.agent`,
`Workspace.agent`, `Project.agents`.

**Verdict:** do it another way: build the part that the data of M1
fills, walk it, and move the parts that need several agents in a
project to #108.
**Why:**
- The live core holds 1 workspace, 0 projects and 0 sessions (read on
  2026-12-07). Nothing sends `addProject` or a dispatch until #112 and
  #15.
- In M1 each project has one agent, so tab scroll, the pinned tab,
  reorder, ⌃Tab and "+" on the strip show nothing.
- 3 of the 5 sections of the panel, the list page and the pulse are M2.
- #83 built the current frame in about 6 h (+3088/−135). PDR 0026 is
  revisited at the walk, so a thinner build reaches the walk sooner.
**Options:**
1. (recommended, taken by the owner on 2026-12-07) The M1 part: the
   switcher, the main agent and the project tiles with counts; the
   tabs from data, with no scroll, pin or reorder; the panel as an
   `.inspector` with Chat and Tasks; a back stack in each place with ‹
   and ⌘[; and the last place of each workspace. Scroll, pin, reorder,
   ⌃Tab and Open in New Window go to #108. Cost: about the size of #83.
2. #103 in full. Cost: about 1.5–2× #83, an estimate. Half of it cannot
   be seen on M1 data.
3. Defer it until #15 and #89. Cost: #112 stays blocked, and #15 builds
   into a frame that #103 then replaces.
**Rests on:** no M1 issue adds a second agent to a project or fills
Settings, Topics or Screens. #105, #106, #108, #109, #110 and #115 are
M2. Cheapest test: a walk with one fixture project.
**Touches decisions:**
- PDR 0026: this walk is its revisit; it gives ⌘1–9 to the
  workspaces, and the owner moved them (below); its "Tasks" are
  routines, but the M1 Done-when means the person's tasks; a click on
  the name opens the settings page, which no M1 issue of this window
  builds, so in M1 the name is plain text.
- PDR 0024 and PDR 0007 say "until #103 the app shows Development".
  They become false at the merge.
- PDR 0023 and ADR 0007: they name Development as slot 1; they take an
  agent's state from the sessions of its workspace, which after #103
  comes from the agent's own sessions.
**Readers disagree:** Codex says "do it", with the agent's sessions as
Tasks in the panel. Opus says "do it another way", with the sessions in
the chat column until #15, and Chat with Tasks in the panel. The owner
took the panel (below).
**Could not assess:** whether an `.inspector` attached to the content
stays under a `.unified` toolbar that holds the tabs on macOS 27. Apple
puts an inspector under the toolbar when it is inside the navigation
container, and at full height, splitting the toolbar, when it is
outside (WWDC23, session 10161). The spike shows it.
**Sources:** [WWDC23 10161](https://developer.apple.com/videos/play/wwdc2023/10161/),
[forum 739302](https://developer.apple.com/forums/thread/739302),
[the Slack switcher, 2023](https://tidbits.com/2023/09/21/how-to-restore-the-slack-workspace-sidebar/),
[Apple, Group tabs in Safari on Mac](https://support.apple.com/en-am/guide/safari/ibrwa2d73908/26.0/mac/26)

## Intent

Magos has three levels (PDR 0024): a workspace, its projects, and the
agents of each project. A project is an agent: its main agent carries
its name. The window shows the three levels as the sketches of
2026-12-06 draw them (`2026-12-06-workspaces-projects-agents-sketches/`),
so the person sees which project and which agent waits for them, and
reaches its task in one or two clicks. Nothing of another workspace
shows at rest: the person shares the screen.

This change also ends the stand-in agent "Development" of each
workspace: each agent shows its own state, from its own sessions.

## Goals

- The rail: the switcher of workspaces, the main agent of the open
  workspace, a tile for each of its projects with the count of what
  waits, and the runners button at the foot.
- The tabs in a row under the toolbar: the agents of the open project,
  from the data, the project's main agent first.
- The centre of a tab: its agent, as a large character with its state,
  until #15 brings the agent's chat.
- The panel on the right, as an inspector: Chat, and Tasks, the
  sessions of the agent. A task opens a page inside the tab, with ‹ and
  ⌘[ back.
- The window keeps the last place of each workspace, and each tab keeps
  its page.
- The tray and a notification open the exact agent and task of their
  session.
- Agent icons are flames by default, and initials by a setting in
  Settings (⌘,), so the owner can judge both in the live app.
- #95 rides along: the three stores become `@Observable`.

## Non-goals

- Tab scroll, with the main agent's tab in place while the others
  scroll, reorder, ⌃Tab and Open in New Window (#108, M2).
- Settings, Topics and Screens in the panel (#115, #105, #109, M2), the
  pulse of the Chat row (#110, M2), the list page (#106), ⌘K (#107).
- The agent's chat and its field (#15). The page of a task here is a
  stand-in that #15 fills.
- "+" on the rail (#112) and "+" after the tabs (#108): each comes with
  the issue that makes it work.
- The settings page of an agent, which a click on its name opens (#37
  makes its first part, #115 the rest).

## Anti-goals

- A control that cannot be pressed shows in the window (#81). In the
  menu bar it is dimmed.
- A count or a tray link that leads to the wrong agent. The test of
  Codex's reader: one waiting session must light only its own agent,
  and the tray must reach its exact session.
- A label that repeats what the screen or a menu already shows. The
  owner removed the name under the switcher on 2026-12-07 for that.
- A character that moves at rest (PDR 0023).

## Decided by the owner

- 2026-12-07, the scope: option 1 of the report above.
- 2026-12-07, the centre until #15: the agent in the centre (its
  character, name and state line); its sessions are the Tasks of the
  panel; a click on a task opens a stand-in page inside the tab (its
  title, state, harness and model, time and last step) with ‹ back. #15
  fills that page and adds the chat field (written in a comment on
  #15).
- 2026-12-07, the keys: ⌘1 opens the main agent of the workspace, and
  ⌘2–9 its projects in rail order. ⌃⌘1–9 switch workspaces, as does the
  switcher. PDR 0026 changes so.
- 2026-12-07, the look: the sketches settle the layout, not the look.
  The look comes from the apple-design skill, on a canvas of two rails
  in two kinds of icons. The owner chose the floating glass rail
  (variant A). The icons of agents are flames by default and initials
  by a setting, to judge both in the live app. No name under the
  switcher: it repeats the menu and the title.
- 2026-12-07, after the design review of the canvas: the tabs stand in
  the toolbar row, as in Safari, not in a strip under it. The same day,
  the owner asked for tabs that look native: they take the look of the
  window tabs of macOS 27. No ★ marks a main agent, on the rail, on the
  tabs or in text: its shape and its first place say it.
- 2026-12-07, later: the owner moved the tabs to a row under the
  toolbar, as Safari's separate tab bar, and found the top untidy: the
  title, the tabs and the rail stood out of line. A second design review
  measured macOS 27 on this Mac and gave one grid (*The grid*): the rail
  runs to the top of the window and holds the window buttons; the main
  agent's tab is pinned, its icon alone, under the title, which names
  the project. The owner approved it on the canvas.

## Approaches

1. **(taken) The app's own frame in SwiftUI.** The glass rail stands in
   `safeAreaBar(edge: .leading)` and holds the window buttons, the tabs
   are a bar over the chat column, each agent holds a
   `NavigationStack(path:)`, and the panel is a system `.inspector`. It keeps the floating glass rail
   of #81, which the owner chose, and the system's inspector, toolbar,
   back button and scroll edge.
2. **`NavigationSplitView` with the rail as its sidebar.** The system
   sidebar is a list of rows that the person resizes, and its glass
   touches the window's edges (measured on 2026-12-07), not the rail
   inset from them that the owner chose. A column of tiles fights its
   list. Dropped.
3. **AppKit, `NSSplitViewController` and `NSTabViewController`.** It
   gives real tabs, but brings a second UI framework into the app for
   one strip, and `NSTabView` tabs do not hold a character view.
   Dropped.

## What the person sees

The window opens a workspace on its main agent. The sizes are in points,
from the apple-design consult and the two reviews of 2026-12-07. The
canvas (https://claude.ai/artifact/WXdLYHPSzwvAySaZkNBx2F, the owner's;
boards: flames, initials, and two references from this Mac) draws them,
with the parts of M2 that M1 hides. Where the text and the canvas differ, the text
wins. A size that the text leaves out, such as the padding of a tab,
comes from the canvas. The review held the canvas to one
rule: nothing repeats what the screen or a menu already shows.

Colours are semantic (`.primary`, `.secondary`, `.tint`, `.fill`
styles, `.separator`). The only fixed colours are those of the theme and
of the workspaces. Glass stands on two surfaces only: the rail and the
toolbar.

### The grid

The second review measured macOS 27 on this Mac and set one grid, so
that the top of the window reads as one line. In points, on a window
1140 wide:

- **Across:** the rail from 8 to 90, with the window buttons inside it
  at 19, 42 and 65; the title's text from 108, where macOS puts it
  beside a sidebar; the chat column from 98, the rail's edge and 8, to
  872 with the inspector shown, 8 before it, or to 1132; the inspector
  from 880 to the edge, at full height, with its toggle at 1096 to 1132.
- **Down:** the window buttons, the title and the toggle centred on 26;
  the switcher and the track of the tabs from 52; the inspector's first
  row on the track's band, 52 to 80; the hairline under the tabs at 88;
  the chat from 88 with a tab row, else from 52.
- The pinned tab's icon stands under the title's first letter, and the
  tiles of the rail centre on the middle window button.
- The window's corner is 16 (measured), the rail's 18.

### The toolbar

- `.unified`, with no subtitle anywhere. Its background stays as the
  system draws it: the rail's glass runs under the window buttons all
  the same, and a hidden background drops the scroll edge effect, so a
  scrolled chat would show through the title (spike 3).
- The title names the place: the workspace's name at its main agent
  ("Work"), the project's name in a project ("Shop"), whichever of its
  agents is open, and "Other" at "Other". It is plain text, with no
  chevron, until the settings page (#37, #115). It is also the
  `navigationTitle`, so the Window menu names the place.
- The title stands where macOS puts it, beside the rail; the app does
  not move it. On a task page, ‹ stands before it.
- The trailing item shows and hides the inspector, as the system draws
  it, above the inspector when it is shown. Topics (#105) adds New Topic
  (`square.and.pencil`) before it, at the trailing edge of the chat
  column; M1 has none.
- The window is at least about 700 wide: 680 before, and the rail is 22
  wider.

### The rail

- A floating glass column (`.glassEffect(.regular)`), 82 wide, 8 from
  the leading, top and bottom edges of the window, out of the top safe
  area (`ignoresSafeArea`). It holds the window buttons at its top,
  11 from its edges, as the sidebar of macOS 27 does: 82 is the
  narrowest rail that holds them with even margins. Its radius is 18,
  so its corner curve is centred on the close button. The tiles on it
  have no glass of their own, and there is no `GlassEffectContainer`.
- From the top, under the window buttons: the switcher at 52, a
  hairline, the main agent of the workspace, a hairline, a tile for each project, a gap, and the
  runners button. A hairline is 24×1 in the separator colour. "+" comes
  with #112.
- **The switcher** is 40×40, radius 10, in the workspace's colour. On
  it stand the workspace's glyph, or else the first letter of its name,
  17 semibold, and an 8 pt chevron down. Both are in the on-colour of
  the workspace's colour.
  - A click opens a pull-down under it: the workspaces, with a check on
    the open one, the count of each as the row's badge when above 0, and
    their ⌃⌘1–9; "Other" while it exists; a separator; New Workspace…
    ⇧⌘N.
  - The switcher carries no count and no mark of another workspace:
    nothing of another workspace shows at rest (the owner, 2026-12-05).
    The Dock badge and the tray give the total, and the menu, once
    opened, says where (my call).
  - No label under it. Its help tag and its accessibility label are
    "Workspace: Work".
- **A tile** is a row 48 tall with a plate of 40×40 in the quaternary
  fill. The main agent's plate is a circle; a project's is a square of
  radius 10. On the plate is the agent's flame at 32. In initials mode,
  a project's plate shows the initials of its main agent instead, 14
  semibold.
  - In initials mode the plate is the agent's colour at 16% over the
    plate in light mode and 30% in dark. The letters are that colour
    mixed with 45% black in light mode and 45% white in dark.
  - The main agent of the workspace keeps its flame in both modes: its
    initials would repeat the switcher's letter. Its flame is in the
    workspace's colour (*The look of each agent*), so the switcher and
    the main agent read as one place.
- **The open tile** has a pill at the leading edge of the rail: 4×24,
  rounded on its trailing side, in the primary colour. Nothing else
  marks it. On hover, a closed tile shows the pill 8 tall.
- **The count** is a badge on the top-trailing corner of the plate: 16
  tall, at least 16 wide, in the accent colour, with white digits, 10
  bold. It shows only above 0, and not on the open project's tile,
  because the tabs beside it show the same counts. The tile of the
  workspace's main agent has no tabs, so it shows its count also when
  it is open.
- **The runners button** at the foot is icon-only, 28×28:
  `desktopcomputer` in the secondary colour.
  - Its help tag and its accessibility label say the state: "1 Mac
    online".
  - A dot shows on it only when no runner is online (red) or the core is
    not linked (grey).
  - The count under the icon goes. The popover stays as built.
- **Help tags** name the place and its key: "Work, the main agent ·
  ⌘1", "Shop · ⌘2". The accessibility label adds the count: "Shop, 4
  wait for you".

### The tabs

The tabs stand in a row under the toolbar, as Safari's separate tab bar
does, and look as the window tabs of macOS 27: the owner wants them
native. A test app with four window tabs on this Mac gave the measures
(2026-12-07; its screenshot is a board of the canvas).

- In a project with two agents or more, the row holds them as tabs: the
  main agent first, then the others in the order of the welcome.
- With one agent there is no row, as macOS shows no tab bar for a
  window with one tab: the chat column starts under the toolbar. So in
  M1, where a project has one agent, no tab row shows.
- **The row** stands over the chat column only, from the rail to the
  inspector: macOS puts its tab bar over the content column and leaves
  the inspector its full height (measured). It is 36 tall, with a
  hairline in the separator colour at its foot.
- **The track:** one capsule 28 tall, as wide as the chat column (98
  to 872), whose width follows the window. Its fill is the system's (#EDEDED on a white
  window, about 7% black), with a 0.5 pt edge.
- **The main agent's tab** is first and pinned, as Safari's pinned tabs:
  28 wide, with its icon alone, the flame at 18 or its initials at 11
  semibold. The title over it names the project, so it labels the tab.
  Its help tag is "Shop, the main agent of the project". Its count badge
  stands on its top-trailing corner, inside the row.
- **The other tabs** share the rest of the track equally, at least 112
  each; past that, #108 makes them scroll. The name is centred, 13
  regular. With flames, the flame at 18 stands before the name. With
  initials, the name stands alone: a monogram beside its own name would
  repeat it. The count badge, as on the rail, stands 6 after the name,
  in the centred group, so it stays by its name at any width.
- **The open tab** is a white capsule, 24 tall, 2 inside the track, with
  a faint shadow, and its name in the primary colour. It is no glass:
  the system's tab bar has none.
- **The closed tabs** are clear, with their names in the secondary
  colour at 4.5:1 or more on the track (#636366 on #EDEDED is 5.1:1;
  the system's own bar is lighter, but these tabs are the app's). A
  separator 15 tall stands between two closed tabs, and none beside the
  open one. On hover, a closed tab shows a fill of about 5% in the shape
  of the open tab.
- The builder takes the colours from the system's own controls where
  it can (the track and the open tab are those of a segmented control),
  not from these numbers, and keeps the contrast above.
- There is no "+" in M1 (#108).

### The centre

- Until #15, an agent's centre is its character at 112, with one state
  line under it in the secondary colour: the caption and the line of
  its state, in the words of `WorkspaceAgent` today, as "1 question ·
  Run the migration tonight?", "Working · Running the tests", "Free".
  No new state words. The name stays in the title or the tab only (my
  call: the owner's centre named it, but the rule against repeats came
  later the same day).
- The page of a task shows its title as a heading, then its state,
  harness and model, its time (the running time, or the length of an
  ended session, as the row of a session shows it today) and its last
  step, as label rows. ‹ in the
  toolbar and ⌘[ go back. #15 fills it.
- A workspace with no project shows its main agent in the same way. "New
  Project…" comes with #112.
- At "Other", the centre is the tray glyph at 64 in the tertiary
  colour, with the line "Tasks of no workspace" under it. Its tasks are
  in the panel.

### The inspector

- A system `.inspector`: 260 wide by default (220 to 360), flush with
  the window, at full height beside the rail and the tab row, with its
  toggle above it, as macOS puts an inspector beside its own window
  tabs (measured). Its first row stands on the track's band. So the
  inspector is attached outside the content that holds the tab row:
  outside the navigation container, it takes the full height (WWDC23,
  session 10161).
- The toggle is an item of the inspector's own toolbar, after a
  flexible space, so it stays at the right edge while the inspector
  hides. An item of the outer view stands above the inspector while it
  shows and above the chat column while it hides, and after such a move
  macOS 27 draws the toolbar of the active window as an opaque bar over
  the rail. An item of the chat column, as New Topic, stays in the chat
  column's part and draws no bar (measured on 2026-12-08).
- Its rows:
  - Chat, on top, lit while the agent's centre shows.
  - The section Tasks: the agent's sessions, newest first. Each row
    holds two lines: the title, and under it the state words of
    `stateWords` at 11 in the secondary colour, so a long title is not
    cut for them. "Waiting for you" is in the accent colour, which marks
    the person's move.
  - A click on a task opens its page in the tab, and the row stays lit.
- A row has no tail that repeats another row. Settings, Topics and
  Screens come in M2 (#115, #105, #109).
- With no sessions, the section Tasks and its heading do not show. At
  "Other", which has no agent, there is no Chat row.
- The inspector is shown at the first start; the system keeps it shown
  or hidden after that.

### Before the first welcome

As today: the loading and connection states of the window, and the
runners button on the rail. No switcher, tile or tab shows before the
welcome gives them.

## State and movement

### Places

- The window shows one workspace. In it, the place is its main agent or
  one of its projects. In a project, the open tab is one of its agents.
  So the open agent is the main agent of the workspace, or an agent of
  the open project.
- Each agent has its own page stack: empty for the agent itself, or
  one task page. The stack of each agent lives while the app runs: a
  switch to another agent and back shows the same page.
- The window keeps the open workspace and the last place of each
  workspace in `UserDefaults`, as it keeps the current workspace now:
  they are state of this Mac (#77). The last tab of each project and
  the page stacks live while the app runs, and are not kept across
  launches: in M1 a project has one tab.
- A switch to a workspace opens its last place, else its main agent. A
  place or a tab that no longer exists falls back to the main agent of
  the workspace, or of the project.
- A second click on the open tab, or on the open tile, empties its
  stack: back to the agent.

### Movement and the menu bar

- A Go menu, as Finder's, holds the movement (my call; the builder
  check found that one list would name "Work" twice):
  - Back (⌘[) pops the page stack of the open agent. It is dimmed when
    the stack is empty.
  - Main Agent (⌘1), then each project by its name (⌘2–9).
  - Workspace ›, a submenu as the switcher's menu: each workspace
    (⌃⌘1–9) with a check on the open one, and "Other" while it exists.
- View: Show Inspector and Hide Inspector, from the system's
  `InspectorCommands`. Settings and Topics get View commands too when
  they come (#115, #105), so the person reaches them with the inspector
  hidden (the second review). In M1, Chat is the agent itself: its tab,
  its tile and ⌘[ reach it.
- File: New Workspace… (⇧⌘N), as built. New Project… and New Agent come
  with #112 and #108.

### The tray and a notification

They select a session, as now (`SessionStore.show`). The window then
follows it: its workspace, the place and the tab of its agent, and its
task page on top of that agent's stack. A session with no agent, or
with an agent that the welcome does not hold, goes to the main agent of
its workspace. A session with no workspace, or one that the welcome
does not hold, goes to "Other".

### "Other"

Sessions of no workspace that the welcome holds, as a dispatch from the
command line, keep a place, as now. "Other" is the last item of the
switcher's menu, shown only while such a session exists. It has no
main agent and no projects: the rail holds only the switcher, with the
tray glyph, and the runners button; the centre says "Tasks of no
workspace"; the Tasks of the panel list them.

### Counts

- A count is the open questions of the sessions that wait, as now
  (`countOpenQuestions`), and shows only when it is above 0.
- A tab counts its agent's sessions. A project tile counts the sessions
  of all agents of the project. The tile of the workspace's main agent
  counts its own sessions only.
- The Dock badge and the tray stay as they are.
- A session can wait with no open question: its turn ended. With
  flames, the agent's waiting pose shows it. In initials mode, which has
  no pose, the badge's place shows an 8 pt dot in the accent colour
  instead, on the tile and on the tab (my call, from Codex's reading).
  Its accessibility label is "Shop, waits for you". Working, failed and
  off show nothing in initials mode: that is part of what the walk
  judges.

### The state of an agent

`WorkspaceAgent.of` becomes the state of one agent, from that agent's
sessions, with the same rules (PDR 0023): no link, off; a session
waits, waiting; a session starts or works, working; no runner online,
off; the session that ended last failed or was lost, failed; else idle.
The sessions of an agent are those whose `agent` is its id; the main
agent of a workspace also takes the sessions of the workspace with no
agent or an unknown one. A project tile shows the state of all
sessions of the project, with the look of its main agent.

A welcome from an older core can lack the main agents (`Workspace.agent`
and `Project.agents` are optional; `CoreLinkTests` reads such a
welcome). The app then takes for each place a main agent with the id
and the name of the place, as the core makes them (#119), so every rule
above holds.

A session that ends `done` while the app runs nudges its agent once:
its tab, and the tile of its project (or of the main agent) on the
rail, if they show.

### The look of each agent

ADR 0007 gives each agent a slot, and a theme maps the slot to a pair
of detail and colour.

- **Slot 0** is the main agent of a workspace. Its detail is the
  detail of the theme's first pair of `order` (the crown). Its colour
  is the workspace's own, from `WorkspaceLook`, not from the theme: so
  the switcher and the main agent are one colour (the review: an indigo
  switcher over a violet crown read as two things), and a theme whose
  palette lacks the colour changes nothing. Its eyes take the on-colour
  of the theme's palette entry of the same key, as every flame does,
  and `WorkspaceLook.onColor` only when the theme lacks the key.
- **Slots 1 and up** are the agents of the workspace's projects, in the
  order of the welcome: the projects in their order, the agents of each
  in their order. Slot n is the n-th of them. The core sends projects
  in the order they were made and deletes none, and no M1 command adds
  an agent, so the order is the order of making, as ADR 0007 says, and
  it does not change. The app keeps no map of slots (the second reader:
  a map per Mac would give a second Mac another order). #108, which
  adds agents, makes the slot a field of `Agent` from the core.
- `ThemeManifest.pair(slot)` maps slot n, for n from 1 while `order`
  has an entry n, to that entry, and each later slot to a pair of a
  fixed sequence, the same for every workspace. The sequence:
  - never uses the detail of slot 0 (the crown);
  - differs in both detail and colour from the slot before;
  - repeats no pair before it has used each pair without the crown, as
    ADR 0007 has it: in the built-in theme, slots 1 to 45 are the 45
    pairs, and slot 46 is the first repeat.

  The builder picks the sequence. Stepping the detail and the colour at
  once meets every pair only when their counts have no common factor,
  as 5 and 9 in the built-in theme; for other counts the colour shifts
  by one after each full round. With one detail or one colour, the rule
  of the slot before gives way. The tests hold the rules on the
  built-in theme and on a made-up theme of 4 details and 8 colours.
- The person's own pick of a pair (ADR 0007) is not built in M1. When
  it comes, the core keeps it with the agent; the colour of slot 0
  follows the workspace's colour.
- So the flame's eyes stay white on orange, green and teal, as the
  theme draws them, while the switcher's glyph turns dark there: the
  eyes are the theme's design, and the glyph is text (my call; the walk
  judges it).

### Agent icons: the setting

A `Settings` scene, Magos › Settings… (⌘,), with one pane, General:
"Agent icons:" as a radio group, Characters or Initials. The choice is
kept with `@AppStorage`. Characters is the default.

The setting changes the icons of the projects and of the tabs only: in
initials mode they draw no Rive view. The tile of the workspace's main
agent and the centre keep the character in both modes (my call: the
owner asked about the icons of projects, and the centre is no icon).

The initials of an agent: the first letters of its first two words, or
the first two letters of a one-word name, in capitals ("Shop" → "SH",
"Clinic CRM" → "CC").

## Code

### Where it goes

Moves that change no behaviour come first, each its own commit:
`ThemeManifest` out of `Characters/CharacterTheme.swift` into
`Characters/ThemeManifest.swift`; the row of a session out of
`Sessions/SessionList.swift` into `Sessions/SessionRow.swift`; the
in-memory `UserDefaults` of `WorkspaceStoreTests` into a helper that
the new tests share.

- `Window/MainView.swift`: the frame only: the rail with the window
  buttons, the content of the open agent under its tab row, the
  inspector, the toolbar, the sheets. The list of
  sessions leaves the window.
- `Window/WindowPlaces.swift` (new): the places of the window, an
  `@Observable` model with no shared instance, so that #108 can give
  each window its own. It owns what `WorkspaceStore` owns of the place
  today, and those parts leave the store: `current` and its key in
  `UserDefaults`, `follow`, `choose`, and `enum Place`. It adds the last
  place of each workspace, the open tab of each project, the page stack
  of each agent, and back.
- `SessionStore.selected` becomes a one-time request: the tray and a
  notification set it, `WindowPlaces.follow` takes it and clears it.
  `SessionStore.choose` and the `onChange` that keeps the two stores in
  step go.
- `Workspaces/WorkspaceStore.swift`: the workspaces from the welcome,
  and the lookups of the data: the sessions of an agent and of a
  project, the agent and the project of a session, and the counts.
- `Window/AgentTabs.swift` (new): the tab row, a bar over the chat
  column.
- `Window/AgentPane.swift` (new): the centre of an agent: its character
  and state line, and the stand-in task page, with the fields that the
  row of a session shows today.
- `Window/AgentInspector.swift` (new): Chat and Tasks.
- `Sessions/SessionRow.swift`, after its move: the row of Tasks, with
  the title and the state words under it; its other fields and its
  timer go to the task page.
- `Workspaces/WorkspaceRail.swift`: rewritten: the switcher (from
  `WorkspaceTileFace`, given a size), the main agent, the project
  tiles, the runners button.
- `Characters/AgentStatus.swift`: `WorkspaceAgent.swift` renamed, with
  its words: the state of one agent from its sessions. Its tests become
  `AgentStatusTests`.
- `Characters/AgentFace.swift` (new): the face of an agent at a size,
  its flame or its initials, by the setting, with its count or its dot.
- `Characters/ThemeManifest.swift`: `pair(slot)` past `order`.
  `AgentCharacter` takes a pair, not `slot1`.
- `Settings/AppSettings.swift` (new): the `Settings` scene.
- `MagosApp.swift`: the Go menu, the `Settings` scene.
- Deleted: `Characters/AgentStrip.swift`, `Characters/AgentCard.swift`,
  `Sessions/SessionList.swift`.
- #95: `SessionStore`, `WorkspaceStore` and `Agents` become
  `@Observable`; `SessionStore.finished` stays a Combine subject, as a
  `let`; the views take them as plain properties or `@Bindable`. The
  nudge counter becomes one for each agent.
- `WorkspaceLook.onColor` gives `#1E2030` on orange, green and teal too:
  white on them is 2.5–2.7:1, under the 3:1 of a glyph (the consult).
- `Window/RunnersButton.swift`: icon-only, as *The rail* says.
- `Helper/CoreLink.swift`: in a debug build only (`#if DEBUG`), the
  folder of the core, and the path of its log, from `MAGOS_CORE_DATA`
  when it is set (*The walk*).
- Characters at rest cost nothing (ADR 0013), but each one follows the
  pointer, so each move of the pointer wakes all of them. Only the
  character of the centre follows the pointer; those of the rail and
  the tabs take `look: false` and move on their own hover, click and
  nudge (my call; the walk measures it).

### Spikes, first

One throwaway build before the plan's tasks, to settle four facts of
macOS 27:

1. Does an `.inspector` outside the content stand at full height, with
   its toggle above it, beside the rail and the tab row, as the review's
   probe measured for window tabs?
2. Does ⌘[ reach the back of a `NavigationStack(path:)` in the content,
   and does the back button stand before the title?
3. Does the glass rail run from the top of the window, 8 from its edges,
   with the window buttons inside it (*The toolbar*, *The rail*), and
   does the title then stand at 108 by itself? Does the rail stay in
   `safeAreaBar(edge: .leading)`, so the content starts at 98, or does
   it need the `ZStack` of today? The review's probe (a board of the
   canvas) shows the rail and the title in a plain window.
4. Does the tab row stand in `safeAreaBar(edge: .top)` over the chat
   column only, with the content scrolling under it, and its track
   following the window's width?
   It passes when, at the window's minimum width with the inspector
   shown, the pinned tab and two tabs of 112 stand in the row, and the
   track looks as the test app's tab bar does. More tabs are for #108,
   which makes them scroll.

They ran on 2026-12-07, and each one passed; the plan holds what they
measured. Each answer goes into the plan. A "no" on 1 makes the panel the app's
own trailing column, 260 wide, at full height, shown and hidden by the
same commands. A "no" on 2 adds the app's own ‹ button and Back
command. A "no" on 3 starts the rail under the toolbar, at 52, still 82
wide so that its tiles centre under the window buttons; the owner hears
of it before the plan. A "no" on 4 puts the row in a `VStack` above the
content, with its hairline.

### Tests

- `AgentStatus`: one waiting session lights only its own agent; a
  session with no agent, and one with an unknown agent, count for the
  main agent of the workspace.
- The counts of a tab, a project tile and the main agent tile.
- The look: slot 0 is the crown in the workspace's colour; slot n of
  the agents of the projects follows the welcome's order; `pair(slot)`
  takes `order` first, then never the crown, differs in detail and
  colour from the slot before, and repeats no pair before slot 46, on
  the built-in theme and on a made-up theme of 4 details and 8 colours.
- `WindowPlaces`: the open workspace and the last place of a workspace
  survive a new instance on the same `UserDefaults`; a missing place
  falls back; `follow` opens the workspace, the place, the tab and the
  task page of a session, and "Other" for a session of no workspace,
  and clears the request; back pops the stack.
- A welcome with no main agents gets them from its places.
- The initials of a name.

### The walk

The live core holds no project and no session until #112 and #15, and
it gets no fixtures: a workspace cannot be deleted. So the walk runs the
unbundled debug build, which registers no helper, against a scratch
core: `magos serve --data <scratch folder>`. The app finds the core's
folder in the environment variable `MAGOS_CORE_DATA` when it is set, a
hook for walks and tests, as `MAGOS_TEST_STOP` is for the core (my
call). A script outside the repository fills the scratch core with two workspaces,
one with no project and one with two projects, four sessions: one with
a waiting question, one whose turn ended with no question, one working,
and one old session with no agent. If the store
takes them, one project gets three agents, to see the tab row. The
walk: the grid of *The grid*, the
counts on the right agent and project, the tray to the exact session, a
switch of workspaces and back to the same tab and page, no name of the
other workspace at rest, both kinds of icons, the inspector shown and
hidden, ⌘1–9, ⌃⌘1–9 and ⌘[. The walk also reads the app's CPU at rest
and while the pointer moves over the window, with all the fixture's
characters on screen, against the 0% at rest of ADR 0013.

## Documents that change

- PDR 0026: ⌘1–9 and ⌃⌘1–9 and the Go menu; the tabs in a row under
  the toolbar, the main agent's tab pinned with its icon alone, no ★ and
  no line under the name; the rail with the window buttons; the look of
  the window and the setting of the icons; M1 has no "+" after the
  tabs.
- PDR 0023: the state of an agent from its own sessions; the main agent
  in the workspace's colour, not crown and violet; the sequence past
  `order`; the initials as a setting.
- PDR 0024 and PDR 0007: no more "Development".
- ADR 0007: slot 0 in the workspace's colour; the slots in the order of
  the welcome, with no map in the app; the sequence past `order` and
  its rule for counts with a common factor; "Development slot 1" goes;
  its text on where the characters show today.
- ADR 0013: where the characters play: the rail (32), the tabs (18)
  and the centre (112, until #15); no flame row and no
  card; the source of each one's state; which ones follow the pointer;
  the name of the renamed test.
- `docs/ARCHITECTURE.md`: the bird's-eye view and the codemap of
  `apps/mac`.
- `apps/mac/AGENTS.md`: the walk of a move of the Rive pin (the
  toolbar and the card are gone), its example of a subview in its file
  (`SessionRow` leaves `SessionList.swift`), and `MAGOS_CORE_DATA`.
- `README.md`: its text on the window.

## Left to the builder

- The names of the new types, if the code reads better with others.
- How the page stack of an agent is typed, as long as #15 can push its
  task page into it.
- The width of the inspector within the consult's 220–360 pt.
