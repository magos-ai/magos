# The appearance in Settings, a flat rail and a softer glyph: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Part 1 of the spec, issue #136: the pane Appearance in Settings
with Auto, Light and Dark; the rail as a flat grey column with faces of
60 pt and a grey plate on the open tile; the glyph on a light workspace
tile in a dark tone of the tile's colour.

**Architecture:** View code of the Mac app only. A small `AppAppearance`
enum beside `AppSettings` sets `NSApp.appearance`, at the launch and at
each change. The rail drops its glass for a fill and a hairline; one
`TilePlate` view marks the open tile on the rail and the picked shape in
the sheet of a new project. `WorkspaceLook.onHex` computes the tone.

**Tech Stack:** SwiftUI and AppKit on macOS 27, Swift 6.4, swift-testing.

**Spec:** `docs/superpowers/specs/2026-12-18-appearance-and-flat-rail-design.md`,
part 1. Part 2, the text size, is #137 and not in this plan.

## Global Constraints

- The work is in the worktree of `feat/136-appearance-and-flat-rail`. The
  main checkout holds a throwaway spike (`spike…` keys of `@AppStorage`):
  copy nothing from it. This plan starts from `HEAD`.
- The settings are local to the Mac, in `@AppStorage` (#77).
- Colours of the rail: the label colour (`Color.primary`) at 4% for the
  column; the plate at 9% light and 14% dark when open, 5% light and 8%
  dark under the pointer, 0 else.
- Sizes: the rail 90 pt wide; the switcher 52 pt from the window's top;
  the hairline under the switcher 20 pt under it; faces 60 pt; tile rows
  60 pt; the plate 54 pt, radius 12, continuous.
- No press and no hover moves a row (#177).
- `swift format lint --strict` passes: format with
  `swift format --in-place --recursive apps/mac/Package.swift apps/mac/Sources apps/mac/Tests`.
- Commit messages: `type: sentence`, no `Co-Authored-By:`.

## Review Focus

1. Initials mode (Agent icons: Initials): the 40 pt colour plate with
   letters inside the 54 pt grey plate of the open tile reads as one
   tile, in light and dark. Walk step in Task 2.
2. Increase Contrast on: only the open tile's plate gets the ring; a
   hovered tile does not. Walk step in Task 2.
3. Dark, then Auto: Auto gives the appearance back to macOS (`nil`),
   also for the Settings window and the tray's menu. Test and walk step
   in Task 1.
4. A stored appearance that is no case (an old or hand-written value):
   the app starts in Auto. Test in Task 1.
5. A long list of projects scrolls in the rail: the badge of the first
   tile and the plates stay whole at the column's edges. Walk step in
   Task 2.

---

### Task 1: The pane Appearance, with Auto, Light and Dark

**Files:**
- Modify: `apps/mac/Sources/Magos/Settings/AppSettings.swift`
- Modify: `apps/mac/Sources/Magos/AppDelegate.swift:22-27`
- Test: `apps/mac/Tests/MagosTests/AppSettingsTests.swift` (new)

**Interfaces:**
- Produces: `enum AppAppearance: String, CaseIterable { case auto, light, dark }`
  in `AppSettings.swift`, with `static let key = "appearance"`,
  `var appearance: NSAppearance?` and
  `static func stored(in defaults: UserDefaults = .standard) -> AppAppearance`.

- [ ] **Step 1: Write the failing tests**

```swift
import AppKit
import Testing

@testable import Magos

/// Auto gives the appearance back to macOS; Light and Dark set it.
@Test func appearanceSetsTheAppsAppearance() {
  #expect(AppAppearance.auto.appearance == nil)
  #expect(AppAppearance.light.appearance?.name == .aqua)
  #expect(AppAppearance.dark.appearance?.name == .darkAqua)
}

/// No value, or one that is no case, starts the app in Auto.
@Test func storedAppearanceFallsBackToAuto() {
  let defaults = MemoryDefaults()
  #expect(AppAppearance.stored(in: defaults) == .auto)
  defaults.set("sepia", forKey: AppAppearance.key)
  #expect(AppAppearance.stored(in: defaults) == .auto)
  defaults.set("dark", forKey: AppAppearance.key)
  #expect(AppAppearance.stored(in: defaults) == .dark)
}
```

- [ ] **Step 2: Run them to see them fail**

Run: `swift test --package-path apps/mac --filter 'appearanceSetsTheAppsAppearance|storedAppearanceFallsBackToAuto'`
Expected: FAIL, "cannot find 'AppAppearance' in scope".

- [ ] **Step 3: Write `AppAppearance` in `AppSettings.swift`**

After `AppSettings`. `stored(in:)` reads `defaults.object(forKey:) as? String`:
`MemoryDefaults` overrides `object(forKey:)` only.

- [ ] **Step 4: The pane Appearance**

In `AppSettings`: `Tab("Appearance", systemImage: "circle.lefthalf.filled")`
in place of General; first `Picker("Appearance:", …)` with Auto, Light and
Dark, `.pickerStyle(.radioGroup)`, `.horizontalRadioGroupLayout()`; then
the Agent icons picker as it is. `@AppStorage(AppAppearance.key)` with
default `.auto`; `.onChange(of: appearance) { NSApp.appearance = appearance.appearance }`.
Frame width 440. The doc comment says: one pane, Appearance.

- [ ] **Step 5: Set it at the launch**

In `AppDelegate.applicationWillFinishLaunching`, first line:
`NSApp.appearance = AppAppearance.stored().appearance`, before any window.

- [ ] **Step 6: Run the tests to see them pass**

Run: `swift test --package-path apps/mac --filter 'appearanceSetsTheAppsAppearance|storedAppearanceFallsBackToAuto'`
Expected: PASS, 2 tests.

- [ ] **Step 7: Walk it**

Run the debug build with macOS in light. In Settings pick Dark: the
main window, the Settings window and the tray's menu turn dark. Pick
Auto: all three turn light again. Quit and start with Dark picked: the
window opens dark, with no flash of light.

- [ ] **Step 8: Commit**

```bash
git add apps/mac/Sources/Magos/Settings/AppSettings.swift apps/mac/Sources/Magos/AppDelegate.swift apps/mac/Tests/MagosTests/AppSettingsTests.swift
git commit -m "feat: pick the app's appearance in Settings"
```

### Task 2: A flat rail with faces of 60 pt and a plate on the open tile

**Files:**
- Modify: `apps/mac/Sources/Magos/Workspaces/AgentTileFace.swift`
- Modify: `apps/mac/Sources/Magos/Workspaces/WorkspaceRail.swift:4-45,216-268`
- Modify: `apps/mac/Sources/Magos/Window/MainView.swift:65-71`
- Modify: `apps/mac/Sources/Magos/Workspaces/NewProjectSheet.swift:103-125`
- Modify: `apps/mac/Sources/Magos/Window/AgentTabs.swift:44`

**Interfaces:**
- Produces: `struct TilePlate: View` in `AgentTileFace.swift`, with
  `let open: Bool` and `var hovering = false`: the 54 pt plate, radius
  12, continuous, in `Color.primary` at the opacities of *Global
  Constraints*. With `colorSchemeContrast == .increased` and `open`, a
  `strokeBorder(.separator, lineWidth: 1)` on it.

- [ ] **Step 1: Faces of 60**

`AgentTileFace` passes `size: 60` to `AgentFace`. The initials plate
stays 40 pt, radius 10; the letters stay 14 pt. Its doc comment says a
tile of 60. Add `TilePlate` after it.

- [ ] **Step 2: The rail as a flat column**

In `WorkspaceRail.body`: `.padding(.top, 52)` (was 44);
`.frame(width: 90)` (was 82); in place of `.glassEffect(…)` and
`.shadow(…)`, `.background(Color.primary.opacity(0.04))` and a trailing
overlay `Rectangle().fill(.separator).frame(width: 1)`. The hairline
under the switcher: `.padding(.top, 20)` (was 8). Drop `scheme` when
nothing reads it. The doc comment says a flat grey column, and the
comment on the glass goes.

- [ ] **Step 3: The tile**

In `RailTile`: `.frame(maxWidth: .infinity)` and a height of 60 in place
of `.frame(width: 82, height: 56)`; `.background { TilePlate(open: open, hovering: hovering) }`
after the frame; the pill overlay goes. The doc comment says a row 60
tall and the plate of the open tile. `NewProjectTile` keeps its look,
82 by 56 pt, as the owner walked it (spec: "+" keeps its look).

- [ ] **Step 4: The rail at the window's edges**

In `MainView`, the rail in `.safeAreaBar` loses `.padding(8)`. In
`AgentTabs`, `.padding(.horizontal, 8)` in place of `.padding(.trailing, 8)`:
the rail's inset gave that gap before.

- [ ] **Step 5: The shape picker of the sheet follows the rail**

In `NewProjectSheet.shapes`: `AgentFace(… size: 60 …)`,
`.frame(width: 60, height: 60)`, and `.background { if picked { TilePlate(open: true) } }`
in place of the `.quaternary` plate of radius 14.

- [ ] **Step 6: Build**

Run: `swift build --package-path apps/mac`
Expected: `Build complete!`

- [ ] **Step 7: Walk it**

Run the debug build on a scratch core (`apps/mac/AGENTS.md`), with a
workspace of 12 projects. Look, in light and in dark:
- the column runs from the top to the bottom, 90 pt, with the hairline;
  the window buttons have 19 and 10.5 pt beside them;
- the switcher starts under the window buttons; the hairline stands
  20 pt under its stack at rest and 16 pt under it with the layers
  fanned on hover (their step grows from 4 to 6 pt);
- the open tile has the plate; a tile under the pointer has the lighter
  one; nothing moves on hover or press;
- Agent icons: Initials: the colour plate sits inside the grey plate;
- System Settings › Accessibility › Display › Increase contrast: the
  open plate has a ring, a hovered one has none;
- the list scrolls; the badge of the first tile and the plates stay
  whole;
- a project with two agents: the tab row starts 8 pt after the
  hairline, and Back stays clear of the rail;
- the sheet of a new project: its head face and six flames of 60 pt in
  one row, the plate on the picked one.

- [ ] **Step 8: Commit**

```bash
git add apps/mac/Sources/Magos/Workspaces apps/mac/Sources/Magos/Window
git commit -m "feat: flatten the rail, grow its faces to 60 pt and mark the open tile with a plate"
```

### Task 3: A dark tone of the tile's colour for the glyph

**Files:**
- Modify: `apps/mac/Sources/Magos/Workspaces/WorkspaceLook.swift:38-44`
- Test: `apps/mac/Tests/MagosTests/ThemeManifestTests.swift:52-71`

- [ ] **Step 1: Change the tests**

```swift
/// The glyph of a workspace takes a dark tone of the light colours and of
/// the grey of no colour, where white is under 3:1.
@Test func glyphsTakeADarkToneOfLightColours() {
  let tones: [String?: String] = [
    "amber": "#62420E", "orange": "#663113", "green": "#134824", "teal": "#084A42",
    nil: "#4E4E51", "unknown": "#4E4E51",
  ]
  for (key, tone) in tones {
    #expect(WorkspaceLook.onHex(key) == tone)
  }
  #expect(WorkspaceLook.onHex("indigo") == "#FFFFFF")
  #expect(WorkspaceLook.hex("indigo") == "#5B5FE8")
}
```

In `theMainAgentWearsTheWorkspaceColour`, the made-up theme's amber
gives `"#62420E"` in place of `"#1E2030"`.

- [ ] **Step 2: Run them to see them fail**

Run: `swift test --package-path apps/mac --filter 'glyphsTakeADarkToneOfLightColours|theMainAgentWearsTheWorkspaceColour'`
Expected: FAIL, `"#1E2030"` is not `"#62420E"`.

- [ ] **Step 3: The tone in `onHex`**

On a light key or no key of the palette: each of red, green and blue of
`value(key)` times 0.4, rounded to the nearest, as `#RRGGBB`. White on
the others. The doc comment says a dark tone of the tile's colour.

- [ ] **Step 4: Run them to see them pass**

Run: `swift test --package-path apps/mac --filter 'glyphsTakeADarkToneOfLightColours|theMainAgentWearsTheWorkspaceColour'`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/mac/Sources/Magos/Workspaces/WorkspaceLook.swift apps/mac/Tests/MagosTests/ThemeManifestTests.swift
git commit -m "feat: soften the glyph on a light workspace tile to a dark tone of its colour"
```

### Task 4: The documents

**Files:**
- Modify: `docs/pdr/0026-main-window.md`
- Modify: `docs/adr/0013-how-the-mac-app-plays-the-agents-rive-characters.md:7-25`

- [ ] **Step 1: PDR 0026**

- *Updates*, first line: `2026-12-18 #136: Decision, Rests on and
  Options considered.` with the old rail sentences quoted after `Was:`,
  as the line of #124 does.
- *Decision*: the rail is a flat grey column from the top to the bottom
  of the window, 90 pt, with a hairline on its right edge, which holds
  the window buttons; the faces stand bare at 60 pt; a grey plate marks
  the open tile, with a ring under Increase Contrast. The sentence on
  the pill goes. Agent icons and Appearance are in the pane Appearance
  of Settings (⌘,).
- *Rests on*: the owner's choices on 2026-12-18, on the live app and a
  throwaway build in both appearances: a flat grey column as Grok's,
  the plate on the open tile, faces of 60, 90 pt for the window buttons
  and Back.
- *Options considered*: the glass tinted as the Dock, the pill at the
  rail's edge and the faces of 48 pt, dropped on 2026-12-18 (#136): the
  owner found the gradient heavy. A ring as Slack's and a raised card as
  Ice Cubes' for the open tile, dropped the same day for the plate. A
  column of 98 pt, dropped because Back runs over it. The line of the
  dropped plate on the open tile (#124) says it came back in #136.
- *Links*: add #136.
- PDR 0023 and PDR 0013 stay as they are: 0023 names no colour of the
  eyes, and 0013 keeps the settings page of an agent, apart from the
  app's Settings.

- [ ] **Step 2: ADR 0013**

*Context*: the rail plays the characters at 60 pt and the sheet at
60 pt, with a line in *Updates*: `2026-12-18 #136: Context. Was: "…on
the rail (48 pt)…" and "…for each shape (48 pt)…"`. The measurement at
48 pt in *Consequences* stays: it is a record.

- [ ] **Step 3: Commit**

```bash
git add docs/pdr/0026-main-window.md docs/adr/0013-how-the-mac-app-plays-the-agents-rive-characters.md
git commit -m "docs: record the flat rail, the plate and the pane Appearance"
```

### Task 5: The check

- [ ] **Step 1: Run the gate**

Run: `PATH=$HOME/go/bin:$PATH make check`
Expected: it ends with no error; `make check-mac` runs on this Mac.

- [ ] **Step 2: Show the owner**

Run the debug build on the scratch core and show the owner the rail,
Settings and a light workspace tile, in light and in dark, before the
review.
