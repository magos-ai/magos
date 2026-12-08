# The window of three levels (#103) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The Mac window shows the three levels of PDR 0024: the switcher
and the projects of a workspace on a glass rail that holds the window
buttons, the agents of a project as tabs in a row under the toolbar, the
open agent in the centre, and its Chat and Tasks in an inspector.

**Architecture:** A new `@Observable` `WindowPlaces`, owned by the window
(no shared instance, so #108 can give each window its own), keeps where
the window stands: the workspace, the rail item
of each workspace, the tab of each project and the page stack of each
agent. `WorkspaceStore` keeps the data of the welcome and answers the
lookups: the sessions of an agent and of a project, and where a session
belongs. The frame is SwiftUI: the rail in `safeAreaBar(edge: .leading)`,
the tab row in `safeAreaBar(edge: .top)`, a `NavigationStack(path:)` for
the open agent, and an `.inspector` outside it.

**Tech Stack:** Swift 6.4, SwiftUI and AppKit on macOS 27, Swift Testing,
RiveRuntime (pinned, ADR 0013), `MagosProtocol`.

**Spec:** `docs/superpowers/specs/2026-12-07-window-of-three-levels-design.md`
(approved by the owner on 2026-12-07). Its canvas:
https://claude.ai/artifact/WXdLYHPSzwvAySaZkNBx2F. Where this plan and the
spec differ, the spec wins; say so in the task's commit.

## What the spikes measured (2026-12-07)

One throwaway SwiftUI app on macOS 27, a window of 1140 × 640. Its code
is not in the repository. Each spike passed:

1. `.inspector` attached outside the `NavigationStack` and the two bars
   is a full-height column at x 880 to 1140. Its toggle, a
   `ToolbarItem(placement: .primaryAction)`, stands above it at x 1096 to
   1132, y 8 to 44. Its content starts at y 52. The system draws a
   hairline at y 52 across it.
2. On a pushed page the system's back button stands before the title,
   and the title moves from x 106 to 142. A Go menu command `Back` with
   `.keyboardShortcut("[", modifiers: .command)` pops the stack once:
   the system adds no second pop.
3. The rail as `safeAreaBar(edge: .leading)` content:
   `VStack` → `.frame(width: 82).frame(maxHeight: .infinity)` →
   `.glassEffect(.regular, in: .rect(cornerRadius: 18))` → `.padding(8)`
   → `.ignoresSafeArea(edges: .top)`. It stands at x 8, y 8, 82 × 624.
   The window buttons stand inside it at x 19, 42 and 65, y 19, and the
   title field at x 106 (its text at 108). The content starts at x 98.
   The toolbar's background stays visible: hidden, it drops the scroll
   edge effect, and a scrolled list shows through the title.
4. The tab row as `safeAreaBar(edge: .top)` of the `NavigationStack`
   spans x 98 to 880, from the rail's bar to the inspector, y 52 to 88.
   The track inside it runs from 98 to 872, as the canvas draws it. The content
   scrolls under it with the system's edge effect. At a width of 700
   with the inspector shown, the column is 342 wide.

## Global Constraints

- macOS 27 only; Swift 6.4; no new dependency (the Package.swift stays).
- The layout of Swift code in `apps/mac/AGENTS.md`: folders by area, one
  main type a file and first, `Type+Protocol.swift` for a conformance,
  test files named `<What>Tests.swift`.
- `make check-mac` passes: `swift format lint --strict`, the build, the
  tests. The whole gate: `PATH=$HOME/go/bin:$PATH make check`.
- Code, names and comments in English. The copy of the window is the
  spec's, word for word.
- No control that cannot be pressed shows in the window (#81); in the
  menu bar it is dimmed. No label repeats what the screen or a menu
  already shows.
- Colours are semantic (`.primary`, `.secondary`, `.tint`, `.fill`
  styles, `.separator`). The only fixed colours are the theme's and the
  workspaces' (`WorkspaceLook`). The tabs take system styles; a style
  takes an opacity only to reach the contrast of the spec.
- A character never moves at rest (PDR 0023). Only the centre's
  character follows the pointer; rail and tab characters take
  `look: false`.
- Commits: `type: sentence`, at most five bullets, no `Co-Authored-By`.

## Review Focus

1. A project whose `agents` is `[]`, not `nil`: it shows one agent,
   with the id and the name of the project. Test in Task 4.
2. A session whose `agent` belongs to another workspace than its
   `workspace`: it counts for the main agent of its own workspace, and
   lights no agent of the other one. Test in Task 4.
3. A tray or notification request before the first welcome: the window
   follows it once the overview holds the session, and not before.
   Test in Task 5.
4. A workspace with more than 8 projects: ⌘2–9 reach the first 8, the
   others have no key, and the rail scrolls. A check of the walk, Task 13.
5. A project with no agents from an older core takes a slot as an agent
   does, so the slots after it do not shift when the core sends its
   agent. Test in Task 4.

---

### Task 1: Moves that change no behaviour

Three commits, each a move only.

**Files:**
- Create: `apps/mac/Sources/Magos/Characters/ThemeManifest.swift`, from
  `CharacterTheme.swift:108-146` (`ThemeManifest`, `CharacterPair`, `argb`)
- Create: `apps/mac/Sources/Magos/Sessions/SessionRow.swift`, from
  `SessionList.swift:20-71`
- Create: `apps/mac/Tests/MagosTests/MemoryDefaults.swift` and
  `apps/mac/Tests/MagosTests/FakeCore.swift`, from
  `WorkspaceStoreTests.swift:7-34` and `:53-66`, with `private` dropped

**Interfaces:**
- Produces: `MemoryDefaults` and `FakeCore` (internal), for the tests of
  Tasks 4 and 5.

- [ ] **Step 1:** Move `ThemeManifest`, `CharacterPair` and `argb`.
  `swift build --package-path apps/mac` builds. Commit
  `refactor: move ThemeManifest into its own file`.
- [ ] **Step 2:** Move `SessionRow` with its `time`. Build. Commit
  `refactor: move SessionRow into its own file`.
- [ ] **Step 3:** Move `MemoryDefaults` and `FakeCore`. Run
  `swift test --package-path apps/mac`: the same tests pass. Commit
  `test: share the in-memory defaults and the fake core`.

### Task 2: The three stores become @Observable (#95)

**Files:**
- Modify: `Sessions/SessionStore.swift`, `Workspaces/WorkspaceStore.swift`,
  `Helper/Agents.swift`
- Modify each view that takes them: `MagosApp.swift`, `Window/MainView.swift`,
  `Window/RunnersButton.swift`, `Workspaces/WorkspaceRail.swift`,
  `Workspaces/NewWorkspaceSheet.swift`, `Tray/TrayMenu.swift`,
  `Tray/TrayLabel.swift`

**Interfaces:**
- Produces: `@MainActor @Observable final class SessionStore`,
  `WorkspaceStore` and `Agents`. `SessionStore.finished` stays a
  `PassthroughSubject`, as a `let`. `changed` takes `@ObservationIgnored`.

- [ ] **Step 1:** Replace `ObservableObject` and `@Published` with
  `@Observable`. A view takes a store as a plain `let`, or as
  `@Bindable var` where it makes a binding (`$workspaces.composing`,
  `$store.selected`). `WorkspaceCommands` takes plain `let`s.
- [ ] **Step 2:** `swift test --package-path apps/mac`: all tests pass.
  Open the debug build: the rail, the sheet, the tray and the runners
  popover update as before.
- [ ] **Step 3:** Commit `refactor: make the three stores @Observable (#95)`.

### Task 3: WorkspaceAgent becomes AgentStatus

**Files:**
- Rename: `Characters/WorkspaceAgent.swift` → `Characters/AgentStatus.swift`
- Rename: `Tests/MagosTests/WorkspaceAgentTests.swift` → `AgentStatusTests.swift`

**Interfaces:**
- Produces: `struct AgentStatus { state, caption, line, ended }` and
  `static func of(_ sessions: [Session], linked: Bool, runnersOnline: Int) -> AgentStatus`,
  the rules of `WorkspaceAgent.of` unchanged. `static let name` stays
  until Task 11 deletes its last users.

- [ ] **Step 1:** `git mv` both files; rename the type and the test
  helper `agent(_:)`'s return type. Tests pass.
- [ ] **Step 2:** Commit `refactor: rename WorkspaceAgent to AgentStatus`.

### Task 4: The agents, sessions and slots of a workspace

**Files:**
- Create: `apps/mac/Sources/Magos/Window/WindowPlaces.swift`, holding for
  now `enum Place` (moved from `WorkspaceStore.swift:164-169`),
  `enum RailItem` and `struct SessionLocation`
- Modify: `Workspaces/WorkspaceStore.swift`
- Test: `Tests/MagosTests/WorkspaceStoreTests.swift`

**Interfaces:**
- Produces:
  - `enum RailItem: Hashable { case main; case project(UUID) }`
  - `struct SessionLocation: Equatable { let place: Place; let item: RailItem?; let agent: UUID? }`
    (`item` and `agent` are nil at `.other`)
  - `extension Workspace { var mainAgent: Agent }`: `agent`, else
    `Agent(id: id, name: name, main: true)`.
  - `extension Workspace { func slot(of agent: UUID) -> Int? }`: 0 for
    the main agent, n for the n-th agent of its projects (projects in
    welcome order, each project's `allAgents` in order), nil for one it
    does not hold.
  - `extension Project { var allAgents: [Agent] }`: its agents, main
    first; with `nil` or `[]`, `[Agent(id: id, name: name, main: true)]`.
  - `WorkspaceStore.location(of: Session) -> SessionLocation`: the place
    as `place(of:)`; in a workspace, the project and the agent that the
    session's `agent` names among that workspace's projects, else
    `.main` and the workspace's main agent.
  - `WorkspaceStore.sessions(of agent: UUID, in workspace: Workspace, overview: Overview) -> [Session]`
    and `sessions(of project: Project, in workspace: Workspace, overview: Overview) -> [Session]`,
    newest first, by `location(of:)`. A count is `countOpenQuestions` of
    one of these lists, and a state `AgentStatus.of` of one: no other
    lookup.

- [ ] **Step 1: Write the failing tests** in `WorkspaceStoreTests`:

```swift
@Test func anOlderWelcomeGetsMainAgentsFromItsPlaces() {
  // workspace with agent nil; projects with agents nil and []
  #expect(work.mainAgent == Agent(id: work.id, name: "Work", main: true))
  #expect(shop.allAgents == [Agent(id: shop.id, name: "Shop", main: true)])
  #expect(site.allAgents == [Agent(id: site.id, name: "Website", main: true)])  // agents: []
}
@Test func oneWaitingSessionLightsOnlyItsAgent() {
  // Shop: main + dev; one waiting session of dev with 1 question
  let devs = store.sessions(of: dev.id, in: work, overview: o)
  #expect(countOpenQuestions(devs) == 1)                                       // the tab
  #expect(AgentStatus.of(devs, linked: true, runnersOnline: 1).state == .waiting)
  let mains = store.sessions(of: shopMain.id, in: work, overview: o)
  #expect(mains.isEmpty)
  #expect(AgentStatus.of(mains, linked: true, runnersOnline: 1).state == .idle)
  #expect(countOpenQuestions(store.sessions(of: work.mainAgent.id, in: work, overview: o)) == 0)  // the main tile
  #expect(countOpenQuestions(store.sessions(of: shop, in: work, overview: o)) == 1)  // the project tile
  #expect(store.location(of: s) == SessionLocation(place: .workspace(work.id), item: .project(shop.id), agent: dev.id))
}
@Test func aSessionWithNoOrAnUnknownAgentGoesToTheMainAgent() {
  // agent nil, agent UUID(), and an agent of a project of another workspace
  #expect(store.sessions(of: work.mainAgent.id, in: work, overview: o).count == 3)
  #expect(store.sessions(of: other.project.agent, in: otherWorkspace, overview: o).isEmpty)
}
@Test func aSessionOfNoWorkspaceIsOther() {
  #expect(store.location(of: s) == SessionLocation(place: .other, item: nil, agent: nil))
}
@Test func slotsFollowTheWelcomeOrder() {
  // projects [P1(main a1, a2), P2(agents nil)]
  #expect(work.slot(of: work.mainAgent.id) == 0)
  #expect(work.slot(of: a1.id) == 1)
  #expect(work.slot(of: a2.id) == 2)
  #expect(work.slot(of: p2.id) == 3)
  #expect(work.slot(of: UUID()) == nil)
}
```

- [ ] **Step 2:** `swift test --package-path apps/mac --filter WorkspaceStoreTests`
  fails: the names are not defined.
- [ ] **Step 3:** Implement the interfaces above. Move `Place` into
  `WindowPlaces.swift` beside the two new types.
- [ ] **Step 4:** The tests pass.
- [ ] **Step 5:** Commit `feat: find the agent and the project of each session`.

### Task 5: WindowPlaces

**Files:**
- Modify: `Window/WindowPlaces.swift` (the class)
- Modify: `Workspaces/WorkspaceStore.swift`: `current`, its key,
  `follow`, `choose` and `shown` leave it. `selecting` stays; the add
  that selects sets `selectRequest` when it is made, in place of
  `current`. `cancelSelect(_ id: UUID)` becomes
  `cancelSelect(_ id: UUID? = nil)`: nil drops the add that waits and a
  `selectRequest`; an id of another add changes nothing, as today.
- Modify: `Sessions/SessionStore.swift`: `selected` becomes `request`;
  `selectedSession` becomes `requestedSession`; `choose` goes. `show`
  sets `request`.
- Modify: `Window/MainView.swift`: `@State private var places`, made in
  its `init` from the two stores, and
  `.focusedSceneValue(\.windowPlaces, places)`. It calls `places` in
  place of `store.choose` and `workspaces.shown`; Task 11 rewrites it.
- Modify so it builds: `MagosApp.swift` (the commands read
  `@FocusedValue(\.windowPlaces)`; with no window they are dimmed),
  `Workspaces/WorkspaceRail.swift`.
- Test: create `Tests/MagosTests/WindowPlacesTests.swift`; move
  `currentIsKeptOnThisMac`, `followSwitches`, `followBeatsTheFirstRunSelect`,
  `aChoiceBeatsTheSelectAndClears…` and `aChoiceThroughTheSessionStore…`
  there, on the new API. In `WorkspaceStoreTests`,
  `firstRunAddsPersonalOnce`, `cancelOfAnotherAddKeepsTheSelect`,
  `doneOrAlreadyDoneAppendsOnce`, `refusedKeepsTheReason` and
  `cancelKeepsTheAddButNotTheSelect` assert `selectRequest` where they
  read `current`.

**Interfaces:**
- Consumes: `RailItem`, `SessionLocation`, `WorkspaceStore.location(of:)`,
  `Workspace.mainAgent`, `Project.allAgents` (Task 4).
- Produces:

```swift
enum Page: Hashable { case task(UUID) }

extension FocusedValues { @Entry var windowPlaces: WindowPlaces? }

@MainActor @Observable
final class WindowPlaces {
  /// The stack key of "Other", which has no agent.
  static let otherKey: UUID
  init(workspaces: WorkspaceStore, sessions: SessionStore, defaults: UserDefaults = .standard)
  private(set) var current: Place?            // key "currentWorkspace", as today
  var stacks: [UUID: [Page]]                  // by agent id, while the app runs
  var shown: Place?                           // current while it exists, else the first place
  func item(in workspace: Workspace) -> RailItem       // key "railItems": [workspace id: "main" | project id]
  func agent(in project: Project) -> Agent             // the open tab, while the app runs
  func openAgent(in workspace: Workspace) -> Agent     // the main agent, or the agent of the open project
  func choose(_ place: Place)
  func choose(_ item: RailItem, in workspace: Workspace)
  func choose(_ agent: Agent, in project: Project)
  func back(for agent: UUID)
  func follow()                                        // takes the request of a session, else the select of an add
}
```

  - `WorkspaceStore.selectRequest: UUID?`, one-time, as
    `SessionStore.request`.
  - Each `choose` calls `workspaces.cancelSelect()`: a choice of the
    person beats an add that waits.
  - `item(in:)` gives `.main` when the kept project no longer exists;
    `agent(in:)` gives the main agent when the kept one no longer exists.
  - `choose(_ item:in:)` and `choose(_ agent:in:)` on what is already
    open empty the stack of the agent that it shows.
  - `follow` takes `sessions.requestedSession` first, when the overview
    holds it: it opens the place, the rail item, the tab, sets that
    agent's stack (or `otherKey`'s) to `[.task(session.id)]`, sets
    `sessions.request = nil` and calls `workspaces.cancelSelect()`. Else
    it takes `workspaces.selectRequest`: it opens that workspace and
    sets it to nil.

- [ ] **Step 1: Write the failing tests:**

```swift
@Test func theOpenWorkspaceAndItsLastPlaceSurviveANewInstance()
  // choose(.workspace(w)), choose(.project(p), in: w) → a new WindowPlaces on the same defaults
  #expect(again.current == .workspace(w.id)); #expect(again.item(in: w) == .project(p.id))
@Test func aMissingProjectOrAgentFallsBackToTheMainAgent()
  // kept project gone → .main; kept tab agent gone → project.allAgents[0]
@Test func aRequestOpensTheWorkspaceProjectTabAndTaskPage()
  // session of agent dev of Shop in Work
  #expect(places.current == .workspace(work.id)); #expect(places.item(in: work) == .project(shop.id))
  #expect(places.agent(in: shop) == dev); #expect(places.stacks[dev.id] == [.task(s.id)])
  #expect(sessions.request == nil)
@Test func aRequestOfASessionOfNoWorkspaceOpensOther()
  #expect(places.current == .other); #expect(places.stacks[WindowPlaces.otherKey] == [.task(s.id)])
@Test func aRequestBeforeTheWelcomeWaitsForIt()
  // request an id the overview lacks → follow() changes nothing, request kept; after replace(overview with it) → followed
@Test func backPopsTheStackOfAnAgent()
  // [.task(a), .task(b)] → back → [.task(a)]; back on [] stays []
@Test func aSecondChoiceOfTheOpenTabOrTileEmptiesItsStack()
@Test func aChoiceBeatsAnAddThatWaitsToSelect()      // moved
@Test func aRequestBeatsTheFirstRunSelect()          // moved from followBeatsTheFirstRunSelect
@Test func theSelectOfAnAddOpensItsWorkspace()
  // add(select: true), answer .done → follow() → current == .workspace(id); selectRequest == nil
@Test func shownFallsBackToTheFirstPlace()
```

- [ ] **Step 2:** The tests fail to build.
- [ ] **Step 3:** Implement. Keep the key `currentWorkspace`, so the
  workspace that the person picked before the update stays open.
- [ ] **Step 4:** `swift test --package-path apps/mac`: all pass.
- [ ] **Step 5:** Commit `feat: keep the places of the window in WindowPlaces`.

### Task 6: The look of each agent

**Files:**
- Modify: `Characters/ThemeManifest.swift`, `Workspaces/WorkspaceLook.swift`,
  `Characters/CharacterTheme.swift` (`slot1` → `static let manifest: ThemeManifest?`),
  `Characters/AgentCharacter.swift` (takes `pair`), and its three callers
  so they build (`AgentStrip`, `AgentCard`, `EmptyWorkspace`: they pass
  `CharacterTheme.manifest?.pair(1)` until Task 11 deletes them)
- Test: create `Tests/MagosTests/ThemeManifestTests.swift`; move
  `theManifestGivesSlotOne` there from `CharacterThemeTests.swift`. The
  two Metal tests of that file (`:51`, `:69`) read
  `CharacterTheme.manifest?.pair(1)` in place of `slot1`.

**Interfaces:**
- Produces:
  - `ThemeManifest.details: [Detail]` (`struct Detail: Decodable { let key: String }`)
  - `ThemeManifest.pair(_ slot: Int) -> CharacterPair?` for slot ≥ 1
  - `ThemeManifest.mainPair(color key: String?) -> CharacterPair?`:
    detail `order[0][0]`; colour `WorkspaceLook.hex(key)`; on-colour the
    theme palette's `on` for that key, else `WorkspaceLook.onHex(key)`.
  - `WorkspaceLook.hex(_ key: String?) -> String` and
    `onHex(_ key: String?) -> String`, as `"#RRGGBB"`; `onHex` gives
    `"#1E2030"` on amber, orange, green and teal, else `"#FFFFFF"`;
    `onColor` uses it.
  - `AgentCharacter(state:pair:size:look:hovered:poke:nudge:)`

- [ ] **Step 1: Write the failing tests:**

```swift
@Test func slotsPastOrderKeepTheRulesOfTheBuiltInTheme() throws {
  let m = try ThemeManifest.builtIn()
  let pairs = (1...46).map { m.pair($0)! }
  #expect(pairs[0] == CharacterPair(detail: "one", color: "#3D7BF0", onColor: "#FFFFFF"))
  #expect(!pairs.contains { $0.detail == "crown" })
  for (a, b) in zip(pairs, pairs.dropFirst()) { #expect(a.detail != b.detail && a.color != b.color) }
  #expect(Set(pairs.prefix(45).map { $0.detail + $0.color }).count == 45)
  #expect(pairs.prefix(45).contains(pairs[45]))
}
@Test func slotsPastOrderKeepTheRulesWithACommonFactor() {
  // made-up: details crown, a, b, c, d; 8 colours; order [["crown", "c0"]]
  // slots 1...33: no crown; each differs in detail and colour from the one before;
  // 1...32 are the 32 pairs; 33 repeats one
}
@Test func theMainAgentWearsTheWorkspaceColour() throws {
  let m = try ThemeManifest.builtIn()
  #expect(m.mainPair(color: "indigo") == CharacterPair(detail: "crown", color: "#5B5FE8", onColor: "#FFFFFF"))
  #expect(m.mainPair(color: "green")?.onColor == "#FFFFFF")   // the theme's eyes
  // made-up theme with no "indigo" in its palette → onColor == WorkspaceLook.onHex("indigo")
}
@Test func glyphsAreDarkOnLightColours() {
  for key in ["amber", "orange", "green", "teal"] { #expect(WorkspaceLook.onHex(key) == "#1E2030") }
  #expect(WorkspaceLook.onHex("indigo") == "#FFFFFF")
}
```

- [ ] **Step 2:** The tests fail.
- [ ] **Step 3:** Implement `pair(_:)` with this sequence; the tests
  allow others. Let `D` be `details` without `order[0][0]`, `C` the
  palette, `d`, `c` their counts, `L = lcm(d, c)`.
  `S(k) = (D[(a + k) % d], C[(b + k + k / L) % c])`. With an entry of
  `order` past the crown, `(a, b)` are the indices of the last one, and
  slot `s` is `S(s - (order.count - 1))`; with the crown alone,
  `(a, b) = (0, index of its colour + 1)` and slot `s` is `S(s - 1)`.
  A slot inside `order` is that entry. Mark the one known ceiling with a
  `ponytail:` comment: entries of `order` before its last one can
  repeat before all pairs, and no theme has them yet.
- [ ] **Step 4:** Tests pass, also the Metal tests where Metal exists.
- [ ] **Step 5:** Commit `feat: give each agent a pair of its slot, and the main agent the workspace colour`.

### Task 7: The face of an agent, and the icon setting

**Files:**
- Create: `apps/mac/Sources/Magos/Characters/AgentFace.swift`
- Create: `apps/mac/Sources/Magos/Settings/AppSettings.swift`
- Modify: `MagosApp.swift`: a `Settings` scene
- Test: create `Tests/MagosTests/AgentFaceTests.swift`

**Interfaces:**
- Produces:

```swift
enum AgentIcons: String { case characters, initials; static let key = "agentIcons" }
func initials(of name: String) -> String
/// The face of an agent at a size: its flame, or its initials, by the setting.
struct AgentFace: View {
  let name: String; let pair: CharacterPair?; let state: AgentState; let size: CGFloat
  var flameOnly = false                     // the main agent of a workspace keeps its flame
  var hovered = false; var poke = 0; var nudge = 0
  @AppStorage(AgentIcons.key) private var icons = AgentIcons.characters
}
extension View {
  /// The count on the top-trailing corner, above 0; else, in initials
  /// mode, the dot of a session that waits with no question.
  func cornerBadge(count: Int, waits: Bool) -> some View
}
/// The count of a tile or a tab: 16 tall, at least 16 wide, accent, white 10 bold.
struct CountBadge: View { let count: Int }
/// The 8 pt accent dot of a session that waits with no question.
struct WaitDot: View {}
struct AppSettings: View
```

  - `AgentFace` passes `look: false` to `AgentCharacter`.
  - `cornerBadge` is a `ViewModifier` in `AgentFace.swift` that reads the
    setting: with flames, the waiting pose shows a wait with no
    question, so no dot shows.
  - `AppSettings`: one pane, General, with "Agent icons:" as a radio
    group, Characters or Initials, `@AppStorage(AgentIcons.key)`,
    Characters by default.

- [ ] **Step 1: Write the failing test:**

```swift
@Test func initialsTakeTwoWordsOrTwoLetters() {
  #expect(initials(of: "Shop") == "SH")
  #expect(initials(of: "Clinic CRM") == "CC")
  #expect(initials(of: "Personal brand") == "PB")
  #expect(initials(of: "a") == "A")
  #expect(initials(of: "  ") == "")
}
```

- [ ] **Step 2:** It fails. **Step 3:** Implement. **Step 4:** It passes;
  Magos › Settings… (⌘,) opens the pane.
- [ ] **Step 5:** Commit `feat: draw an agent as its flame or its initials, by a setting`.

### Task 8: The rail

**Files:**
- Modify: `Workspaces/WorkspaceRail.swift` (rewritten), `Window/RunnersButton.swift`,
  `Workspaces/WorkspaceTileFace.swift` (a `size`; glyph or letter at 17
  semibold on the switcher)

**Interfaces:**
- Consumes: `WindowPlaces` (Task 5), `AgentFace`, `cornerBadge`
  (Task 7), `ThemeManifest.pair`/`mainPair` and `Workspace.slot(of:)`
  (Tasks 4, 6), `AgentStatus.of`.
- Produces: `struct WorkspaceRail: View` with
  `let workspaces: WorkspaceStore, store: SessionStore, agents: Agents, places: WindowPlaces, nudges: [RailItem: Int]`.
  The nudges of the tiles are by rail item, not by agent id: the main
  agent of a project has the id of the project, so one key for both
  would nudge the main agent's tab at a done of another agent.

The spec's *The grid* and *The rail* give every size; the canvas draws
them. What the spec leaves to this task:

- [ ] **Step 1:** The frame as spike 3 built it. Under the window
  buttons: the switcher at y 52, a hairline, the main tile, a hairline,
  the project tiles in a `ScrollView` (indicators hidden), a gap, the
  runners button.
- [ ] **Step 2:** The switcher is a pull-down `Menu` (indicator hidden,
  plain style) on `WorkspaceTileFace(size: 40, radius: 10)` with an
  8 pt chevron. Items: each workspace as a `Toggle` (its check), with
  `.badge(count)` above 0 and ⌃⌘1–9; "Other" while it exists; a
  divider; New Workspace… ⇧⌘N, hidden with no link, as the "+" of today
  (#81: the window shows no control that cannot be pressed). Help and
  accessibility label "Workspace: Work". With no workspace yet, no
  switcher. At "Other", the switcher shows the `tray` glyph on the grey
  of an unknown colour, and no tile shows under it.
- [ ] **Step 3:** The tiles. The main tile is a circle plate with the
  main agent's flame in `mainPair(color: workspace.color)`, in both
  icon modes; a project tile is a square plate with its main agent's
  face, by the setting. State: `AgentStatus.of` of the main agent's
  sessions, or of all sessions of the project. Count: open questions;
  not on the open project's tile; both through `cornerBadge` on the
  plate. Help "Work, the main agent · ⌘1",
  "Shop · ⌘2" (no key past ⌘9); accessibility label "Shop, 4 wait for
  you" or "Shop, waits for you". A click chooses the item
  (`places.choose(_:in:)`).
- [ ] **Step 4:** `RunnersButton`: 28 × 28, `desktopcomputer` in the
  secondary colour, no count. A dot only with no runner online (red) or
  no link (grey). Help and accessibility label: "No link to the core",
  "No Mac online", "1 Mac online", "2 Macs online". The popover stays.
- [ ] **Step 5:** Build; open the debug build against the live core: the
  rail shows the switcher, "Personal" and the runners. Commit
  `feat: put the switcher, the main agent and the projects on the rail`.

### Task 9: The tab row

**Files:**
- Create: `apps/mac/Sources/Magos/Window/AgentTabs.swift`

**Interfaces:**
- Consumes: as Task 8.
- Produces: `struct AgentTabs: View` with
  `let project: Project, workspace: Workspace, workspaces: WorkspaceStore, store: SessionStore, places: WindowPlaces, nudges: [UUID: Int]`
  (the nudges by agent id).
  The frame shows it only for a project with two agents or more.

*The tabs* of the spec gives the look; the board "Reference: the window
tabs of macOS 27" gives the colours. What it leaves to this task:

- [ ] **Step 1:** The row: the track from the bar's leading edge to 8
  before its trailing edge (x 98 to 872, as the canvas draws it),
  `padding(.bottom, 8)`, a hairline
  (`Divider`) at its foot. The pinned tab is 28 wide; the others share
  the rest, at least 112; tabs past the track are clipped (#108 scrolls
  them).
- [ ] **Step 2:** The colours come from system styles, as a segmented
  control takes them: the track a fill style (the one that measures
  nearest #EDEDED on a white window) with a 0.5 pt edge in
  `.separator`; the open tab `.background` in a capsule with the
  shadow of the canvas; closed names `.secondary`; separators
  `.separator`, 15 tall, only between two closed tabs; on hover, a fill
  style of about 5%. The walk measures the closed names on the track:
  under 4.5:1, they take `.primary` at the opacity that reaches it, in
  light and dark mode.
- [ ] **Step 3:** The content: the pinned tab shows its `AgentFace` at
  18 (the initials at 11 semibold), with `cornerBadge` (offset y −2);
  the others show the flame at 18 and the name (initials mode: the name
  only), with the `CountBadge`, or in initials mode the `WaitDot`, 6
  after the name. Help only on the pinned tab: "Shop, the main agent of
  the project"; the others show their name. Accessibility labels: "Shop,
  the main agent of the project, 2 wait for you", "Development, waits
  for you", or the name alone. A click calls
  `places.choose(agent, in: project)`.
- [ ] **Step 4:** Build. Commit `feat: show the agents of a project as tabs`.

### Task 10: The centre, the task page and the inspector

**Files:**
- Create: `apps/mac/Sources/Magos/Window/AgentPane.swift`
  (`AgentPane`, `TaskPage`)
- Create: `apps/mac/Sources/Magos/Window/AgentInspector.swift`
- Modify: `Sessions/SessionRow.swift`: two lines

**Interfaces:**
- Produces:

```swift
/// The centre of an agent: its character at 112 and its state line; at "Other", the tray glyph.
struct AgentPane: View { let pair: CharacterPair?; let status: AgentStatus?; var nudge = 0 }
/// The stand-in page of a task until #15.
struct TaskPage: View { let session: Session }
struct AgentInspector: View { let showsChat: Bool; let sessions: [Session]; @Binding var path: [Page] }
```

- [ ] **Step 1:** `AgentPane`: the character as `EmptyWorkspace` plays it
  (hover, poke, `look` on), with `nudge`; under it one line,
  `caption · line` (or the caption alone), in the secondary colour. With
  `status == nil` ("Other"): `tray` at 64 in the tertiary colour and
  "Tasks of no workspace".
- [ ] **Step 2:** `TaskPage`: the title as a heading, then label rows
  (`LabeledContent`): State, Harness, Model, Time, Last step. Time is
  the `time` view of today's `SessionRow`, moved here. While the session
  runs and its computer is not connected, the label of today's row
  shows under them: "Its computer is not connected", with
  `bolt.horizontal.circle`.
- [ ] **Step 3:** `SessionRow`: the title, and under it the state words
  of `stateWords` with a capital first letter, at 11, in the secondary
  colour, and in the accent colour for `.waiting`.
- [ ] **Step 4:** `AgentInspector`: a `ScrollView` with no top inset, so
  its first row stands at y 52 to 80 (spike 1). Chat (28 tall,
  `bubble.left`, lit while `path` is empty) when `showsChat`; then, when
  there are sessions, the heading Tasks and a `SessionRow` for each, the
  one in `path` lit. A click on Chat empties `path`; a click on a task
  sets `path = [.task(id)]`.
- [ ] **Step 5:** Build. Commit `feat: show an agent in the centre, its tasks in the inspector`.

### Task 11: The frame and the menus

**Files:**
- Modify: `Window/MainView.swift` (rewritten), `MagosApp.swift`,
  `Helper/CoreLink.swift`
- Delete: `Characters/AgentStrip.swift`, `Characters/AgentCard.swift`,
  `Sessions/SessionList.swift`; `AgentStatus.name`

**Interfaces:**
- Consumes: everything above.

- [ ] **Step 1:** `MainView`, in the order of spike 1, 3 and 4:
  `NavigationStack(path: $places.stacks[key, default: []])` with
  `AgentPane` and `.navigationDestination(for: Page.self)` → `TaskPage`;
  `.safeAreaBar(edge: .top)` with `AgentTabs` (two agents or more) and
  the `ContentBar` of today under it; `.safeAreaBar(edge: .leading)`
  with `WorkspaceRail`; `.inspector(isPresented:)` with
  `AgentInspector` and `inspectorColumnWidth(min: 220, ideal: 260, max: 360)`,
  shown by `@SceneStorage("inspectorShown")`, true at the first start,
  so the system keeps it for each window; a
  `ToolbarItem(placement: .primaryAction)` toggle, `sidebar.trailing`,
  help "Hide Inspector" or "Show Inspector". `.navigationTitle`: the
  workspace's name at its main agent, the project's in a project,
  "Other". `.frame(minWidth: 700, minHeight: 320)`. `AgentPane` takes
  `.id(agent id)`, so another agent loads in its own pose. The loading
  and connection states of today stay in the centre until the first
  welcome, with no switcher, tile or tab.
- [ ] **Step 2:** The movement: `.onChange(of: store.requestedSession?.id, initial: true)`
  and `.onChange(of: workspaces.selectRequest)` call `places.follow()`.
  `.onReceive(store.finished)`: when the session's place is the shown
  one, add 1 to `nudges` (`[UUID: Int]`) at its agent's id, and to
  `tileNudges` (`[RailItem: Int]`) at its rail item.
- [ ] **Step 3:** `MagosApp`: `.windowToolbarStyle(.unified)` (the title
  shows); `InspectorCommands()`; a Go menu: Back ⌘[ (dimmed on an empty
  stack), Main Agent ⌘1, each project by name ⌘2–9, a divider, and a
  Workspace submenu: each workspace with ⌃⌘1–9 and a check on the open
  one, and "Other" while it exists. No count and no New Workspace…
  there: File › New Workspace… ⇧⌘N stays, and two items may not share
  a key. The View items of each workspace go.
- [ ] **Step 4:** `CoreLink`: in `#if DEBUG` only, the folder of the
  core, and the path of its log in the message of `:211`, from
  `MAGOS_CORE_DATA` when it is set.
- [ ] **Step 5:** Delete the three files and `AgentStatus.name`; fix
  what breaks. `swift format --in-place --recursive apps/mac/Package.swift apps/mac/Sources apps/mac/Tests`;
  `make check-mac` passes.
- [ ] **Step 6:** Commit `feat: build the window of three levels`.

### Task 12: The documents

**Files:** as the spec's *Documents that change* names them:
`docs/pdr/0026-main-window.md`, `0023-agent-look.md`,
`0024-projects-and-agents.md`, `0007-agents.md`,
`docs/adr/0007-themes.md`, `docs/adr/0013-how-the-mac-app-plays-the-agents-rive-characters.md`,
`docs/ARCHITECTURE.md`, `apps/mac/AGENTS.md`, `README.md`.

- [ ] **Step 1:** Write each change that the spec's list gives, and
  nothing else. A PDR changes by `craft:product`'s `store.md`; an ADR
  by `craft:architecture`'s *A changed ADR*.
- [ ] **Step 2:** Send one subagent the branch's diff and these files
  ("Docs move with the change"); fix each false passage it returns.
- [ ] **Step 3:** Commit `docs: describe the window of three levels`.

### Task 13: The walk

The spec's *The walk* gives what it checks. This task makes the scratch
core and runs it.

- [ ] **Step 1:** In the scratchpad, not the repository: start
  `magos serve --data <dir>/core` and
  `MAGOS_SCRIPT_HARNESS=1 magos servo --data <dir>/servo --core <dir>/core/magos.sock`.
  A script sends `addWorkspace` twice and `addProject` twice to the
  socket (protocol v1, one JSON object a line), inserts two more agents
  of one project into the `agents` table of `<dir>/core/core.db` with
  `sqlite3` (`main = 0`), and dispatches four sessions of the harness
  `script`: one that asks a question, one that ends its turn with none,
  one that works (a long `tool` step), and one that ends. A dispatch
  always takes the main agent of its place (`commands.go:121-128`), so
  the script then stops the core, sets the `agent` of one `Dispatched`
  entry in the table `log` to an added agent with `json_set`, removes
  it from the ended one with `json_remove` (the old session with no
  agent), and starts the core again. The Servo keeps running, so the
  working session is not lost.
- [ ] **Step 2:** Run the unbundled debug build with
  `MAGOS_CORE_DATA=<dir>/core`. Walk each point of *The walk*, plus
  Review Focus 4 with nine projects, and the grid against the canvas
  (`screencapture -l`, then measure).
- [ ] **Step 3:** Read the CPU at rest and while the pointer moves
  (`top -pid` or `xctrace`), all characters on screen: 0% at rest.
- [ ] **Step 4:** Fix what the walk finds, each fix its own commit, and
  write the walk's result for the pull request.
