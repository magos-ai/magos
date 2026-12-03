# The window frame: a workspace rail, the agents in the toolbar and the runners menu (#81)

- Date: 2026-12-03
- Issue: #81 Build the window frame: a workspace rail, the agents in
  the toolbar and the runners menu
- Status: approved

## The start of the feature

**Problem:** In Magos.app the person cannot switch workspaces or
agents, or see how many runners are online: the window is one list of
sessions, so the thread of #15 and the projects of #37 have no place in
it.

**Touches:**

- `apps/mac/Sources/Magos/MagosApp.swift:12`: the main window.
- `apps/mac/Sources/Magos/Sessions/MainView.swift:7`: the content of
  the window today: the lines of the helper, the line of the
  connection, and one list of every session.
- `apps/mac/Sources/Magos/Sessions/SessionStore.swift:9`: the overview
  that the views read; the two counts of waiting at `:66` and `:71`.
- `apps/mac/Sources/Magos/Helper/CoreLink.swift:115`: the welcome. It
  carries `workspaces` since #79, and the app does not read them. The
  app sends no command to the core.
- `packages/protocol/schema.json:12`: `Welcome`, with no list of the
  Servos that are connected.
- `packages/protocol/schema.json:52`: `Session`, with no workspace.
  `Dispatched` carries the workspace (`schema.json:41`), and the fold
  drops it (`apps/magos/internal/protocol/fold.go:21-33`,
  `packages/protocol/Sources/MagosProtocol/Fold.swift:8-15`).
- `packages/protocol/schema.json:54`: `Workspace`, with an id, a name,
  the grants and the projects: no colour and no glyph.
- `apps/magos/internal/core/clients.go:43`: the welcome of a client.
- `apps/magos/internal/core/workspaces.go:22`: the commands that keep
  workspaces; `store_workspaces.go:47` and `:98` write and read them.
- `themes/flame/manifest.json`: the palette, and slot 1, Development,
  as the pair `one`, `blue` (ADR 0007).

## The product report

The full depth: two readers, Fable and Codex, each with a web search,
merged in the main session on 2026-12-03.

**Verdict:** do it another way

**Why:**

- The frame is worth building now: without it, #15 and #37 are built
  in the old window and moved later.
- The rail has its data: `Welcome.workspaces` and `addWorkspace` exist.
- The row of agents has no data: the core has no agent, and what an
  agent is waits for #39 in M4. The Constructor, which makes an agent,
  is M6 (PDR 0017).
- The runners menu has no data: `ServoConnected` carries only the
  sessions of a Servo, and the overview carries no Servo. With no
  session, the app cannot tell at connect whether a runner is online.
  The Servo runs only the test script (`apps/magos/internal/servo/servo.go:2`);
  harnesses, versions and a sign-in come with #10 and #11.
- On this Mac on 2026-12-03 the core has 0 workspaces and 0 sessions,
  and the app sends no command.

**Options:**

1. (recommended) The frame in its M1 form: the rail from the core's
   workspaces, one still Development flame for each workspace, the
   sessions of the workspace as the content until #15, the runners
   online at the foot, and two narrow fields in the core.
2. The frame as #81 first wrote it: an agent in the core, and a Servo
   that reports its computer, harnesses, versions and sign-in. About
   three changes the size of #79 in Go, and #39 and #71 decided early.
3. Defer the frame until #15 and #37 are drawn.

**Rests on:** layout C holds with one workspace, one agent and one
runner, and the toolbar can hold a custom row whose item grows under
the pointer. Cheapest test: the throwaway window of the plan's first
task.

**Touches decisions:** PDR 0007: holds with one fixed agent in the app.
PDR 0017: holds when the app makes the first workspace itself. PDR
0023: "the flame flickers" becomes false under the rule of motion; #19
carries that change. ADR 0008: a new field of `Session` is optional.
ADR 0009: the app reads the list of the welcome, and adds a workspace
from its own result.

**Readers disagree:** Codex adds the Servos that are connected to the
welcome, so that the app can tell an idle runner from none. Fable keeps
Go as it is and shows only what the app knows: its helper and its link
to the core. The main session took Codex's side: the menu exists to
answer "how many runners are online".

**Sources:** Apple HIG, Toolbars and Sidebars; WWDC25 session 323
(`sharedBackgroundVisibility`); TidBITS on the Slack workspace sidebar
(2023-09-21); the Paseo changelog (0.17.1, 0.19.0).

## The owner's decisions

On 2026-12-03 the owner decided:

- The layout of the window is layout C, with the Dock row of flames.
  The look is the approved mockup, and the numbers of this spec come
  from it.
- The frame is built in its M1 form (option 1). The rows of harnesses,
  versions and sign-in wait for #10 and #11: #82.
- A workspace keeps its colour and its glyph in the core, beside its
  name.
- A flame moves only on a trigger, and at rest stands still (#19).

## Intent

The owner opens Magos.app and sees the workspaces on the left, the
agent of the current workspace in the toolbar, and at the foot of the
rail whether the runner of this Mac is online. One click switches the
workspace. The content of the window is free for the thread of #15 and
the projects of #37.

## Goals

- The rail shows each workspace of the core as a tile with its colour,
  its glyph and the count of its open questions, and "+" makes a new
  one with a name, a colour and a glyph.
- With no workspace, the app makes "Personal" itself.
- The toolbar shows the name of the current workspace and its agent,
  Development, as a still flame with the mark of its state and a hover
  card.
- The content shows the sessions of the current workspace.
- The foot of the rail shows how many runners are online, and its
  popover holds the lines of the helper and of the link to the core.

## Non-goals

- An agent in the core, "+" for an agent, the main agent (M4, #39).
- The Constructor and its first-run chat (M6, PDR 0017).
- The motion of the flames, the Rive runtime and the theme (#19).
- The rows of harnesses, versions and sign-in in the runners menu
  (#82), and the name of a computer (#71).
- The thread, "New thread", and the projects and connectors (#15, #37).
- A rename, a reorder, an archive or a delete of a workspace (#52).
- A live update of the list of workspaces (ADR 0009, with #26).

## Anti-goals

- A flame that moves at rest. The rule of #19 holds from the first
  build.
- A session of one workspace in the content of another: nothing crosses
  between workspaces (PDR 0003).
- A session that the window cannot reach any more.
- Dimmed controls: a control that does nothing in M1 is not drawn.

## Constraints

- Go changes stay small: two fields of the welcome and of `Session`,
  two columns of `workspaces`.
- The protocol stays v1: each new field is optional (ADR 0003, 0008).
- The app is in English today, and stays so.
- macOS 27, SwiftUI, no new dependency.
- The layout of Swift code in `apps/mac/AGENTS.md`.

## Approaches

1. **(chosen) The native toolbar.** The window keeps its toolbar. The
   toolbar holds the name of the workspace and the row of flames as a
   custom item. The rail is a SwiftUI panel under the toolbar, on the
   left, and the content is on the right. The glass of macOS 27, the
   drag of the window and full screen come from the system. Risk: the
   toolbar may clip a flame that grows, or put a glass platter behind
   the row. The plan starts with a throwaway window that checks this.
2. **An own top bar.** The window hides its title bar, and SwiftUI
   draws the bar; the traffic lights stay over it. The mockup to the
   pixel, but the drag, full screen and the glass are our code. The
   fallback when the check of approach 1 fails.
3. **`NavigationSplitView` with the rail as its sidebar.** Native, but
   the sidebar goes up to the top of the window, and the traffic lights
   sit on it. The mockup forbids that. Dropped.

The flame is a SwiftUI shape, drawn from the outline of the theme's
`one` flame. Rive comes with #19 and replaces it.

## The design

### The protocol

- `Welcome` gets `servos: [uuid]?`: the Servos that are connected to the
  core now. The core sends it with `overview` (ADR 0008), and sends no
  list without it. A core with none sends `[]`.
- `Session` gets `workspace: uuid?`: the workspace of its dispatch.
  Both folds set it from `Dispatched.workspace`. A dispatch with no
  workspace gives a session with none.
- `Workspace` gets `color: string?` and `glyph: string?`. `AddWorkspace`
  gets the same two fields.
- `samples.jsonl` and the case files get the new fields. The hand cases
  get a dispatch with a workspace and one without.

### The core

- `helloClient` puts the keys of `c.servos` into the welcome, in the
  order of their ids, under `c.mu`, with the overview.
- Migration `0003`: `ALTER TABLE workspaces ADD COLUMN color TEXT` and
  `ADD COLUMN glyph TEXT`. An old row gets NULL.
- `addWorkspace` trims each of the two and refuses one longer than 32
  characters, as `cleanText` does. An empty one is stored as NULL. The
  core keeps no list of the keys: a client shows a key that it does
  not know as its default.

### The app: data

- A new store of the workspaces holds the list of the last welcome, the
  current workspace and the add of a workspace. The current workspace
  is UI state: the app keeps its id in `UserDefaults`, and takes the
  first workspace when the id is not in the list.
- A place that the person picks (the rail, the View menu, a session
  from the tray or a notification, a click or an arrow key in the list
  of sessions) beats an add that waits to select its workspace, also
  while the window is closed: the window stays where the person chose,
  and the workspace of the add is still made.
- `SessionStore` keeps the set of the Servos online: the welcome sets
  it, an entry with `ServoConnected` adds its Servo, and one with
  `ServoLost` takes it away.
- `CoreLink` sends a command and gives its `CommandResult` to the
  caller. A command with no result when the connection ends is sent
  again, with the same id, after the next connect (ADR 0003).
- A sheet's add of a workspace: on `done` or `alreadyDone`, the store
  appends the workspace with the trimmed name and the two keys, unless
  the list already holds its id, and selects it. On `refused`, the
  sheet shows the reason. The sheet keeps its spinner until the result
  comes, also across a new connect. The next welcome gives the stored
  form (ADR 0009).
- **An older core.** A welcome with an overview but with no
  `workspaces` or no `servos` comes from a core older than the app: the
  app does as it does today for a welcome with no overview
  (`CoreLink.swift:115`). It never reads a missing list as an empty
  one, so it never makes "Personal" or shows "None online" from it.
- **The first run.** When a welcome gives `workspaces: []` and no add
  waits for its result, the app sends one `addWorkspace` with the name
  "Personal", the colour `green` and the glyph `sparkle`, and the same
  fixed id in each copy of the app, so two apps on one empty core make
  one "Personal". The app checks the same again when an add ends. While
  the list is empty and an add waits, the content shows a spinner with
  "Making “Personal”…", or "Making the workspace…" for an add of the
  sheet, in 13 secondary. A later welcome with `[]` sends nothing new
  while that add waits: the add is sent again with its id instead.
  When it is refused, the rail shows only "+", the content "No
  workspaces yet.", and the app does not send it again.
- **Cancel.** "Cancel" in the sheet always closes it, also while the
  spinner shows. The add stays with the store: on its result the
  workspace is appended, and not selected. With no link to the core,
  the rail does not show "+".
- **A session opened from outside.** When the tray or a notification
  opens a session (`store.show`), the window switches to the workspace
  of that session, or to "Other", and selects it.
- **A session outside the list.** The rail shows one more tile,
  "Other", grey, with the glyph `tray`, last among the tiles, only
  while a session exists with no workspace, or with a workspace that
  the list does not hold (one made after the last welcome). Its content
  lists those sessions. Its toolbar row is empty.
- **The agent of a workspace.** Each workspace has one agent,
  Development. The app makes it from the sessions of the workspace and
  keeps nothing of it. Its state is the first of these that holds:
  1. `off`, when the app has no link to the core: the caption is "No
     link to the core". The window keeps the last state it got, and
     nothing in it is current.
  2. `waiting`, when a session of the workspace waits. The caption
     counts the open questions of all its waiting sessions, as the tile
     and the Dock badge: "1 question" or "N questions", and the line is
     the text of the first question of the newest waiting session that
     has one. With none, as after `turnEnded`, the caption is "Your
     turn", and the line is the last step of the newest waiting
     session, or its title.
  3. `working`, when a session starts or works: the caption is
     "Working", and the line is the last step of the newest such
     session, or its title.
  4. `off`, when no runner is online: the caption is "Runner offline".
  5. `idle` in all other cases: the caption is "Free", and the line is
     the title of the newest session and when it ended, or "No sessions
     yet".
- The count of a tile is the count of the open questions of the
  waiting sessions of the workspace, as the Dock badge counts them.

### The app: the window

The numbers are points, from the approved mockup. The mockup is not in
the repository; these numbers are its reference here, and the owner
compares the build with the mockup at the walk of the review.

- **The toolbar**, 52 high. After the traffic lights, from the left
  with a gap of 10: the name of the current workspace, 15 semibold, and
  the row of flames. The row is not centred. The window has no title
  text of its own.
- **The row of flames.** One button for each agent: 46 high, a flame
  of 36, no name. Under the pointer the flame grows to 1.2 and lifts 3.
  The open agent has a dot of 5 under it, in the primary label colour
  at 75 % opacity. In M1 the row holds one flame, always open. No glass
  platter behind the row.
- **The flame** is still: the `one` outline of
  `docs/superpowers/specs/2026-11-28-agent-characters-mockup.html`, in
  the colour of slot 1 of the theme (`blue`, #3D7BF0), with its two
  eyes in the `on` colour. The pose shows the state, from the still
  poses of that mockup: `working`, eyes at 72 % height; `waiting`, an
  amber dot (#F2A93B, the theme's) and a ring; `off`, a grey body (#A3A8B4) and closed eyes;
  `idle`, open eyes. Under Reduce Motion nothing changes: it has no
  motion.
- **The hover card.** It opens 6 under a flame, centred on it but at
  least 8 from the left edge of the window, 0.3 s after the pointer
  comes, and at keyboard focus. The window draws it over its content,
  and it takes no click. Width 200 to 300, padding 10
  14 11, corner radius 14, the window background, a shadow. First line:
  a flame of 18 and "Development", with a gap of 7; then the caption,
  13 secondary (blue while `waiting`); then the line of the agent;
  then when the last session ended, which moves on each second while
  the card is open.
- **The rail.** A floating panel, 68 wide, 8 from the left, top and
  bottom edges of the area under the toolbar, corner radius 14, with
  the glass of a macOS 27 sidebar. The content spans the window under
  the rail, so the edge of the toolbar is one line over the list and
  over the empty state; what it shows starts 84 from the left edge of
  the window. From the top: the tiles, then "+", then, at the
  foot, the runners button. Each place on the rail is 68 wide and 48
  high.
- **A tile.** 38 square, corner radius 11 (13 when current), the
  colour of the workspace, the glyph of 20 as an outline in the `on`
  colour of that colour in the theme: white, and #1E2030 on `amber`.
  It grows to 1.06 under the pointer. The current one has an indicator
  on the left edge of the rail: 4 wide, 26 high, the primary label
  colour, corners of 3 on its right side; under the pointer a tile
  that is not current shows it 10 high. The count is a badge at the top
  right: 16 high, at least 16 wide, 10 bold white on the accent colour,
  with no ring (under the glass a cut-out shows a dark halo, and a ring
  of a colour shows where a selected row passes under the rail); no
  badge at 0. Its
  tooltip: the name, "N wait for your answer" when N > 0, and its key,
  ⌘1 to ⌘9.
- **"+"**: a tile with a plus, on 5.5 % black (9 % under the pointer);
  its tooltip "New Workspace ⇧⌘N".
- **The runners button.** An icon of a computer of 20, with a dot of 8
  at its top right: green with 1 runner online or more, red with none,
  grey while the app has no link to the core. Under it, the number
  online, 11 semibold, with tabular figures; with no link, no number,
  and its place stays. Its popover opens to the
  right of the rail, with its arrow to the button: 340 wide, padding 14,
  corner radius 12. Its header: "Runners", 13 semibold, and on the
  right its line, 12 secondary ("1 online", "None online", "No link to
  the core"). Under a separator: the lines of the helper, and "Open
  Login Items" while macOS waits for the person's approval; then the
  line of the connection (`store.connection`).
- **The content.** The list of the sessions of the current workspace,
  the newest first, with the rows of today (`SessionRow`). With no
  session, in the centre with a gap of 8: the flame at 112,
  "Development" in 20 semibold, the caption in 13 secondary, and "No
  sessions in “<workspace>” yet." in 13 tertiary, at most 440 wide.
- **The bar over the content.** After the first welcome, while macOS
  waits for the approval of the helper, a bar over the content says so,
  with "Open Login Items".
  While the app has no link to the core after a welcome, the bar shows
  the line of the connection (`store.connection`): the version
  mismatch, the closed connections and the path of the log stay
  visible, as `MainView` shows them today.
- **Before the first welcome.** The rail shows no tile, the row no
  flame, and the content a spinner with the line of the connection and
  the lines of the helper, with "Open Login Items" while macOS waits
  for its approval.
- **The sheet "New Workspace".** 440 wide, padding 20, corner radius
  18, a gap of 14 between its parts:
  - a preview: the tile and the name, 15 semibold ("New Workspace"
    while the name is empty);
  - "Name", a field 30 high (placeholder "For example, Family and
    Home");
  - "Colour": eight round swatches of 22, a gap of 9; the chosen one
    has a ring;
  - "Glyph": six buttons of 34, corner radius 9, a gap of 6; the chosen
    one is the primary label colour with the glyph in the background
    colour;
  - "Cancel", and "Create", off while the name is empty.
  It starts with `red` and `heart`. While the core answers, a spinner
  takes a place that is kept for it, and "Create" keeps its width.
- **The colours** (the keys of the theme's palette): `red` #EF4560,
  `orange` #FF7A2F, `amber` #F5A623, `green` #2FB45A, `teal` #14B8A6,
  `indigo` #5B5FE8, `violet` #8A5CF5, `pink` #F04FA0. An unknown key
  draws grey #C4C4CA.
- **The glyphs** (SF Symbols in outline, by key): `briefcase`,
  `house`, `sparkle`, `chart` (`chart.line.uptrend.xyaxis`), `heart`,
  `book`, and `tray` for "Other" only. An unknown key draws the first
  letter of the name.
- **Dark appearance.** The mockup draws only the light one. In dark,
  the panels, the cards, the popover and the sheet take the system's
  materials and label colours; the colours of the tiles and of the
  flame stay.
- **The menus.** File › "New Workspace…" ⇧⌘N, disabled while the app
  has no link to the core, when the rail hides "+". View › one item for
  each workspace, ⌘1 to ⌘9, in the order of the rail (Apple's HIG: each
  toolbar item has a command in the menu bar).
- **Accessibility.** Each tile, flame and button has a label: the name
  and the count, or the agent and its caption. The rail is a list of
  tabs for VoiceOver.

The tray, the notifications and the Dock badge show what they show
today; a click on a session in them switches the workspace of the
window.

### Files

- `apps/mac/Sources/Magos/`: the main view moves out of `Sessions/`
  into an area of the window; the rail, the sheet and the store of
  workspaces go to `Workspaces/`; the flame and the row of flames to an
  area of the characters; the runners button to the area of the
  window. The folder `Helper/` already has a type `Agents`, the state
  of the LaunchAgents: the new names do not reuse that word for
  another thing.
- `packages/protocol/schema.json` and the generated Go and Swift
  types; `Fold.swift`, `fold.go`; `samples.jsonl`, `cases/`.
- `apps/magos/internal/core/`: `clients.go`, `workspaces.go`,
  `store_workspaces.go`, `migrations/0003_workspace_look.sql`.

### Docs and records in the same pull request

- ADR 0008: the welcome gives the Servos online; `Session` gives its
  workspace.
- ADR 0009: a workspace has a colour and a glyph; the app reads the
  list, and adds a workspace from its own result.
- `docs/ARCHITECTURE.md`: the bird's-eye view (the app shows the
  workspaces on a rail, the agent in the toolbar and the runners
  online), and the codemap of `apps/mac`.
- PDR 0003, *Decision*: a workspace has a name, a colour and a glyph,
  which the person picks; with none, the app makes "Personal".
- PDR 0007, *Decision*: in M1 each workspace has one agent,
  Development, which the app shows; the core has no agent until #39.
- PDR 0017, *Got in the way*: the approved mockup's first run opens
  the Constructor; M1 makes "Personal" with no Constructor.
- PDR 0023, *Got in the way*: the flame of #81 is still, ahead of the
  rule of #19.
- #19: the frame draws a still SwiftUI flame, which the Rive view
  replaces.

## My calls, for the owner to check

- The current workspace is kept on this Mac, not in the core: it is UI
  state.
- The tile "Other" for the sessions with no workspace, or with one that
  the list does not hold, shown only while one exists.
- The keys of colours and glyphs, not hex values and symbol names: the
  iPhone app (#26) maps the same keys.
- A count of open questions on a tile, the same as the Dock badge.
- A session that waits with no open question, as after `turnEnded`:
  the flame shows `waiting` with "Your turn", and the tile shows no
  count.
- With no link to the core, the flame shows `off` with "No link to the
  core", and the bar over the content shows the line of the connection.
- The glyph on an `amber` tile is dark (#1E2030), as the theme's `on`
  colour says: the mockup draws it white, and white on amber has a
  contrast of about 2:1, under the 3:1 that Apple's HIG asks for.
- The dark appearance from the system's materials: the mockup draws
  only the light one.
- The bar over the content while the helper waits for approval.
- The order of the states of the agent: no link, waiting, working,
  runner offline, free.
- "Free" as the caption of `idle`, from the mockup's "Свободен".
- A command with no result is sent again after the next connect (ADR
  0003), not given to the person to send again. "Cancel" closes the
  sheet, and the add goes on.
- A click on a session in the tray or a notification switches the
  workspace of the window.

## Left to the builder

- The names of the Swift types, files and folders, inside the rules of
  `apps/mac/AGENTS.md`.
- The hover card as a popover or as an overlay, after the check of the
  first task.
- The width and height of the window at its minimum.

## How we know it works

- The first task: a throwaway window with the toolbar, a custom item
  that grows to 1.2 under the pointer, and the rail under it. It shows
  no clipping, no glass platter, a window that drags by the toolbar,
  and the traffic lights in the toolbar row. Else approach 2.
- Go: a test of the welcome with a Servo connected and with none; a
  test of `addWorkspace` with a colour and a glyph, a long one, and
  none; the migration on a database of #79.
- The case files: Go and Swift give the same overview, with the
  workspace of each session.
- `swift test`: the state of the agent from sessions, each of its five
  cases, and a session that waits with no question; the count of a
  tile; the sessions of "Other"; the set of Servos online from a
  welcome and entries; the first run sends one add for each welcome
  with `[]` while no add waits, and none for a welcome with no list; a
  session from the tray switches the workspace; the list of the
  commands that wait, and the result that ends each one (`CoreLink`
  writes them again after a new connect, and has no seam for a test
  without a socket); and `alreadyDone` appends an add once.
- By hand, with `make app`: on an empty core the rail shows
  "Personal"; a second workspace from the sheet; a scripted session in
  each, and each content shows only its own; a question gives the
  count, the amber dot and the hover card; the Servo stopped gives
  "None online" and a red dot; Reduce Motion changes nothing.
- `make check`.
