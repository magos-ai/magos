# 0013 How the Mac app plays the agents' Rive characters

- Status: accepted
- Date: 2026-12-04

## Updates

- 2026-12-07 #103: Context. Was: "#19 plays the built-in theme `themes/flame/` in the toolbar (36 pt), the card of an agent (18 pt) and an empty workspace (112 pt)."
- 2026-12-07 #103: Decision, the values. Was: "The state comes from the sessions of the workspace, by the map of PDR 0023.", "The toolbar and the empty workspace set `hovered` and fire `poke` on a click; the card sets neither. A live `done` of a session in the shown workspace fires `nudge`; the finishes of one moment play one nudge." and "The app reads the slot of an agent from the manifest".
- 2026-12-07 #103: Confirmation. Was: "The map of the states by `WorkspaceAgentTests`".
- 2026-12-17 #124: Context. Was: "Since #103 the window plays it on the rail (32 pt), on the tabs of a project (18 pt) and in the centre (112 pt, until #15)."
- 2026-12-18 #80: Consequences, the memory and the CPU while a character plays. Was: no word on them.
- 2026-12-18 #80: Context. Was: "Since #103 the window plays it on the rail (48 pt), on the tabs of a project (18 pt) and in the centre (112 pt, until #15)."
- 2026-12-18 #80: Consequences. Was: "walk the three places again".
- 2026-12-18 #136: Context. Was: "Since #103 the window plays it on the rail (48 pt), on the tabs of a project (18 pt) and in the centre (112 pt, until #15), and since #112 the sheet of a new project plays a character for each shape (48 pt) and its preview."

- 2026-12-28 #15: Context. Was: "in the centre (112 pt, until #15)" and "The character in a session's thread comes with #15, and themes from outside with #93."
- 2026-12-28 #15: Decision. Was: "The state of an agent comes from its own sessions, and that of a project's tile from all the sessions of the project, by the map of PDR 0023."
- 2026-12-29 #41: Decision, *The values*. Was: "A live `done` of a session in the shown workspace".
- 2027-01-02 the move to rive-ios 6.32.1: Decision. Was: "pins rive-ios at `exact: "6.31.0"`".

## Context

ADR 0007 keeps the agents' characters as a theme on a Rive view model
contract, and PDR 0023 says how they look and move: the pose of the
state, motion only on a trigger, still at rest. Until #19 the Mac app
drew a still SwiftUI flame in their place. #19 played the built-in theme
`themes/flame/` first. Since #103 the window plays it on the rail
(60 pt), on the tabs of a project (18 pt) and in the centre of an
agent's chat (112 pt), and since #112 the sheet of a new project plays a
character for each shape (60 pt) and its preview. No message of a talk
carries a character. Themes from outside come with #93.

## Options considered

- rive-ios through SwiftPM, its Concurrency API: chosen. One `Worker`
  loads a file off the main thread, and `settledStream()` says when a
  state machine is at rest, so the app can pause its view.
- rive-ios, its older `RiveViewModel` API: dropped, because rive-ios
  marks it deprecated ("Use the concurrency runtime instead"), and it
  starts to play before the app can set the values.
- Still images of the poses, and a live view only during a trigger:
  dropped, because the runtime gives no render to an image, and the
  triggers need the live view anyway.
- The still SwiftUI flame of #81: dropped, because a theme then is
  code, as ADR 0007 says.
- Each character follows the pointer, as the agent card did before
  #103: dropped in #103, because each move of the pointer then wakes
  each character on the rail and the tabs, not one.

## Decision

We will play the characters with RiveRuntime of rive-ios, as follows.

- **The pin.** `apps/mac/Package.swift` pins rive-ios at an exact
  version, and `Package.resolved` is committed. `make check-mac` and
  `make app` build with `--only-use-versions-from-resolved-file`.
  rive-ios ships a binary target, `RiveRuntime.xcframework`, which
  SwiftPM checks by its checksum.
- **The runtime.** `CharacterTheme.shared` makes one `Worker` for the
  app and one `File` for the built-in theme, at the first open of the
  window, and keeps them. Each `AgentCharacter` makes its own artboard,
  state machine and view model instance from that `File`, sets every
  value of contract 1 and binds the instance before its first frame,
  so it loads in its pose. With no Metal device, the `Worker` throws,
  the error goes to the unified log, and each place stays empty.
- **At rest.** The view pauses at each settle of its state machine,
  and a change of a value or a trigger starts it again. A value that
  does not change is not set. So a character at rest takes no CPU;
  with no pause, the view takes 3 % of a core at rest. RiveRuntime
  gives no signal of a frame, so a settle that it posted just before a
  new value can come after that value, and pause the view before the
  value plays. So after a new value or a trigger, the view starts once
  more 50 ms after the next settle, and settles again.
- **The values.** The state of an agent comes from its own sessions,
  and that of a project's tile from all the sessions of the project, by
  the map of PDR 0023. A session of a task that asks for nothing, as one
  whose reply was seen, does not count as waiting. The pointer comes from one tracking area on
  the window (`Pointer.swift`): `lookX` and `lookY` are the offset from
  the character's centre over 240 pt, clamped to −1…1, and 0, 0 when
  the pointer leaves the window. Only the character of the centre
  follows the pointer: each move of the pointer wakes each character
  that follows it, so those of the rail and the tabs keep 0, 0. The
  rail, the tabs and the centre set `hovered` and fire `poke` on a
  click. A live `done` of a task in the shown workspace fires
  `nudge` on its agent's tab, its tile on the rail and the centre, where
  they show; the finishes of one moment play one nudge.
- **The files of the theme.** `Sources/Magos/Characters/flame/` holds
  two links, to `themes/flame/manifest.json` and
  `themes/flame/characters.riv`, which the target copies as resources.
  SwiftPM copies the files that they point to, so `Bundle.module`
  holds real files. The app reads the pair of an agent's slot from the
  manifest (ADR 0007), and its words from `strings.json` once #93 brings it.
- **The bundle.** The executable has the rpaths `@executable_path`, for
  the unbundled build, and `@executable_path/../Frameworks`, for
  `Magos.app`; `make check-mac` fails without them. `make app` copies
  `RiveRuntime.framework` into `Contents/Frameworks` and signs it
  before the app, and copies `Magos_Magos.bundle` into
  `Contents/Resources`, where `Bundle.module` finds it. It stops when
  the bundle is missing, because `Bundle.module` stops the app with no
  bundle.
- **The licence.** rive-ios is under the MIT licence. `make app` puts
  its text into `Contents/Resources/LICENSE-rive-ios`. The notices of
  all dependencies in one place wait for the first release (#33).

## Consequences

Good:

- A character at rest costs no CPU: 0 % of a core over 10 s, in a
  release build with two characters shown (#19).
- The theme's file loads once, off the main thread, for every place.

Bad:

- `Magos.app` grows by 15 MB on disk, the size of
  `RiveRuntime.framework`: 27 MB in all. The app takes about 8 MB more
  memory: 35 MB of footprint against 27 MB for `main`, both release
  builds on the same data, with two characters shown (#19).
- While characters play their loop, as under the pointer, a probe
  outside the app held about 115 to 125 MB more, for one character at
  48 pt as for ten, and took about 14 % of a core for one and 45 % for
  ten, on an M4 Pro. Both fall back when the views pause. A view with
  no pause at rest takes the 3 % above; paused at rest, each more
  character takes about 0.3 MB and no CPU (#80, ADR 0016).
- RiveRuntime has a scripting engine, and the app runs the committed
  `.riv` in it. I-9 keeps scripts out of a theme here, and #93 refuses
  a theme from outside with one. A move of the pin is also a read for
  security: read the release notes from the pinned version, walk the
  places of the characters again, and commit `Package.resolved`.
- A trigger or a finish while a character loads, tens of milliseconds
  after the window opens or the workspace changes, plays nothing.
- The first build fetches rive-ios and its framework from GitHub, so
  it needs the network.
- `swift test` runs the four tests of the runtime only where there is
  a Metal device; elsewhere they say that they skipped. The macOS
  runner of CI has one, and runs them.

## Invariants

None.

## Confirmation

The rpaths by `make check-mac`. The manifest, contract 1 in the
committed `.riv`, the values before the first frame and a theme without
its files by `CharacterThemeTests`, where there is a Metal device. The
map of the states by `AgentStatusTests`, the pairs of the slots by
`ThemeManifestTests`, the live finish by
`SessionStoreTests`, the look by `PointerTests`. The motion and the
cost by a walk of the app at each move of the pin. The rest is review
only.
