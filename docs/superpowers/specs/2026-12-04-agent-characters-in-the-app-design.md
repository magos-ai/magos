# The agents' Rive characters in the Mac app — design (#19)

**Problem:** The person sees each agent as a still stand-in flame of one
shape and one colour. It does not show the agent's state with the theme's
poses. It does not react to the pointer, a click or a finish.
**Touches:** `apps/mac/Sources/Magos/Characters/Flame.swift:7` is the still
SwiftUI stand-in, with four poses, shape "one", blue;
`apps/mac/Sources/Magos/Characters/WorkspaceAgent.swift:5` makes the one
agent of a workspace and its pose from the sessions;
`apps/mac/Sources/Magos/Characters/AgentStrip.swift:32` is the toolbar
button of the agent (36 px); `apps/mac/Sources/Magos/Characters/AgentCard.swift:10`
is its hover card (18 px); `apps/mac/Sources/Magos/Window/MainView.swift:142`
is the empty workspace (112 px); `apps/mac/Sources/Magos/Sessions/SessionStore.swift:45`
folds each live entry; `apps/mac/Package.swift:7` has no Rive dependency;
`themes/flame/` is the built-in theme.

**Verdict** of the product panel (Fable and Codex, 2026-12-04): do it
another way. Of the 13 parts of #19, six replace the stand-in, and seven
serve themes from outside, of which none exists. The app has no place for
settings (PDR 0013, #37), and the Rive runtime cannot turn scripts off
(https://rive.app/docs/scripting/security). The owner took the split
below.

## Intent

Each agent shows as its live flame from the built-in theme. Its pose and
mark say what the agent does. It moves only on a trigger: a change of
state, the pointer, a click, a finish. It replaces the still stand-in of
#81 in the three places that the approved window mockup draws it.

## Goals

- A Rive view of `themes/flame/characters.riv` in the toolbar (36 px), the
  agent's card (18 px) and the empty workspace (112 px).
- The state of the agent from the sessions of its workspace, by the
  owner's map below.
- The view model's values set before the first frame, so that a character
  loads in its still pose.
- `lookX` and `lookY` from the pointer, `hovered` under the pointer,
  `poke` on a click, `nudge` when a session ends `done`, `reduceMotion`
  from the system.
- No CPU at rest.
- A proof that the app's Rive runtime plays the theme as contract 1 says:
  a load in the pose, one cycle through `Change`, and an instant change
  under Reduce Motion. The throwaway check gave it once, and the walk
  gives it again at each move of the runtime's pin (*Checks*).

## Non-goals

- Installing, picking and removing themes, `strings.json`, the pick of a
  pair per theme, and the refusal of a theme with a script: #93.
- The character in the thread: #15.
- The voice states: #62.
- The animations of the app other than the agents: #80.

## Anti-goals

- A character that moves when nothing happened, as at the opening of a
  window or at a switch of the workspace.
- A row that reflows while a character loads.
- A view that uses CPU while it stands still.
- A crash or an empty window when the theme's file fails to load: the
  words of the state stay.

## Decided by the owner on 2026-12-04

1. **The split.** #19 shows the built-in theme in the app. The themes from
   outside moved to #93, in Later. The character in the thread moved to
   #15. A throwaway app checks the runtime first.
2. **The map of the statuses.** The first row that holds:

   | The sessions of the workspace | The state |
   | --- | --- |
   | No link to the core | `off` |
   | A session waits | `waiting` |
   | A session starts or works | `working` |
   | No runner online | `off` |
   | The session that ended last is `failed` or `lost` | `failed` |
   | Else | `idle` |

   A session that a live entry ends `done` plays one `nudge`. A `cancelled`
   session ends in `idle`. `prOpen`, `merged` and `stuck` show nothing in
   M1: a session has no pull-request state, and `stuck` comes with #70.
   "Ended last" goes by `endedAt`, not by the start: with sessions in
   parallel, an older session that fails after a newer one ended `done`
   shows `failed` (the owner, after the builder check).
3. **The places.** The toolbar, the card and the empty workspace, as the
   approved window mockup of #81 draws them. The rows of the session list
   and the tray keep their words: in M1 every row is the same agent, and
   the tray is a native menu that takes text and images only.

## What the throwaway check showed

A throwaway app in the scratchpad played the committed `characters.riv` in
rive-ios 6.31.0 on macOS 27.0.1 with Swift 6.4, on a green window, and
compared its frames. Nothing of it is committed.

- **The load.** A character loaded in `waiting` showed 0 changed pixels
  from 0.05 s to 1.5 s: it loads in its still pose.
- **A change.** `idle` to `working` moved for about 1.5 s, then 0 changed
  pixels: one cycle, then the still pose. Under `reduceMotion`, `idle` to
  `waiting` changed in one step, then 0 changed pixels.
- **The pointer.** With `hovered` true the loop played; after it turned
  false the pose held.
- **The background.** Clear: the green of the window shows around the
  character (rive-ios #451 does not show here).
- **The CPU.** A window of characters at rest used about 3.4 % of a core,
  nearly the same for 1, 10 and 40 views (5.1 % for 40). With each view
  paused when its state machine reported `settledStream()`, 0.0 to 0.1 %,
  and the paused views still showed their poses.
- **Settle times.** In an app's window off every screen, a load settled
  at once (0.01 s), a change under `reduceMotion` 0.03 s after the change,
  and a change with motion 1.17 s after it, at the end of its cycle. In the
  process of `swift test`, no view settled, with the main run loop driven
  and `NSApplication` launched; a state machine advanced by hand, with no
  view, reported no settle either. So a test of the motion in `swift test`
  does not hold.
- **The bundle.** The framework is 15 MB, for arm64 and x86_64. On Swift
  6.4, the build gives the executable no rpath: `swift build` and
  `swift run` stop at start with `Library not loaded:
  @rpath/RiveRuntime.framework … no LC_RPATH's found`, while `swift test`
  finds the framework and passes. The linker flags `-rpath
  @executable_path` and `-rpath @executable_path/../Frameworks` fix it.
  The prebuilt framework is signed ad hoc.
- **A wake and a settle.** A paused view woken with a value that moves
  nothing (`hovered` in `off`, `poke` under `reduceMotion`) settled again
  0.02 s later. A view woken for a change of state, whose `lookX` changed
  twice during the cycle, settled once, at the end of the cycle, and
  showed the new state with the last lean. No settle came early.
- **Resources through links.** A SwiftPM resource rule that names a link
  copies the file that the link points to. A rule that copies a real
  folder that holds links copies the links, which then dangle. The
  generated `Bundle.module` looks in `Bundle.main.resourceURL` first, and
  stops the app with `fatalError` when it finds no bundle.
- **Scripts.** The runtime prints `Command Server Scripting Enabled`: the
  prebuilt package runs scripts (#93).

## Approaches

- **(chosen) One SwiftUI view on the Concurrency API of RiveRuntime.** One
  `Worker` for the app, and one `File` for the theme. Each character makes
  its own artboard `Agent`, its state machine and its view model instance,
  sets the values, binds them with `bindViewModelInstances(main:)`, and
  only then shows `RiveUIView`. The view pauses on `settledStream()`, and
  wakes before each new value.
- **The older `RiveViewModel` API of RiveRuntime.** Dropped: rive-ios
  marks the whole legacy API deprecated ("Use the concurrency runtime
  instead"), and it starts to play before the app can set the values.
- **Still images of the poses, and a live view only during a trigger.**
  Dropped: the runtime gives no render to an image, and the triggers need
  the live view anyway.

## The design

### The theme in the app

- One `Worker` for the app. `CharacterTheme` is an instance that takes
  that `Worker`: it reads `manifest.json` and loads `characters.riv` of the
  built-in theme into one `File`. So a second theme (#93) is a second
  instance, and #80 adds a `File` on the same `Worker`.
- The app loads the theme when the window first opens, not at its start:
  at login the app opens only the tray.
- It gives the pair of slot 1, the agent Development: the second entry of
  `order`, `["one", "blue"]`, and the `hex` and `on` of `blue` from the
  palette. The characters copy no colour of the theme into Swift: the
  card's accent for `waiting` takes this colour too, in place of
  `Flame.blue`. `WorkspaceLook` keeps its own palette of the tiles; #19
  does not merge the two.
- It makes the parts of one character: an artboard `Agent`, its default
  state machine, and an instance of the view model `Agent`.
- The app reads contract 1 and decodes only the fields that it uses: the
  `contract`, the `palette` and the `order`.

### The character view

- `AgentCharacter`, a SwiftUI view. It sets `color`, `onColor`, `detail`,
  `state`, `reduceMotion`, `lookX`, `lookY` and `hovered` on its instance,
  then binds it, then makes its `Rive` and its view. Until then its place
  is empty at its size, so nothing reflows. The first load of the file
  took 0.17 s in the check; each later character about 0.03 s.
- The pointer's inputs (`lookX`, `lookY`, `hovered`, `poke`) are
  parameters, which a place may leave out: the card leaves out `hovered`
  and `poke`, and the rows of the thread of #15 may leave out all four.
- The Rive view takes no hit (`allowsHitTesting(false)`): the toolbar
  button keeps its own hover and click.
- When a value changes, the view sets it on its instance. A trigger fires
  on the instance. Each one first wakes the view (`isPaused = false`).
- At rest the view pauses: on each event of `settledStream()` it sets
  `isPaused = true`. The check showed a settle after each wake and none
  before the end of a cycle (*A wake and a settle*): if a pose ever
  disagreed with its state, the pose wins over the CPU, and the pause
  waits.
- The theme stays loaded after the window closes: one file of 21 KB and
  the runtime. The walk records the memory in the new ADR.
- A character has the identity of its workspace and its place. A switch
  of the workspace makes a new character, which loads in its pose: no
  change of state plays at a switch.
- The background of `Rive` is clear.

### The state of the agent

- `WorkspaceAgent.pose: FlamePose` becomes `state: AgentState`, an enum of
  the eight keys of contract 1, whose raw value is the key.
- `WorkspaceAgent.of` keeps its rows and adds one, by the owner's map: when
  nothing waits or works and a runner is online, the session that ended
  last, by `endedAt`, gives `failed` when it is `failed` or `lost`. Its
  caption is the status's words ("Failed", "Lost"), its line is the title
  of that session, and it keeps its end time, as "Free" does.
- "Free" takes the session that ended last by `endedAt` too, in place of
  the first ended one in the order of the start.

### The pointer, the click and the nudge

- **The look.** The window tracks the pointer over all of it, the toolbar
  too, also when it is not the key window. Each character sets `lookX` and
  `lookY` from the pointer's offset to its own centre, in points, y down,
  divided by 240 and clamped to −1…1. When the pointer leaves the window,
  both are 0.
- **`hovered`.** True while the pointer is on the toolbar button of the
  agent (its `hovering`), and on the flame of the empty workspace. The
  button keeps its own grow to 1.2 and lift of 3 (#81); the theme's perk
  plays inside it. The card's character is never hovered: the card takes
  no hit.
- **`poke`.** A click on the toolbar button (its empty action today), and
  on the flame of the empty workspace.
- **`nudge`.** `SessionStore.take` notes each live entry whose body is
  `ended` with the outcome `done`. The toolbar character of that session's
  workspace fires `nudge` once, while it shows. A finish in a workspace
  that the window does not show, or while the window is closed, plays
  nothing, also later. A welcome (`replace`) never fires it, so a session
  that ended while the app had no link plays nothing. Two finishes inside
  one bounce may show as one.

### Reduce Motion

`reduceMotion` follows `accessibilityReduceMotion` of the environment, and
changes live.

### The build and the bundle

- `apps/mac/Package.swift` takes `https://github.com/rive-app/rive-ios` at
  the exact version 6.31.0, the product `RiveRuntime`, for the target
  `Magos`. `apps/mac/Package.resolved` is committed, and `make check-mac`
  builds with `--only-use-versions-from-resolved-file`. A move of the pin
  reads the release notes from the pinned version first, as a read for
  security too: the runtime runs scripts.
- The target `Magos` links with `-rpath @executable_path` and `-rpath
  @executable_path/../Frameworks`, so the unbundled build and the app find
  the framework. `make check-mac` checks with `otool -l` that the built
  executable carries both.
- The target `Magos` takes `manifest.json` and `characters.riv` as SwiftPM
  resources, through links to `themes/flame/` that the resource rule names
  one by one. `themes/flame/` stays the one source: the repository holds
  no copy under `apps/mac`. The app, the tests and the unbundled build
  read them through `Bundle.module`.
- `make app` copies each framework of the build into
  `Contents/Frameworks` and signs it before the app, and each resource
  bundle of the build into `Contents/Resources`. It stops when the bundle
  of `Magos` is missing, as `Bundle.module` stops the app without it. So
  a second dependency, as the one that #15 may add, needs no new line.
- `make app` copies the `LICENSE` of rive-ios into `Contents/Resources`:
  its MIT licence asks for its notice in each copy. The full notices of
  every library in the app wait for #33.

### When the theme's file fails

A broken build is the only way for the built-in theme to fail. When its
file does not load, each character's place stays empty at its size, the
words beside it still say the state, and the app writes one line to the
unified log. A `RiveUIViewDelegate` error writes one line too.

## What changes beside the code

- `apps/mac/Sources/Magos/Characters/Flame.swift` and
  `apps/mac/Tests/MagosTests/FlameTests.swift` go.
- A new ADR, "How the Mac app plays the agents' Rive characters": the
  runtime and its exact pin, `Package.resolved`, the Concurrency API, one
  `Worker` for the app and one `File` for each theme, the pause at rest,
  the rpath, the resources through links, the framework and the bundle
  in the app, and the licence. It is an external dependency of the Mac
  app: the spec of #15 may add another one first. Its consequences say
  that the app now runs the committed `.riv` in a runtime that runs
  scripts, so a move of the pin is also a read for security.
- ADR 0007: *Context* says that the app plays the characters, in the
  toolbar, the card and the empty workspace, and in the thread with #15;
  the app reads two files of a theme until `strings.json` comes with #93;
  the refusal of a theme from outside is #93, not #19; `swift test` on
  macOS now loads the committed `characters.riv` where it has a Metal
  device.
- PDR 0023: the install and removal of themes is #93; the map of the
  statuses joins its *Decision*; its line under *Got in the way* is
  answered.
- PDR 0005: the install and removal of themes is #93.
- `docs/ARCHITECTURE.md`: the bird's-eye view and the codemap of
  `Characters/`; the external dependency of the app.
- `README.md`: the lines on the still flame and on themes.
- `apps/mac/AGENTS.md`: what `make app` puts into the bundle, that the
  first build needs the network, and how to move the pin of the runtime.
- `themes/AGENTS.md`: a rename of `manifest.json` or `characters.riv`
  breaks the build of `apps/mac`.

## Checks

- **The map.** `WorkspaceAgentTests`: `failed` and `lost` give `failed`;
  `done` and `cancelled` give `idle`; a session that works or waits beats
  a failed one; no runner online beats a failed one; an older session
  that ends `failed` after a newer one ended `done` gives `failed`.
- **The nudge.** `SessionStoreTests`: a live entry that ends a session
  `done` gives one finish; a welcome with a `done` session gives none; an
  entry that ends a session `failed` gives none.
- **The contract against the runtime.** In `swift test`, the app's own
  loader opens the built-in theme through `Bundle.module`: the manifest
  decodes, slot 1 is `one` and `blue`, the artboard `Agent` exists, and its
  view model takes each property that the app sets, with all eight states
  and the six details.
- **The values before the first frame.** In `swift test`, the parts of a
  character, as the app makes them for `waiting` with Reduce Motion on,
  read back `waiting`, `true` and the colours of slot 1 before any view
  exists.
- **Metal.** `Worker()` needs a Metal device. Where it finds none, as on a
  runner with no GPU, the two tests above skip and say so, as
  `make check-themes` says that it skipped the theme without the Rive CLI.
  The first push of the branch shows whether the runner `xcode-27` has
  one.
- **The rpath.** `make check-mac` fails when the built executable lacks
  one of the two rpaths.
- **The app from `make app`** (the owner's choice). This Mac has no
  signing identity, so the build runs `make app IDENTITY=-` and checks the
  bundle without opening it: the framework in `Contents/Frameworks`, the
  bundle of `Magos` in `Contents/Resources`, both rpaths, and
  `codesign --verify --deep --strict`. Opening that copy would register
  the core and the Servo to it. Before the merge, the owner opens the
  signed `make app` once on a Mac with the certificate, and sees the
  flame in the toolbar.
- **The motion, in the walk.** A test in `swift test` cannot see a settle
  (*What the throwaway check showed*), so the walk proves the motion on
  the app itself: with `screencapture -l` of the window and a pixel diff,
  a character loads in its pose, a change plays one cycle and then holds,
  Reduce Motion changes at once, and the window at rest uses about 0 % of
  a core. It also reads the app's memory, and the new ADR records it next
  to the 20.0 to 21.0 MiB of ADR 0001; no number fails it.
  `apps/mac/AGENTS.md` asks for this walk at each move of the pin.
- **The walk.** The toolbar, the card and the empty workspace against the
  numbers of the approved window mockup (#81), with the theme's colours,
  the grow of the button with the Rive view inside it, and the pointer, a
  click and a finish seen once each.

## Left to the builder

- How the window tracks the pointer (a tracking area, or an event
  monitor), within *The pointer*.
- The names and the files inside `Characters/`, by the layout rules of
  `apps/mac/AGENTS.md`.
