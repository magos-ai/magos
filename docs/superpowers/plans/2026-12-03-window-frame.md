# The window frame (#81) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give the window of Magos.app its frame: a workspace rail, the
agent of the workspace in the toolbar, the runners online at the foot of
the rail, and the sessions of the workspace as the content.

**Architecture:** The core gives three more facts through protocol v1
(the Servos online in the welcome, the workspace of each session, the
colour and glyph of a workspace). The app keeps the workspaces in a new
`WorkspaceStore`, sends commands through `CoreLink`, makes the agent of
a workspace from its sessions, and draws the frame in SwiftUI with the
native toolbar.

**Tech Stack:** Go (core, protocol generator, SQLite through
modernc.org/sqlite), Swift 6.4, SwiftUI on macOS 27, Swift Testing.

**Spec:** `docs/superpowers/specs/2026-12-03-window-frame-design.md`

## Global Constraints

- Protocol stays version 1; each new field is optional (`?` in
  `schema.json`).
- No new dependency in Go or Swift. No Rive.
- macOS 27, Swift 6.4, strict concurrency as `apps/mac/Package.swift`
  sets it.
- The app's copy is English.
- The layout of Swift code in `apps/mac/AGENTS.md`: folders by area, one
  main type a file with its name, subviews in the file of their view.
- Generated files come from `go -C apps/magos generate ./...` and are
  committed.
- The flame never moves: no animation on it, at rest or on hover, other
  than the grow of its button under the pointer.
- Colours by key: `red` #EF4560, `orange` #FF7A2F, `amber` #F5A623,
  `green` #2FB45A, `teal` #14B8A6, `indigo` #5B5FE8, `violet` #8A5CF5,
  `pink` #F04FA0; unknown key grey #C4C4CA. Glyph colour on a tile: white,
  #1E2030 on `amber`.
- Glyphs by key: `briefcase`, `house`, `sparkle`, `chart`
  (`chart.line.uptrend.xyaxis`), `heart`, `book`; `tray` for "Other";
  unknown key: the first letter of the name.
- The agent: name "Development", colour #3D7BF0, eyes white, off body
  #A3A8B4, waiting dot #F2A93B.

## Review Focus

1. A workspace name of 100 characters: the toolbar name and the
   tooltip cut it with "…", the row of flames does not move (Task 7).
2. Ten workspaces or more: the rail scrolls, each has a View menu item,
   and only the first nine get ⌘1–⌘9 (Task 6).
3. A question of several long lines in the hover card: at most 300 wide
   and 4 lines, then "…" (Task 7).
4. A narrow window: at its minimum size the rail, the flame and the
   runners button stay visible (Task 7).
5. Increase Contrast and the dark appearance: the tiles, the badge and
   the flame keep their colours and stay readable (Task 6, Task 7).

---

### Task 1: Check the native toolbar (throwaway)

**Files:**
- Create: `<scratchpad>/toolbar-check/Package.swift`,
  `<scratchpad>/toolbar-check/Sources/ToolbarCheck/main.swift` (not in
  the repository)

**Interfaces:**
- Produces: one line for Task 7: "approach 1" (the native toolbar
  holds) or "approach 2" (own top bar, `.windowStyle(.hiddenTitleBar)`
  and `WindowDragGesture`).

- [ ] **Step 1: Write a one-window SwiftUI app.** `Window` with
  `.windowToolbarStyle(.unified(showsTitle: false))`. In `.toolbar`: a
  `ToolbarItem(placement: .navigation)` with `Text("Personal")` 15
  semibold, and a second `.navigation` item with a 36-pt blue circle in
  a 46-pt-high button that grows with `.scaleEffect(1.2)` and
  `.offset(y: -3)` under `.onHover`, with
  `.sharedBackgroundVisibility(.hidden)`. Content: an `HStack` with a
  68-wide rounded panel (radius 14, `.glassEffect`) at 8 from the edges,
  and a list on the right.
- [ ] **Step 2: Run it and look.** `swift run --package-path
  <scratchpad>/toolbar-check`, hover the circle, then
  `screencapture -l <window id>` and read the image.
  Expected for approach 1: the grown circle is not clipped; no glass
  platter behind it; the window drags by the empty toolbar; the traffic
  lights sit in the toolbar row, not on the panel.
- [ ] **Step 3: Record the result** as the first line of the PR
  description's notes, and use it in Task 7. Nothing is committed.

### Task 2: The protocol and the folds

**Files:**
- Modify: `packages/protocol/schema.json:12` (Welcome), `:22`
  (AddWorkspace), `:52` (Session), `:54` (Workspace)
- Modify (generated): `apps/magos/internal/protocol/protocol.go`,
  `packages/protocol/Sources/MagosProtocol/Protocol.swift`
- Modify: `apps/magos/internal/protocol/fold.go:21-33`,
  `packages/protocol/Sources/MagosProtocol/Fold.swift:8-15`
- Modify: `packages/protocol/samples.jsonl`, `packages/protocol/cases/hand-turn-and-message.json`
- Modify: `apps/mac/Tests/MagosTests/NoticesTests.swift:13` (the new
  `Session` argument)

**Interfaces:**
- Produces:
  - `Welcome.servos: [uuid]?` (Go `Servos *[]uuid.UUID`, Swift
    `servos: [UUID]?`), last field.
  - `Session.workspace: uuid?`, last field; Swift init gains
    `workspace: UUID?` as its last argument.
  - `Workspace.color: string?`, `Workspace.glyph: string?`, after
    `name`; `AddWorkspace.color: string?`, `AddWorkspace.glyph: string?`,
    after `name`.

- [ ] **Step 1: Change the cases first.** In
  `cases/hand-turn-and-message.json`, give the first `dispatched` entry
  `"workspace": "019ac6a0-0000-7000-8000-000000000050"`, and its session
  in the expected overview `"workspace"` with the same id. Leave the
  second session with none. Add `"servos": ["019ac6a0-0000-7000-8000-000000000001"]`
  to the welcome sample of `samples.jsonl:47`, `"workspace":
  "019ac6a0-0000-7000-8000-000000000050"` to the session of the
  overview welcome at `samples.jsonl:39`, and `"color": "indigo",
  "glyph": "briefcase"` to its first workspace; add an `addWorkspace`
  sample with both fields.
- [ ] **Step 2: Run the checks to see them fail.**
  Run: `go -C apps/magos test -count=1 ./internal/protocol/ && swift test --package-path packages/protocol`
  Expected: FAIL (unknown field in the samples test, a fold without the
  workspace in the cases test).
- [ ] **Step 3: Change `schema.json`** with the fields above, and run
  `go -C apps/magos generate ./...`.
- [ ] **Step 4: Set the workspace in both folds** from
  `Dispatched.workspace` when the session is made. Pass `workspace: nil`
  in `NoticesTests.swift`.
- [ ] **Step 5: Run the checks.**
  Run: `go -C apps/magos test -count=1 ./... && swift test --package-path packages/protocol`
  Expected: PASS. Then `go -C apps/magos test -count=1 -run TestTwoProcesses . -record-cases`
  and check that `cases/two-processes.json` changes only where a new
  field shows.
- [ ] **Step 6: Commit.**
  `git commit -m "feat(protocol): give the workspace of each session, the Servos online, and the colour and glyph of a workspace (#81)"`

### Task 3: The core: the Servos online and the look of a workspace

**Files:**
- Create: `apps/magos/internal/core/migrations/0003_workspace_look.sql`
- Modify: `apps/magos/internal/core/clients.go:57-66`,
  `apps/magos/internal/core/workspaces.go:146-160`,
  `apps/magos/internal/core/store_workspaces.go:46-49`, `:98-117`
- Test: `apps/magos/internal/core/workspaces_test.go`,
  `apps/magos/internal/core/core_test.go`

**Interfaces:**
- Consumes: the fields of Task 2.
- Produces: `func (s *store) insertWorkspace(id uuid.UUID, name string, color, glyph *string) error`;
  `cleanLook(s *string, what string) (*string, string)`: trimmed, nil
  when empty, reason "the <what> is longer than 32 characters".

- [ ] **Step 1: Write the failing tests.**
  - `TestWorkspaceLook` (workspaces_test.go; add a generic
    `ptr[T any](v T) *T` to the test file if none exists): `AddWorkspace{Name: "w",
    Color: ptr("  indigo "), Glyph: ptr("briefcase")}` gives `done`, and
    the next overview welcome has `Color == "indigo"`, `Glyph ==
    "briefcase"`; `Color: ptr("   ")` gives a workspace with `Color ==
    nil`; `Glyph: ptr(strings.Repeat("я", 33))` gives `"refused: the
    glyph is longer than 32 characters"`, and 32 gives `done`.
  - `TestVersionTwoKeepsItsWorkspaces` (store_test.go, as
    `TestVersionOneKeepsItsLog:252` does): a `core.db` made by
    `0001_log.sql` and `0002_workspaces.sql` only, `user_version` 2,
    with one row in `workspaces`, opens with `openStore`, and
    `st.workspaces()` gives that row with `Color == nil && Glyph == nil`.
  - `TestServosInTheWelcome` (core_test.go): on an empty core the
    overview welcome has `Servos` equal to `&[]uuid.UUID{}`; after
    `servo(t, sock, v, nil, 0)` connects, a new overview client gets
    `&[]uuid.UUID{v}`; a client with a cursor gets `Servos == nil`;
    after the Servo's connection closes and its `servoLost` entry comes,
    a new overview client gets `[]`.
  - Extend `TestWorkspacesInTheWelcome:391-398`: the marshalled
    `Workspace{ID, Name: "a"}` stays `{"id":…,"name":"a","grants":[],"projects":[]}`
    (no `color` or `glyph` key when nil).
- [ ] **Step 2: Run them to see them fail.**
  Run: `go -C apps/magos test -count=1 ./internal/core/ -run 'TestWorkspaceLook|TestVersionTwoKeepsItsWorkspaces|TestServosInTheWelcome|TestWorkspacesInTheWelcome'`
  Expected: FAIL.
- [ ] **Step 3: Implement.** Migration `0003_workspace_look.sql`: two
  `ALTER TABLE workspaces ADD COLUMN … TEXT`. `addWorkspace` cleans
  both with `cleanLook` (limit 32) after the name. `insertWorkspace`
  and `workspaces()` write and read the two columns (NULL ↔ nil).
  `helloClient` sets `welcome.Servos` to the keys of `c.servos`, sorted
  by their string form, with the overview, never nil there.
- [ ] **Step 4: Run all Go checks.**
  Run: `make check-magos`
  Expected: PASS.
- [ ] **Step 5: Commit.**
  `git commit -m "feat(core): keep the colour and glyph of a workspace, and give the Servos online in the welcome (#81)"`

### Task 4: The app's data: the workspaces, the runners and the commands

**Files:**
- Create: `apps/mac/Sources/Magos/Workspaces/WorkspaceStore.swift`
- Modify: `apps/mac/Sources/Magos/Sessions/SessionStore.swift:24-38`
- Modify: `apps/mac/Sources/Magos/Helper/CoreLink.swift:24-27`,
  `:66-74`, `:106-138`, `:159-183`
- Modify: `apps/mac/Sources/Magos/AppDelegate.swift:8-11`
- Test: `apps/mac/Tests/MagosTests/WorkspaceStoreTests.swift`,
  `apps/mac/Tests/MagosTests/SessionStoreTests.swift`,
  `apps/mac/Tests/MagosTests/CoreLinkTests.swift`

**Interfaces:**
- Consumes: Task 2's Swift types.
- Produces:
  - `enum Place: Hashable { case workspace(UUID), other }` (in
    `WorkspaceStore.swift`).
  - `@MainActor final class WorkspaceStore: ObservableObject` with
    `@Published private(set) var workspaces: [Workspace]`,
    `@Published private(set) var loaded: Bool`,
    `@Published var current: Place?` (a `.workspace` id is kept in
    `UserDefaults` under `"currentWorkspace"`),
    `@Published private(set) var refusals: [UUID: String]`,
    `@Published var composing: Bool` (the sheet is open),
    `init(defaults: UserDefaults = .standard, send: @escaping @MainActor (Message, UUID) async -> CommandResult)`,
    `func replace(_ list: [Workspace])`,
    `@discardableResult func add(name: String, color: String, glyph: String, select: Bool) -> UUID`,
    `func cancelSelect()`,
    `func follow(_ session: Session)`,
    `func place(of session: Session) -> Place`,
    `func shown(in overview: Overview) -> Place?` (current when valid,
    else the first workspace, else `.other` when it has sessions),
    `func places(in overview: Overview) -> [Place]` (each workspace,
    then `.other` while a session belongs to it),
    `func sessions(at place: Place, in overview: Overview) -> [Session]`
    (newest first),
    `func openQuestions(at place: Place, in overview: Overview) -> Int`.
  - `SessionStore`: `@Published private(set) var online: Set<UUID>`,
    `@Published var linked: Bool`,
    `func replace(_ overview: Overview, stored: Int, servos: [UUID])`.
  - `CoreLink`: `init(store:workspaces:agents:)`,
    `func send(_ message: Message, id: UUID) async -> CommandResult`,
    `static func lists(of welcome: Welcome) -> (Overview, [Workspace], [UUID])?`
    (nil when one of the three is missing).
  - `struct PendingCommands` (in `CoreLink.swift`):
    `mutating func add(_ message: Message, id: UUID, done: @escaping (CommandResult) -> Void)`,
    `var messages: [Message]` (the waiting ones, in the order of the adds),
    `mutating func finish(_ result: CommandResult)`.

- [ ] **Step 1: Write the failing tests** (Swift Testing, a fake `send`
  that records its calls and answers from a script):
  - `firstRunAddsPersonalOnce`: `replace([])` sends one `addWorkspace`
    with `name == "Personal"`, `color == "green"`, `glyph == "sparkle"`;
    a second `replace([])` while it waits sends nothing; after its
    `done`, `workspaces.map(\.name) == ["Personal"]`.
  - `CoreLinkTests.aWelcomeWithAMissingListIsOlder`: `lists(of:)` is nil
    for a welcome with no `overview`, with no `workspaces`, and with no
    `servos`, and gives the three for a full one; so neither a first-run
    add nor "None online" comes from a missing list.
  - `CoreLinkTests.pendingCommandsWaitForTheirResult`: two adds give
    both `messages` in order (what a new connect writes again);
    `finish` of the first calls its `done` once and leaves only the
    second; `finish` of an unknown id changes nothing.
  - `doneOrAlreadyDoneAppendsOnce`: `add(..., select: true)` answered
    `alreadyDone` appends once and sets `current` to it; when the list
    of a `replace` already holds the id, it is not appended again.
  - `refusedKeepsTheReason`: `refused` with reason "the name is empty"
    → `refusals[id] == "the name is empty"`, nothing appended.
  - `cancelKeepsTheAddButNotTheSelect`: `add(select: true)`, then
    `cancelSelect()`, then `done` → appended, `current` unchanged.
  - `trimmedName`: `add(name: "  Work  ")` appends "Work".
  - `currentIsKeptOnThisMac`: a `current` set in one store is read by a
    new store with the same `UserDefaults(suiteName:)`; an id not in the
    list gives `shown` == the first workspace.
  - `otherHoldsUnknownAndNone`: a session with no workspace and one with
    an id not in the list are both at `.other`; `places` ends with
    `.other` only while such a session exists.
  - `followSwitches`: `follow(session)` of another workspace sets
    `current` to it; of an unknown one, to `.other`.
  - `openQuestionsCountLikeTheBadge`: two waiting sessions with 2 and 1
    questions and a working one with a question → 3.
  - `SessionStoreTests.onlineFollowsTheLog`: `replace(…, servos: [a])`,
    then a `servoConnected` entry of `b` and a `servoLost` entry of `a`
    → `online == [b]`.
- [ ] **Step 2: Run them to see them fail.**
  Run: `swift test --package-path apps/mac --filter 'WorkspaceStoreTests|SessionStoreTests|CoreLinkTests'`
  Expected: FAIL (types not defined).
- [ ] **Step 3: Implement `WorkspaceStore` and the `SessionStore`
  changes.** `add` keeps its id in a set of waiting adds, runs `send` in
  a `Task`, and on `done` or `alreadyDone` appends `Workspace(id:,
  name: trimmed, color:, glyph:, grants: [], projects: [])` unless the
  list holds the id. The first run of `replace` adds only when the list
  is empty and no add waits. `take(_:)` of `SessionStore` updates
  `online` from `entry.servo` on `servoConnected` and `servoLost`.
- [ ] **Step 4: Implement the `CoreLink` changes.**
  - When `lists(of:)` gives nil, the welcome calls
    `mismatch("The core is older than the app.")`: the same recovery as
    today, with copy that also fits a missing list.
  - A welcome calls `store.replace(overview, stored:, servos:)`,
    `workspaces.replace(list)`, and sets `store.linked = true`; `drop()`
    sets it to false.
  - `send` keeps each command in `PendingCommands`, with its
    continuation; it writes the line at once when welcomed, and writes
    each of `messages` again after each welcome. A `.result` resumes and
    removes the one of its id. `sendHello`'s write becomes a shared
    `write(_ message: Message, on:)`.
  - `AppDelegate` makes `let workspaces = WorkspaceStore(send: { … link.send … })`
    and passes it to `CoreLink`.
- [ ] **Step 5: Run the tests.**
  Run: `swift test --package-path apps/mac`
  Expected: PASS.
- [ ] **Step 6: Commit.**
  `git commit -m "feat(mac): keep the workspaces and the runners online, and send commands to the core (#81)"`

### Task 5: The agent of a workspace and its still flame

**Files:**
- Create: `apps/mac/Sources/Magos/Characters/WorkspaceAgent.swift`,
  `apps/mac/Sources/Magos/Characters/Flame.swift`
- Test: `apps/mac/Tests/MagosTests/WorkspaceAgentTests.swift`

**Interfaces:**
- Consumes: `Session`, `hasEnded(_:)`, `displayTitle(_:)`.
- Produces:
  - `enum FlamePose { case idle, working, waiting, off }`
  - `struct WorkspaceAgent: Equatable { let pose: FlamePose; let caption: String; let line: String; let ended: Date? }`
    with `static let name = "Development"` and
    `static func of(_ sessions: [Session], linked: Bool, runnersOnline: Int) -> WorkspaceAgent`
    (sessions newest first).
  - `struct Flame: View { let pose: FlamePose; let size: CGFloat }`.

- [ ] **Step 1: Write the failing tests**, one for each row, in this
  order of precedence:
  - not linked → `.off`, "No link to the core", even with a waiting
    session;
  - a waiting session with questions "Merge it?" and one more →
    `.waiting`, "2 questions", line "Merge it?"; with one → "1 question";
  - a waiting session with no question, `lastStep` "Ran the tests" →
    `.waiting`, "Your turn", "Ran the tests"; with no `lastStep`, its
    display title;
  - a working session with `lastStep` "Reading files" → `.working`,
    "Working", "Reading files"; a `starting` session with no
    `lastStep` → `.working`, "Working", its display title;
  - runnersOnline 0 and no session that waits or works → `.off`,
    "Runner offline";
  - one ended session "Fix the login bug" ended at 1,000 ms → `.idle`,
    "Free", "Fix the login bug", `ended` == that date;
  - no session → `.idle`, "Free", "No sessions yet", `ended` nil.
- [ ] **Step 2: Run them to see them fail.**
  Run: `swift test --package-path apps/mac --filter WorkspaceAgentTests`
  Expected: FAIL.
- [ ] **Step 3: Implement `WorkspaceAgent.of`.**
- [ ] **Step 4: Implement `Flame`.** SwiftUI shapes (`Path`) in a
  144 × 144 frame scaled to `size` (no `Canvas`, no image), from `flame()`, `eyes()` and `marks()` of
  `docs/superpowers/specs/2026-11-28-agent-characters-mockup.html:87-135`,
  with the `one` outline: the body in #3D7BF0 (#A3A8B4 for `.off`), the
  inner shape in white at 20 %, and by pose: `.idle` two eyes 8.8 × 17,
  `.working` the same at 72 % height, `.waiting` eyes 8.8 × 21, the ring
  (r 52, stroke 3, body colour) under the body and the dot (98, 28),
  r 8.5, #F2A93B, a white stroke of 3, `.off` the two shut arcs and the
  `zz` mark in #A3A8B4. No animation. `accessibilityHidden(true)`: the
  button around it carries the label.
- [ ] **Step 5: Run the tests.** Run: `swift test --package-path apps/mac`. Expected: PASS.
- [ ] **Step 6: Commit.**
  `git commit -m "feat(mac): make the agent of a workspace from its sessions, and draw its still flame (#81)"`

### Task 6: The rail, the sheet and the menus

**Files:**
- Create: `apps/mac/Sources/Magos/Workspaces/WorkspaceRail.swift`
  (with its tile and "+" as subviews),
  `apps/mac/Sources/Magos/Workspaces/NewWorkspaceSheet.swift`,
  `apps/mac/Sources/Magos/Workspaces/WorkspaceLook.swift` (keys →
  `Color` and glyph view)
- Create: `apps/mac/Sources/Magos/Window/RunnersButton.swift`
- Modify: `apps/mac/Sources/Magos/MagosApp.swift:16-23` (`.commands`)

**Interfaces:**
- Consumes: `WorkspaceStore`, `SessionStore.online`, `.linked`,
  `.connection`, `Agents.state`, `Place`.
- Produces: `struct WorkspaceRail: View` (init with the two stores and
  the agents state), `struct NewWorkspaceSheet: View`,
  `enum WorkspaceLook` with `static func color(_ key: String?) -> Color`,
  `static func onColor(_ key: String?) -> Color`,
  `static func glyph(_ key: String?, name: String) -> some View`,
  `static let colors: [String]`, `static let glyphs: [String]`.

- [ ] **Step 1: Build the rail.** Every number and rule of the spec's
  *The app: the window* for the rail, a tile, "+" and the runners
  button holds; read that section first. Easy to miss: the indicator in
  the primary label colour with corners of 3 on its right, 10 high
  under the pointer; the glyph 20; the grow to 1.06; the badge at least
  16 wide, 10 bold, with a ring of 2 and none at 0; "+" at 9 % under
  the pointer, with the tooltip "New Workspace ⇧⌘N". Then: tiles 38, radius 11 (13 current), the indicator
  4 × 26, the badge 16 high on the accent colour, "+" on 5.5 % black,
  each place 68 × 48, the panel 68 wide at 8 from the edges, radius 14,
  `.glassEffect`. The tiles sit in a `ScrollView` so ten or more scroll;
  the runners button stays at the foot outside it. `.help` on each tile:
  the name, "N wait for your answer" when N > 0, and "⌘1"…"⌘9" for the
  first nine. "+" only while `store.linked`. Each tile's accessibility
  label is the name and the count; the rail is a list of tabs for
  VoiceOver (`.accessibilityElement(children: .contain)` with
  `.accessibilityAddTraits(.isTabBar)`; each tile `.isSelected` when
  current). "+" has the label "New Workspace", and the runners button
  "Runners, <its line>". The colours and the glyph colour of
  *Global Constraints* stay in the dark appearance and Increase
  Contrast.
- [ ] **Step 2: Build `RunnersButton`**: the icon `desktopcomputer` 20,
  the dot 8 at its top right (green ≥ 1 online, red 0, grey not linked), the number 11
  semibold with `.monospacedDigit()`; its `.popover(arrowEdge:
  .trailing)` 340 wide, padding 6, corner radius 12: "Runners" 13
  semibold, and on the right its line in 12 secondary ("1 online",
  "None online", "No link to the core"); under a separator the helper's lines, "Open Login
  Items" while `needsApproval`, and `store.connection`.
- [ ] **Step 3: Build `NewWorkspaceSheet`** as the spec draws it,
  starting with `red` and `heart`, "Create" only while the trimmed name
  is not empty, a spinner in a kept place while the add waits,
  `refusals[id]` shown under the field, "Cancel" calls `cancelSelect()`
  and closes. It closes itself when the list holds its id.
- [ ] **Step 4: Add the menus** in `MagosApp`: `CommandGroup(after:
  .newItem)` "New Workspace…" ⇧⌘N (opens the window and sets
  `composing`), and `CommandGroup(before: .toolbar)` one button for each
  workspace, in the order of the rail, that sets `current`; the first
  nine get ⌘1…⌘9.
- [ ] **Step 5: Build.** Run: `swift build --package-path apps/mac`.
  Expected: no error, no warning of strict concurrency.
- [ ] **Step 6: Commit.**
  `git commit -m "feat(mac): show the workspaces on a rail, make one from a sheet, and show the runners online (#81)"`

### Task 7: The window: the toolbar row, the content and the bars

**Files:**
- Create: `apps/mac/Sources/Magos/Window/MainView.swift` (moved from
  `Sessions/MainView.swift` with `git mv`, then rewritten)
- Create: `apps/mac/Sources/Magos/Sessions/SessionList.swift` (the list
  and `SessionRow`, moved out of `MainView.swift`)
- Create: `apps/mac/Sources/Magos/Characters/AgentStrip.swift` (the row
  and its hover card)
- Modify: `apps/mac/Sources/Magos/MagosApp.swift:12-15`

**Interfaces:**
- Consumes: Tasks 4–6, and Task 1's result.
- Produces: `struct MainView: View` (init with the three stores),
  `struct SessionList: View`, `struct AgentStrip: View`.

- [ ] **Step 1: Move the list.** `git mv` `MainView.swift` into
  `Window/`; move `SessionRow` and the list into
  `Sessions/SessionList.swift` with no change of its rows. Build, and
  commit as `refactor(mac): move the list of sessions out of the main view (#81)`.
- [ ] **Step 2: Build `AgentStrip`** for the approach of Task 1, with
  every number of the spec's *The app: the window* for the toolbar, the
  row and the hover card: the toolbar 52 high, a gap of 10 after the
  traffic lights; the name of the workspace 15 semibold with `.lineLimit(1)` and
  `.truncationMode(.tail)`, then one 46-high button with a 36 `Flame`,
  that grows to 1.2 and lifts 3 under the pointer, and the 5-pt dot
  under it in the primary label colour at 75 %. The hover card opens 0.3 s after the pointer comes
  and at keyboard focus, 6 under the flame: width 200–300, padding
  10/14/11, radius 14, the window background and a shadow; an 18
  `Flame` and "Development" with a gap of 7, the caption 13 secondary
  (blue while waiting), the
  line with `.lineLimit(4)`, and `ended` as a relative time. The button's
  label: "Development, <caption>".
- [ ] **Step 3: Build `MainView`**: the rail, then the content 84 from
  the left edge: `SessionList` of `sessions(at: shown)` with today's
  selection; with none, the centred empty state, a gap of 8 (a 112 `Flame`,
  "Development" 20 semibold, the caption 13 secondary, "No sessions in
  “<name>” yet." 13 tertiary, 440 wide at most); before the first
  welcome, no tile, no flame in the row, and in the content a
  `ProgressView` and `store.connection`. The bar over the
  content while `needsApproval` ("Open Login Items") or while not
  linked after a welcome (`store.connection`). `.onChange(of:
  store.selected, initial: true)` calls `workspaces.follow` for that
  session: `initial` covers the tray that sets `selected` before it
  opens a closed window. Set a
  minimum size at which the rail, the flame and the runners button
  stay visible. `.sheet(isPresented: $workspaces.composing)` shows the
  sheet. "Other" shows an empty toolbar row.
- [ ] **Step 4: Wire `MagosApp`** to the new `MainView` and the
  window toolbar style of Task 1.
- [ ] **Step 5: Run the checks.** Run: `make check-mac`. Expected: PASS.
- [ ] **Step 6: Walk it by hand** with `make app` and
  `open apps/mac/.build/Magos.app`. On this Mac the core has no data
  yet; with data, stop the agents with `launchctl` and move
  `~/Library/Application Support/Magos/core` aside for the run, and
  back after. Sessions come from a throwaway script in the session's
  scratchpad that dispatches `script` sessions with a workspace to the
  core's socket, as the walk of #16 did; the Servo runs with
  `MAGOS_SCRIPT_HARNESS=1`.
  - the rail shows "Personal", green, `sparkle`; the flame says "Free";
  - ⇧⌘N makes a second workspace with a 100-character name: the
    toolbar cuts it with "…", and the flame does not move;
  - eleven workspaces: the rail scrolls, ⌘1–⌘9 switch the first nine;
  - a scripted session in each of two workspaces, and one with no
    workspace under "Other": each content shows only its own; a question
    gives the badge, the amber dot and the hover card; a long question
    stops at 4 lines;
  - the tray opens a session of the other workspace: the window switches;
  - the Servo stopped: "None online", a red dot, the flame "Runner
    offline"; the core stopped: grey dot, "No link to the core" and the
    bar;
  - dark appearance, Increase Contrast and Reduce Motion: readable,
    and no motion other than the grow under the pointer;
  - the window at its minimum size.
  Take a screenshot of each for the PR.
- [ ] **Step 7: Commit.**
  `git commit -m "feat(mac): give the window its frame, with the rail, the agent in the toolbar and the sessions of the workspace (#81)"`

### Task 8: The docs and the records

**Files:**
- Modify: `docs/adr/0008-a-client-gets-the-overview-at-connect.md`,
  `docs/adr/0009-where-the-core-keeps-workspaces-projects-and-grants.md`,
  `docs/ARCHITECTURE.md:24-31` (bird's-eye) and `:46-57` (codemap of
  `apps/mac`), `docs/pdr/0003-workspaces.md`, `docs/pdr/0007-agents.md`,
  `docs/pdr/0017-constructor.md`, `docs/pdr/0023-agent-look.md`

- [ ] **Step 1: Write each change** that *Docs and records in the same
  pull request* of the spec names, with a line under `## Updates` for
  each corrected sentence (`store.md` of `craft:product` for the PDRs,
  *A changed ADR* of `craft:architecture` for the ADRs).
- [ ] **Step 2: Find what else became false.** One subagent gets the
  branch's diff and returns each false passage of the docs as
  `file:line`; fix each.
- [ ] **Step 3: Run the checks.** Run: `make check`. Expected: PASS.
- [ ] **Step 4: Commit.**
  `git commit -m "docs: record the window frame in the ADRs, the PDRs and the architecture (#81)"`
- [ ] **Step 5: After the PR opens,** add to #19, by `--body-file`:
  "The frame of #81 draws a still SwiftUI flame (`Characters/Flame.swift`);
  the Rive view replaces it."
