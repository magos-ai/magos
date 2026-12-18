# The appearance and the text size in Settings, and a flat rail

Date: 2026-12-18. Status: approved by the owner on 2026-12-18. Issues: #136 (part 1), #137 (part 2).

**Problem:** On the live window, the owner finds the text small, has no
way to pick light or dark for the app alone, finds the rail's Dock-like
glass heavy, and the near-black glyph on a light workspace tile harsh.
**Touches:** `apps/mac/Sources/Magos/Settings/AppSettings.swift:4` the
Settings scene, one pane with Agent icons;
`apps/mac/Sources/Magos/MagosApp.swift:29` the menu commands;
`apps/mac/Sources/Magos/Workspaces/WorkspaceRail.swift:40` the rail's
glass and shadow, `:216` the tile and its pill;
`apps/mac/Sources/Magos/Window/MainView.swift:66` the rail in a
safe-area bar; `apps/mac/Sources/Magos/Workspaces/AgentTileFace.swift:22`
the face at 48; `apps/mac/Sources/Magos/Workspaces/WorkspaceLook.swift:41`
the glyph colour, also used at
`apps/mac/Sources/Magos/Characters/ThemeManifest.swift:83`.

**Verdict:** do it another way: the appearance, the rail and the glyph
now in one pull request; the text size in its own pull request right
after it. The owner took this option on 2026-12-18.
**Why:** one user, the owner (`docs/PRODUCT.md:21`); no money and no
outside service, all local view code. None of the four serves a line of
M1's *Done when*; the open M1 tasks wait while this is built: #14, #15,
#63, #90, #133, and #94 in progress. The rail, the appearance and the
glyph are mostly built in a throwaway spike. The text size has no
platform rung: Dynamic Type is not a macOS feature (Apple DTS,
https://developer.apple.com/forums/thread/818858), and the HIG asks for
text that can grow to 200% through custom UI
(https://developer.apple.com/design/human-interface-guidelines/accessibility).
**Options:**
1. (taken) Two pull requests: this one for the appearance, the rail and
   the glyph; the next one for the text size, up to 200%, with a line in
   #15 and #63 that their text follows it.
2. The text size with the chat in #15, tested on a real question of an
   agent. #15 grows, and it is on M1's critical path.
3. All four in one pull request: one larger review that mixes a reversal
   of PDR 0026 with a new capability.
**Rests on:** that the owner's judgment of the look holds after some
days: the rail changes for the third time in 11 days (floating glass on
2026-12-07, the tint as the Dock on 2026-12-17, a flat column now).
Cheapest test: the owner walks both appearances on two wallpapers
before the merge.
**Touches decisions:** PDR 0026: its condition to revisit came (the
window is built and the owner walked it); the tint, the pill and the
faces of 48 move to *Options considered*, and the plate on the open tile
comes back. PDR 0026 dropped the solid rails partly because they leave
the Liquid Glass of the guidelines; the flat column leaves it too, and
the HIG says a sidebar "can float", not that it must. PDR 0013: both
settings belong in the app's Settings window, beside Agent icons. #77:
the settings stay local to the Mac. PDR 0023: only the eyes of a grey
crown change colour, as the built-in theme defines all its colours.
**Conflicts:**
- The plate stands off the column at about 1.2:1 in light and 1.5:1 in
  dark; the pill gave 14:1. WCAG 1.4.11 asks 3:1 for the mark of a
  state. The title of the window names the open project, and VoiceOver
  gets the selected trait. The owner chose a ring under Increase
  Contrast (below).
- The HIG says "Avoid offering an app-specific appearance setting".
  Xcode and Slack offer one, and the owner asked for it.
- The glyph tones give 3.9–4.8:1: over the 3:1 of a glyph of 20 pt, and
  under the 4.5:1 that the HIG's Dark Mode page names for text.
- The flat column stands off the chat at about 1.08:1, near the plain
  glass that PDR 0026 dropped at 1.03:1; the hairline separates them.
- The rows grow from 56 to 60 pt: a long list of projects needs 7% more
  height.
**Readers disagree:** Opus took the text size as its own task now;
Codex took it into #15.
**Sources:** the HIG pages Dark Mode, Accessibility and Sidebars
(https://developer.apple.com/design/human-interface-guidelines/), WCAG
2.2 SC 1.4.11 (https://www.w3.org/TR/WCAG22/#non-text-contrast), Slack's
zoom (https://slack.zendesk.com/hc/en-us/articles/236067467).

## Intent

The owner walked the live window on 2026-12-18 and asked for four
changes. The owner chose each look on screenshots and on a throwaway
build of the live app, side by side, in both appearances:

1. A setting for the appearance of the app: Auto, Light or Dark.
2. A setting for the size of the text of the content, as Messages and
   Mail have.
3. A flat grey rail with no gradient, as Grok's.
4. A softer glyph on a light workspace tile.

## Goals

- The person picks the appearance of Magos apart from macOS.
- The person makes the text of the chat and of the pages larger or
  smaller, from the menu and from Settings.
- The rail is a flat grey column, with larger characters, and a grey
  plate marks the open tile.
- The glyph on a light tile takes a dark tone of the tile's own colour.

## Non-goals

- A zoom of the whole window, as Slack and Chrome have. macOS has no
  zoom of an app's window, and the toolbar and the window buttons keep
  their size in any case.
- A larger rail, tabs, toolbar or right panel. The right panel is a
  sidebar list: System Settings › Appearance › Sidebar icon size sizes
  it already.
- New items at the foot of the rail, as Grok's search and avatar.
- A theme of colours, or the themes of characters (#93).

## Anti-goals

- A press or a hover that moves a row (#177).
- A dimmed control.
- A black mark of selection: the marks are grey (#124).

## Constraints

- On macOS 27, SwiftUI's `dynamicTypeSize` does not change the size of
  text: measured on 2026-12-18 with `ImageRenderer`, `.body` stays 13 pt
  from `.small` to `.accessibility2`. So the text size is the app's own
  code.
- AppKit puts the toolbar's first item, Back or the title, at a fixed
  place after the window buttons, about 97 pt from the window's edge.
  It does not look at the rail. A rail wider than 90 pt runs under Back.
  A fixed `ToolbarSpacer` does not move the title (tried on
  2026-12-18).
- The window buttons stand at 19–79 pt from the window's left edge, and
  from 19 to 32.5 pt from its top.
- The settings of the UI are local to the Mac, in `UserDefaults` through
  `@AppStorage`, as Agent icons and `inspectorShown` (#77).

## Approaches

### The appearance

1. **(taken) `NSApp.appearance`.** One line of AppKit sets the
   appearance of every window of the app, the Settings window and the
   tray's menu too; `nil` follows macOS.
2. `.preferredColorScheme` on each scene. It needs one call on each of
   the three scenes, and the tray's menu does not take it. Dropped.

### The text size

1. **(taken) The content's text only, as Messages and Mail.** The
   owner chose it on 2026-12-18.
2. A zoom of the whole window, as Slack, Chrome and VS Code. Each size
   in the code gets a factor, and the toolbar and the window buttons
   stay as they are. Dropped by the owner.
3. With the chat of #15. Dropped by the owner (the verdict above).

### The rail

1. **(taken) A flat column 90 pt wide, from the top to the bottom of the
   window, with a grey plate on the open tile.** The owner chose each
   part on the live app on 2026-12-18.
2. The floating glass column tinted as the Dock, of #124. The owner
   finds its gradient heavy.
3. A column 98 pt wide, with the window buttons in its middle (19 pt on
   each side). Back runs over its edge (constraints). Dropped.
4. The rail as the sidebar of `NavigationSplitView`, so that the toolbar
   starts at its edge. Dropped in the spec of #103: the system sidebar is
   a list that the person resizes, and the change rebuilds the frame of
   the window.

The mark of the open tile, from research of 2026-12-18 (Grok, Signal,
WhatsApp, Discord, Slack, Ice Cubes): a grey plate (taken), the pill at
the edge (today, as Discord's), a grey ring as Slack's, and a raised
card as Ice Cubes'. The owner compared the four in the live app in both
appearances and chose the plate. Grok is an Electron app; WhatsApp for
Mac is native and uses the same plate.

### The glyph

1. **(taken) A dark tone of the tile's colour:** its red, green and blue
   at 40%.
2. Near-black `#1E2030`, today: 6–9:1, harsh on a light tile.
3. White: 2.0:1 on amber, under the 3:1 of a glyph. Dropped.

## The design, part 1: this pull request

### Settings (⌘,)

The pane General becomes the pane Appearance, with the icon
`circle.lefthalf.filled`, and Appearance stands above Agent icons. With
no setting left for General, the window has one pane: a pane with
nothing in it is not shown. General comes back with its first setting.

```text
Appearance:   ( ) Auto   ( ) Light   ( ) Dark
Agent icons:  (•) Characters
              ( ) Initials
```

- Auto, Light and Dark, the words of System Settings. Auto by default.
  Auto sets `NSApp.appearance` to `nil`, Light to `.aqua`, and Dark to
  `.darkAqua`. The app sets it at start, before the first window, and at
  each change. The Settings window and the tray's menu take it too.
- It is kept in `@AppStorage`, local to the Mac.
- The window is 440 pt wide.

### The rail

- A flat column, from the top to the bottom of the window, 90 pt wide,
  with no glass and no shadow. Its fill is the label colour at 4%: about
  `#F5F5F5` on white, and a little lighter than the chat in dark mode.
  A 1 pt hairline in the separator colour on its right edge. It stands
  at the window's edges, with no inset.
- The window buttons stay where macOS puts them: 19 pt to their left
  and 10.5 pt to their right. Grok has 16 and 12.
- The switcher's tile starts 52 pt from the top: 19.5 pt under the
  window buttons. The hairline under the switcher stands 20 pt under the
  switcher's stack at rest, and 16 pt under it when its layers fan out
  on hover.
- The characters of the main agent and of the projects are 60 pt; a row
  of a tile is 60 pt tall. In initials mode, the colour plate of the
  letters stays 40 pt and the letters 14 pt, as the spike draws them;
  the grey plate of the open tile stands 7 pt round it.
  (The builder's call.)
- The sheet of a new project follows the rail: the face in its head is
  60 pt, and the shape picker holds flames of 60 pt in cells of 60 pt,
  six cells in the 400 pt of the sheet, with the rail's plate on the
  picked one. (The builder's call.)
- The tab row of a project gets 8 pt of leading padding: the rail's
  inset gave that gap before, and with the rail at the window's edge the
  track would touch the hairline. (The builder's call.)
- A tile spans the width of the rail. The open tile has a grey rounded
  plate 54 pt, radius 12, behind its face: the label colour at 9% in
  light and 14% in dark. A tile under the pointer has the same plate at
  5% in light and 8% in dark. No pill.
- With Increase Contrast on in macOS, the plate of the open tile also
  gets a 1 pt ring in the separator colour.
- The switcher, the hairlines, "+" and the runners button keep their
  look.

### The glyph on a light tile

- On amber, orange, green, teal and the grey of no colour, the glyph is
  the tile's colour with its red, green and blue at 40%:
  `#62420E`, `#663113`, `#134824`, `#084A42` and `#4E4E51`, 3.9–4.8:1.
- On red, indigo, violet and pink it stays white.
- The main agent's eyes take the same colour where the theme gives none
  for that colour (`ThemeManifest.mainPair`): with the built-in theme,
  only the eyes of a grey crown.

## The design, part 2: the next pull request

- The pane Appearance gets Text size between Appearance and Agent
  icons: a slider of five steps, 13, 15, 18, 22 and 26 pt of body text,
  13 by default, with a small "A" at its start and a large "A" at its
  end, as in Messages. 26 is 200% of 13. No step is under the default.
  It is kept in `@AppStorage`.
- Reset, after the slider, sets the default. It shows only when the
  size is not the default; its place stays, so the slider keeps its
  width (#177).

```text
Appearance:   ( ) Auto   ( ) Light   ( ) Dark
Text size:    A |———●——————| A   [Reset]
Agent icons:  (•) Characters
              ( ) Initials
```
- The View menu gets Make Text Bigger (⌘+), Make Text Smaller (⌘−) and
  Make Text Normal Size (⌘0), the words of Messages. Bigger and Smaller
  move one step. At the last step, the command is disabled, as in
  Messages; at the default, so is Smaller.
- The text of the content scales by the step over 13: the centre of the
  window (the agent's pane and its empty states), the task page, the
  settings page of an agent, and the chat of #15 when it comes. The size
  of each macOS text style is its size at 13 times that factor, with its
  weight kept.
- Only text scales. A symbol inside a line of text scales with its
  font. The pictures keep their size: the faces, the character in the
  centre, the boxes of the connectors' icons. The controls keep their
  size: pickers, buttons, fields, in a form or not. The notice bar over
  the content (`ContentBar`) is chrome. (The builder's calls.)
- The limits of lines stay: a path truncates in its middle, and the
  agent's status keeps two lines. The walk checks 26 pt at the window's
  minimum width. (The builder's call.)
- The rail, the tabs, the toolbar, the right panel, the sheets, the tray
  and the Settings window keep the size of macOS.
- `apps/mac/AGENTS.md` gets the rule: the text of the content goes
  through the one modifier of the text size; a chrome view does not use
  it.
- #15 and #63 get a line: their text follows the app's text size.

## The documents

- Part 1, `docs/pdr/0026-main-window.md`: the rail and the mark of the
  open tile rewritten; the floating glass tinted as the Dock, the pill
  and the faces of 48 go to *Options considered*, with the owner's
  reason; the pane Appearance of Settings, with Appearance and Agent
  icons.
- Part 2, `docs/pdr/0026-main-window.md`: Text size in Settings and the
  View menu; `apps/mac/AGENTS.md`: the rule of the text size.
- No ADR: each choice is local and cheap to undo, and the rule of the
  text size is a documented convention.

## Left to the builder

- Where the type of the appearance, the steps of the text size and its
  modifier live, by the layout rules of `apps/mac/AGENTS.md`.
- Where the app sets the appearance at start.
- The width of the Settings window.
- The tests: the three values of the appearance, the glyph colours of
  `ThemeManifestTests`; in part 2, the steps of the text size and the
  commands at the ends.
