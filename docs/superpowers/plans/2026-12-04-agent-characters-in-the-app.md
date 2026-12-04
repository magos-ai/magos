# The agents' Rive characters in the Mac app: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The Mac app plays the built-in theme's Rive flame in the
toolbar, the agent's card and the empty workspace, in place of the still
SwiftUI stand-in, driven by the state of the workspace's sessions.

**Architecture:** RiveRuntime 6.31.0 (rive-ios, MIT) through its
Concurrency API. One `File` of the built-in theme on one `Worker`, loaded
when the window first opens and kept. Each character makes its own artboard,
state machine and view model instance, sets the values, binds them, and
only then shows `RiveUIViewRepresentable`. The view pauses on
`settledStream()` and wakes before each value. The theme's two files reach
the app as SwiftPM resources through links to `themes/flame/`.

**Tech Stack:** Swift 6.4, SwiftUI and AppKit on macOS 27, SwiftPM,
RiveRuntime 6.31.0, Swift Testing, Make.

**Spec:** `docs/superpowers/specs/2026-12-04-agent-characters-in-the-app-design.md`

## Global Constraints

- rive-ios from `https://github.com/rive-app/rive-ios`, `exact: "6.31.0"`,
  the product `RiveRuntime`, for the target `Magos` only.
  `apps/mac/Package.resolved` is committed.
- Contract 1: the artboard `Agent`, its default state machine, the default
  instance of the view model `Agent`, with `color`, `onColor`, `detail`,
  `state`, `reduceMotion`, `nudge`, `lookX`, `lookY`, `hovered`, `poke`.
- The eight states: `idle`, `working`, `waiting`, `prOpen`, `merged`,
  `failed`, `stuck`, `off`. The six details: `one`, `crown`, `twin`,
  `curl`, `ember`, `blaze`.
- Slot 1, the agent Development: `order[1]` of the manifest, `["one",
  "blue"]`; `blue` is `#3D7BF0`, its `on` is `#FFFFFF`.
- Sizes: the toolbar 36, the card 18, the empty workspace 112. Nothing
  reflows while a character loads.
- The look: (pointer − the character's centre) / 240, in points, y down,
  each axis clamped to −1…1; 0, 0 when the pointer is outside the window.
- No CPU at rest: a view pauses on each `settledStream()` event; if a pose
  ever disagrees with its state, the pose wins and the pause waits.
- Motion only on a trigger: a load, a switch of the workspace and an open
  of the window play nothing.
- The layout rules of `apps/mac/AGENTS.md`; `swift format lint --strict`
  passes. Code, comments and commits in English; no `Co-Authored-By`.
- Run the gate as `PATH=$HOME/go/bin:$PATH make check`.

## Review Focus

1. The state changes while a character loads (0.03 to 0.17 s): the
   character ends in the latest state, not in the one it was made with.
   Pinned in Task 4, step 4, and the walk of Task 6.
2. A switch of the workspace whose agent has another state: the new
   character loads in its pose, with no cycle. Pinned by `.id` in Task 4
   and the walk of Task 6.
3. The pointer outside the window, or a pointer far away: the look is
   0, 0, or clamped at ±1. Pinned by `PointerTests` in Task 4.
4. The theme's file is missing from the bundle: an init that throws, an
   empty place at its size, one log line, no crash. Pinned by
   `aThemeWithoutItsFilesThrows` in Task 3.
5. A session that ends `done` in a workspace that the window does not
   show: no nudge, also when the person switches to it later. Pinned by
   `finishedHoldsOnlyLiveDone` in Task 2 and the check in `MainView`
   (Task 4, step 5).

---

### Task 1: The state of the agent

**Files:**
- Modify: `apps/mac/Sources/Magos/Characters/WorkspaceAgent.swift`
- Modify: `apps/mac/Sources/Magos/Characters/Flame.swift` (until Task 4
  deletes it)
- Modify: `apps/mac/Sources/Magos/Characters/AgentStrip.swift:45`,
  `AgentCard.swift:10,15`, `apps/mac/Sources/Magos/Window/MainView.swift:148`,
  `apps/mac/Tests/MagosTests/FlameTests.swift:32` (the label `state:`)
- Test: `apps/mac/Tests/MagosTests/WorkspaceAgentTests.swift`

**Interfaces:**
- Produces: `enum AgentState: String, CaseIterable { case idle, working,
  waiting, prOpen, merged, failed, stuck, off }` in `WorkspaceAgent.swift`;
  `WorkspaceAgent.state: AgentState` in place of `pose: FlamePose`.

- [ ] **Step 1: Write the failing tests.** In `WorkspaceAgentTests.swift`,
  rename `.pose` to `.state` in the existing tests, and add:

```swift
@Test func aFailedOrLostLastSessionIsFailed() {
  let failed = agent([session(.failed, title: "Deploy", endedAt: 2000)])
  #expect(failed.state == .failed)
  #expect(failed.caption == "Failed")
  #expect(failed.line == "Deploy")
  #expect(failed.ended == Date(timeIntervalSince1970: 2))
  #expect(agent([session(.lost, endedAt: 2000)]).state == .failed)
  #expect(agent([session(.lost, endedAt: 2000)]).caption == "Lost")
}

@Test func doneAndCancelledAreFree() {
  #expect(agent([session(.done, endedAt: 1000)]).state == .idle)
  #expect(agent([session(.cancelled, endedAt: 1000)]).state == .idle)
}

@Test func liveAndOfflineBeatAFailedSession() {
  let failed = session(.failed, endedAt: 2000)
  #expect(agent([session(.working), failed]).state == .working)
  #expect(agent([session(.waiting), failed]).state == .waiting)
  #expect(agent([failed], online: 0).state == .off)
}

/// The order of `sessions` is by the start; the session that ended last
/// decides.
@Test func theSessionThatEndedLastDecides() {
  let newerDone = session(.done, title: "Newer", endedAt: 1000)
  let olderFailed = session(.failed, title: "Older", endedAt: 2000)
  #expect(agent([newerDone, olderFailed]).state == .failed)
  #expect(agent([newerDone, olderFailed]).line == "Older")
  let olderDone = session(.done, title: "Older", endedAt: 3000)
  #expect(agent([newerDone, olderDone]).line == "Older")
}
```

- [ ] **Step 2: Run them to see them fail.**
  Run: `DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer swift test --package-path apps/mac --filter WorkspaceAgentTests`
  Expected: build error, no member `state`.

- [ ] **Step 3: Implement.** `AgentState` with the key as raw value. In
  `WorkspaceAgent.of`, after the runner row, take the ended session with
  the greatest `endedAt` (`max(by:)` over the ended ones; `nil` sorts
  first); its status `failed` or `lost` gives `.failed` with the caption
  "Failed" or "Lost", else `.idle` "Free"; both with its title and end
  time. Update the doc comment of `of`. `Flame` takes `state: AgentState`
  for now: `.waiting`, `.working` and `.off` draw as today, every other
  state as `idle`. `AgentCard` compares `agent.state == .waiting`.

- [ ] **Step 4: Run the tests to see them pass.** The command of step 2.
  Expected: all `WorkspaceAgentTests` pass, the old ones too.

- [ ] **Step 5: Commit.** `feat(mac): show a failed or lost last session as the agent's failed state (#19)`

### Task 2: The finish of a session

**Files:**
- Modify: `apps/mac/Sources/Magos/Sessions/SessionStore.swift:45-58`
- Test: `apps/mac/Tests/MagosTests/SessionStoreTests.swift`

**Interfaces:**
- Produces: `@Published private(set) var finished: LogEntry?` on
  `SessionStore`: the last entry of `take` whose body is `.ended` with the
  outcome `.done`. `replace` never sets it.

- [ ] **Step 1: Write the failing test.**

```swift
@MainActor
@Test func finishedHoldsOnlyLiveDone() {
  func session(_ status: Status) -> Session {
    Session(
      id: UUID(), servo: UUID(), harness: "claude", status: status, connected: true,
      questions: [], lastStep: nil, title: "T", model: nil, startedAt: 0,
      endedAt: status == .done ? 1 : nil, workspace: nil)
  }
  let (a, b) = (session(.working), session(.working))
  let store = SessionStore()
  // A welcome with a done session is no finish.
  store.replace(Overview(sessions: [session(.done), a, b]), stored: 1, servos: [])
  #expect(store.finished == nil)
  // An entry that ends a session failed is no finish.
  #expect(store.take(LogEntry(seq: 2, at: 2, servo: nil, session: a.id,
    body: .ended(Ended(outcome: .failed, text: "")))))
  #expect(store.finished == nil)
  let done = LogEntry(seq: 3, at: 3, servo: nil, session: b.id,
    body: .ended(Ended(outcome: .done, text: "")))
  #expect(store.take(done))
  #expect(store.finished == done)
}
```

- [ ] **Step 2: Run it to see it fail.** `--filter SessionStoreTests`.
  Expected: no member `finished`.
- [ ] **Step 3: Implement** in `take`, after the fold: when `entry.body`
  is `.ended` with `.done`, `finished = entry`.
- [ ] **Step 4: Run the tests to see them pass.**
- [ ] **Step 5: Commit.** `feat(mac): note the live finish of a session (#19)`

### Task 3: The runtime and the theme in the build

**Files:**
- Modify: `apps/mac/Package.swift`
- Create: `apps/mac/Package.resolved` (by SwiftPM)
- Create: links `apps/mac/Sources/Magos/Characters/flame/manifest.json`
  → `../../../../../../themes/flame/manifest.json`, and
  `…/flame/characters.riv` → `../../../../../../themes/flame/characters.riv`
- Create: `apps/mac/Sources/Magos/Characters/CharacterTheme.swift`
- Modify: `Makefile` (`check-mac`)
- Test: `apps/mac/Tests/MagosTests/CharacterThemeTests.swift`

**Interfaces:**
- Produces, in `CharacterTheme.swift`:
  - `struct ThemeManifest: Decodable` with `contract: Int`,
    `palette: [Colour]` (`key`, `hex`, `on`), `order: [[String]]`;
    `static func builtIn(_ bundle: Bundle = .module) throws -> ThemeManifest`;
    `func pair(_ slot: Int) -> CharacterPair?`.
  - `struct CharacterPair: Equatable { let detail: String; let color: String; let onColor: String }`,
    the colours as `#RRGGBB`.
  - `func argb(_ hex: String) -> UInt32`: `#3D7BF0` → `0xFF3D7BF0`.
  - `@MainActor final class CharacterTheme` with `let file: File`,
    `static let slot1: CharacterPair?` (the built-in manifest, read at
    first use), `static let shared: Task<CharacterTheme?, Never>` (the
    built-in theme on a new `Worker`, started at its first read, which
    `MainView` makes when the window first opens; on an error it
    writes one line to `Logger(subsystem: "dev.kalinichenko.magos",
    category: "characters")` and gives `nil`),
    `init(worker: Worker, bundle: Bundle = .module) async throws`, and
    `func character(_ values: CharacterValues) async throws -> CharacterParts`.
  - `struct CharacterValues: Equatable { var state: AgentState; var pair: CharacterPair; var reduceMotion: Bool; var look: CGPoint; var hovered: Bool }`.
  - `@MainActor final class CharacterParts` with `let rive: Rive`,
    `let stateMachine: StateMachine`, `let model: ViewModelInstance`,
    `func set(_ values: CharacterValues, from old: CharacterValues?)` (sets
    each property that differs, all when `old` is `nil`) and
    `func fire(_ trigger: String)`.

- [ ] **Step 1: The dependency, the rpath and the resources.** In
  `Package.swift`: `.package(url: "https://github.com/rive-app/rive-ios", exact: "6.31.0")`;
  the target `Magos` takes `.product(name: "RiveRuntime", package: "rive-ios")`,
  `resources: [.copy("Characters/flame/manifest.json"), .copy("Characters/flame/characters.riv")]`
  (each link named on its own: a copied folder keeps dangling links), and
  `linkerSettings: [.unsafeFlags(["-Xlinker", "-rpath", "-Xlinker", "@executable_path", "-Xlinker", "-rpath", "-Xlinker", "@executable_path/../Frameworks"])]`.
  Make the two links with `ln -s`. Run `swift build --package-path apps/mac`.
  Expected: it builds and writes `apps/mac/Package.resolved` with
  rive-ios at 6.31.0.

- [ ] **Step 2: Write the failing tests.** Gate each test that makes a
  `Worker` with `.enabled(if: MTLCreateSystemDefaultDevice() != nil, "no Metal device: the Rive runtime cannot run here")`.

```swift
@Test func theManifestGivesSlotOne() throws {
  let manifest = try ThemeManifest.builtIn()
  #expect(manifest.contract == 1)
  #expect(manifest.pair(1) == CharacterPair(detail: "one", color: "#3D7BF0", onColor: "#FFFFFF"))
  #expect(argb("#3D7BF0") == 0xFF3D7BF0)
}

@MainActor @Test(.enabled(if: …)) func theBuiltInThemeKeepsContract1() async throws {
  let theme = try await CharacterTheme(worker: Worker())
  #expect(try await theme.file.getArtboardNames().contains("Agent"))
  let names = Set(try await theme.file.getProperties(of: "Agent").map(\.name))
  #expect(names.isSuperset(of: ["color", "onColor", "detail", "state", "reduceMotion",
    "nudge", "lookX", "lookY", "hovered", "poke"]))
  let enums = try await theme.file.getViewModelEnums().map { Set($0.values) }
  #expect(enums.contains(Set(AgentState.allCases.map(\.rawValue))))
  #expect(enums.contains(["one", "crown", "twin", "curl", "ember", "blaze"]))
}

@MainActor @Test(.enabled(if: …)) func theValuesAreSetBeforeTheFirstFrame() async throws {
  let theme = try await CharacterTheme(worker: Worker())
  let parts = try await theme.character(CharacterValues(
    state: .waiting, pair: CharacterTheme.slot1!, reduceMotion: true, look: .zero, hovered: false))
  #expect(try await parts.model.value(of: EnumProperty(path: "state")) == "waiting")
  #expect(try await parts.model.value(of: BoolProperty(path: "reduceMotion")) == true)
  #expect(try await parts.model.value(of: EnumProperty(path: "detail")) == "one")
  #expect(try await parts.model.value(of: ColorProperty(path: "color")).argbValue == 0xFF3D7BF0)
  #expect(try await parts.model.value(of: ColorProperty(path: "onColor")).argbValue == 0xFFFFFFFF)
}

@MainActor @Test(.enabled(if: …)) func aThemeWithoutItsFilesThrows() async throws {
  await #expect(throws: (any Error).self) {
    try await CharacterTheme(worker: Worker(), bundle: Bundle(for: BundleProbe.self))
  }
}
```

  `BundleProbe` is an empty class in the test file: its bundle is the
  test bundle, which holds no theme.

- [ ] **Step 3: Run them to see them fail.** `--filter CharacterThemeTests`.
  Expected: build error, no `ThemeManifest`.

- [ ] **Step 4: Implement `CharacterTheme.swift`.** The init reads the
  manifest first, so a missing file throws before the runtime is touched;
  it then loads `characters.riv` with `File(source: .data(…), worker:)`.
  `character(_:)` makes the artboard `Agent`, its state machine, and the
  instance `.viewModelDefault(from: .artboardDefault(artboard))`; sets all
  values (`set(values, from: nil)`); binds with
  `bindViewModelInstances(main:)`; and makes `Rive(file:artboard:stateMachine:)`,
  whose default background is clear. `RiveRuntime.Color` clashes with
  `SwiftUI.Color`: qualify it.

- [ ] **Step 5: Run the tests to see them pass.** Expected: four pass on
  this Mac; with no Metal device, the three gated ones (the two of the
  spec and the missing-file test) report as skipped with the reason.

- [ ] **Step 6: The gate.** In `check-mac`, build with
  `--only-use-versions-from-resolved-file`, and after the build fail when
  the executable lacks an rpath:

```make
	@bin=$$(swift build --package-path apps/mac --show-bin-path); \
	  rpaths=$$(otool -l "$$bin/Magos" | grep -A2 LC_RPATH); \
	  for p in '@executable_path ' '@executable_path/../Frameworks '; do \
	    echo "$$rpaths" | grep -qF "path $$p(offset" || \
	      { echo "apps/mac: the executable lacks the rpath $$p"; exit 1; }; done
```

  Run: `PATH=$HOME/go/bin:$PATH make check-mac`. Expected: passes. Then
  drop one rpath flag from `Package.swift`, run it again, see
  "lacks the rpath", and put the flag back.

- [ ] **Step 7: Commit.** `feat(mac): load the built-in theme in the Rive runtime (#19)`
  with `Package.swift`, `Package.resolved`, the links, the file, the test
  and the `Makefile`.

### Task 4: The character in the three places

**Files:**
- Create: `apps/mac/Sources/Magos/Characters/AgentCharacter.swift`
- Create: `apps/mac/Sources/Magos/Characters/Pointer.swift`
- Modify: `AgentStrip.swift`, `AgentCard.swift`, `Window/MainView.swift`
- Delete: `Characters/Flame.swift`, `Tests/MagosTests/FlameTests.swift`
- Test: `apps/mac/Tests/MagosTests/PointerTests.swift`

**Interfaces:**
- Consumes: Task 1's `AgentState`, Task 2's `SessionStore.finished`,
  Task 3's `CharacterTheme`, `CharacterValues`, `CharacterParts`.
- Produces:
  - `@Observable @MainActor final class Pointer { var location: CGPoint? }`,
    the pointer in the window in SwiftUI's `.global` space, `nil` outside;
    `static func look(_ pointer: CGPoint?, from centre: CGPoint) -> CGPoint`.
  - `struct PointerTracking: NSViewRepresentable`, which feeds a `Pointer`.
  - `struct AgentCharacter: View` with `init(state: AgentState, size: CGFloat, look: Bool = true, hovered: Bool = false, poke: Int = 0, nudge: Int = 0)`;
    with `look` false the look stays 0, 0 (a place may leave out all four
    inputs of the pointer, as the thread of #15 may); each change of
    `poke` or `nudge` fires that trigger once.

- [ ] **Step 1: Write the failing test.**

```swift
@Test func theLookIsTheOffsetOver240Clamped() {
  let centre = CGPoint(x: 100, y: 100)
  #expect(Pointer.look(CGPoint(x: 220, y: 40), from: centre) == CGPoint(x: 0.5, y: -0.25))
  #expect(Pointer.look(CGPoint(x: 1000, y: -1000), from: centre) == CGPoint(x: 1, y: -1))
  #expect(Pointer.look(nil, from: centre) == .zero)
}
```

- [ ] **Step 2: Run it to see it fail.** `--filter PointerTests`.

- [ ] **Step 3: Implement `Pointer.swift`.** `PointerTracking` adds one
  `NSTrackingArea` with `[.mouseMoved, .mouseEnteredAndExited,
  .activeAlways, .inVisibleRect]` to the frame view of its window
  (`window.contentView?.superview`), so that the toolbar is covered and the
  window needs not be key; it removes it when it leaves the window. A move
  sets `location` to `window.contentView!.convert(event.locationInWindow, from: nil)`,
  the space of the `.global` frames that `AgentButton` already uses; an
  exit sets `nil`.

- [ ] **Step 4: Implement `AgentCharacter.swift`.** A frame of
  `size × size`, empty until the parts exist. In `.task`: await
  `CharacterTheme.shared.value`; on `nil` stay empty. Else make the parts
  with the current values (`state`, `CharacterTheme.slot1`,
  `accessibilityReduceMotion`, the look from `Pointer` in the environment
  and the view's `.global` centre, `hovered`); then, if the values changed
  during the load, `set(new, from: made)`; show
  `RiveUIViewRepresentable(rive:delegate:).paused(paused)` with
  `.allowsHitTesting(false)`; then `for await _ in stateMachine.settledStream() { paused = true }`.
  Each later change of a value: `paused = false`, then `set(new, from: old)`;
  each change of `poke` or `nudge`: `paused = false`, then `fire`. The
  delegate writes one line per error to the same `Logger`.
  `.accessibilityHidden(true)`, as `Flame` had.

- [ ] **Step 5: Put it in the places, and delete `Flame`.**
  - `AgentButton`: `AgentCharacter(state:size: 36, hovered: hovering, poke: poke, nudge: nudge)`,
    the grow and lift stay; the empty action becomes `poke += 1`.
    `AgentStrip` and `AgentButton` take `nudge: Int`.
  - `AgentCard`: `AgentCharacter(state:size: 18)`; the waiting caption
    takes `CharacterTheme.slot1`'s colour, `.secondary` when it is `nil`.
  - `EmptyWorkspace`: `AgentCharacter(state:size: 112, hovered:poke:)`,
    with its own `onHover` and `onTapGesture`.
  - `MainView`: `@State private var pointer = Pointer()`, `.background(PointerTracking(pointer: pointer))`,
    and `.environment(pointer)` outermost, so that the toolbar and the
    card overlay read it too. A `.task` reads `CharacterTheme.shared`, so
    that the theme starts to load when the window first opens, before the
    first welcome shows a character. `@State private var nudge = 0`; on
    `.onChange(of: store.finished)` (not `initial`), `nudge += 1` only when
    `workspaces.place(of:)` of that session equals `shown`. `.id(shown)`
    on `AgentStrip` and on `EmptyWorkspace`.
  - Delete `Flame.swift` and `FlameTests.swift`.

- [ ] **Step 6: Run the tests and the build.**
  Run: `PATH=$HOME/go/bin:$PATH make check-mac`. Expected: passes, with no
  reference to `Flame` left (`grep -rn "Flame\b\|FlamePose" apps/mac` is
  empty).

- [ ] **Step 7: Run it once.** `swift build --package-path apps/mac`, then
  start `$(swift build --package-path apps/mac --show-bin-path)/Magos`.
  Expected: it starts (no `Library not loaded`), and the toolbar shows
  the flame. Quit it.

- [ ] **Step 8: Commit.** `feat(mac): play the agent's Rive character in the toolbar, the card and the empty workspace (#19)`

### Task 5: The bundle of `make app`

**Files:**
- Modify: `Makefile` (`app`)

- [ ] **Step 1: Change `app`.** Build with
  `--only-use-versions-from-resolved-file`. Make
  `Contents/Frameworks` and `Contents/Resources`. From the release bin
  path (`--show-bin-path`), copy each `*.framework` into
  `Contents/Frameworks` and each `*.bundle` into `Contents/Resources`
  with `cp -R` (it keeps the links inside a framework); stop with a line
  when `Contents/Resources/Magos_Magos.bundle` is missing. Copy
  `apps/mac/.build/checkouts/rive-ios/LICENSE` to
  `Contents/Resources/LICENSE-rive-ios`. Sign each framework with the
  flags of the helper, before the app.

- [ ] **Step 2: Check the bundle without opening it** (the owner's
  choice: opening an ad-hoc copy registers the core and the Servo to it).
  Run: `PATH=$HOME/go/bin:$PATH make app IDENTITY=-`, then
  `ls apps/mac/.build/Magos.app/Contents/Frameworks apps/mac/.build/Magos.app/Contents/Resources`,
  `otool -l apps/mac/.build/Magos.app/Contents/MacOS/Magos | grep -A2 LC_RPATH`,
  `codesign --verify --deep --strict apps/mac/.build/Magos.app`.
  Expected: `RiveRuntime.framework`; `Magos_Magos.bundle` holding
  `manifest.json` and `characters.riv` as real files (`ls -l`, no `->`);
  `LICENSE-rive-ios`; both rpaths; the verify prints nothing.

- [ ] **Step 3: Commit.** `feat(mac): put the Rive framework and the theme into Magos.app (#19)`

### Task 6: The walk

The walk of `craft:review-loop` (`walk.md`) on the unbundled debug build,
as `mac-walk-on-this-mac` does it: `screencapture -l <window id>` and a
pixel diff of frames. This walk is that step of the review; it runs once.

- [ ] **Step 1: The places.** The toolbar (36), the card (18) and the
  empty workspace (112) against the numbers of the approved window mockup
  of #81, in the theme's blue; the button still grows by 1.2 and lifts by
  3 with the Rive view inside it, and the card opens after 0.3 s.
- [ ] **Step 2: The motion.** At the open of the window: 0 changed pixels
  from 0.1 s to 1.5 s. Stop the Servo, then start it (`idle` → `off` →
  `idle`): one cycle, then 0 changed pixels. Switch the workspace: 0
  changed pixels after the first frame. With Reduce Motion on (System
  Settings, or `defaults write com.apple.universalaccess reduceMotion -bool true`),
  the same change happens in one step.
- [ ] **Step 3: The cost.** The window at rest for 10 s: `ps -o %cpu`
  about 0. The app's footprint (`footprint <pid>`), as ADR 0001 measured
  its 20.0 to 21.0 MiB, before and after the window opened; the numbers
  go into the new ADR in Task 7.
- [ ] **Step 4: Ask the owner** for what needs a hand on the pointer
  here (this Mac gives no Accessibility to post events): the eyes follow
  the pointer over the toolbar and the content, also with another app in
  front; the perk under the pointer on the button and the empty flame; a
  click pokes; a finish nudges once. The owner does this in the signed
  `make app` before the merge, with the open that Task 5 left to them.

### Task 7: The documents

Load `craft:architecture` (`adrs.md`) before the ADRs, and `craft:product`
(`store.md`) before the PDRs.

**Files:**
- Create: `docs/adr/0012-how-the-mac-app-plays-the-agents-rive-characters.md`,
  "How the Mac app plays the agents' Rive characters", `accepted`: the
  runtime and its exact pin, `Package.resolved`, the Concurrency API, one
  `Worker` for the app and one `File` for each theme, the pause at rest,
  the rpath, the resources through links, the framework and the bundle in
  the app, the licence (the full notices wait for #33), the memory and CPU
  of Task 6. Consequences: the app runs the committed `.riv` in a runtime
  that runs scripts, so a move of the pin is also a read for security, and
  the walk of Task 6 runs again at each move. When #15 merged an ADR 0012
  first, take the next number.
- Modify: `docs/adr/0007-themes.md`, as *A changed ADR* says, with a line
  in its log for each change: *Context* (lines 14–19) says that the app
  plays the characters in the toolbar, the card and the empty workspace,
  and in the thread with #15; the app reads two files of a theme until
  `strings.json` comes with #93 (lines 50–52); the refusal of a theme from
  outside is #93 (line 64); `swift test` on macOS loads the committed
  `characters.riv` where it has a Metal device (lines 126–127, 135–137).
- Modify: `docs/pdr/0023-agent-look.md`: the install and removal of themes
  is #93 (line 41); the map of the owner joins *Decision*, with the row
  "the session that ended last by its end time"; the line under *Got in
  the way* (line 83) is answered.
- Modify: `docs/pdr/0005-extensions.md:20`: #19 → #93.
- Modify: `docs/ARCHITECTURE.md`: the bird's-eye view (lines 32–34)
  says that the app plays the built-in theme; the codemap (lines 58–61)
  says that `Characters/` plays the Rive characters
  (`AgentCharacter.swift`, `CharacterTheme.swift`, `Pointer.swift`); the
  app depends on `MagosProtocol` and RiveRuntime, ADR 0012 (lines 67–68).
- Modify: `README.md:38-39, 54-55`: the still flame becomes the Rive
  flame; themes from outside are #93.
- Modify: `apps/mac/AGENTS.md`: `make app` puts `RiveRuntime.framework`,
  `Magos_Magos.bundle` and `LICENSE-rive-ios` into the bundle; the first
  build needs the network; to move the pin of the runtime, read its
  release notes from the pinned version, run the walk again, and commit
  `Package.resolved`.
- Modify: `themes/AGENTS.md`: a rename of `manifest.json` or
  `characters.riv` breaks the build of `apps/mac` (its links).

- [ ] **Step 1: Write the changes above.**
- [ ] **Step 2: Check the links of the docs** with a subagent, as *Docs
  move with the change* says: it gets the branch's diff and returns each
  false passage as `file:line`; fix each.
- [ ] **Step 3: Run the gate.** `PATH=$HOME/go/bin:$PATH make check`.
  Expected: passes; on this Mac the theme test runs if the Rive CLI is
  installed, else it says that it skipped.
- [ ] **Step 4: Commit.** `docs: record how the Mac app plays the agents' Rive characters (#19)`
- [ ] **Step 5: After the first push** (in `craft:review-loop`), read the
  log of `make check-mac` of the macOS run: the three tests of Task 3 ran,
  or said that they skipped. Write which into ADR 0012, and into
  `apps/mac/AGENTS.md` when they skip there.
