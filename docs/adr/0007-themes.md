# 0007 Themes: a data-only folder on a view model contract

- Status: accepted
- Date: 2026-11-28

## Updates

- 2026-12-03 #81: Context. Until #19, the Mac app draws a still SwiftUI flame (`Characters/Flame.swift`) as a stand-in; the Rive view of #19 replaces it. Was: "The characters are drawn in Rive and played by its runtime."
- 2026-12-04 #19: Decision, the contract. A theme of contract 1 moves only on a trigger, holds the still pose of its state at rest and at load, and the app sets the view model's values before a character's first frame. Was: no rule of motion.
- 2026-12-04 #19: Decision, the binaries. Rebuilt with Rive CLI 1.12.0, and the test tuned on it. Was: "The binaries of this change were built with Rive CLI 1.11.0; the theme's test was tuned on it and notes another version."
- 2026-12-04 #19: Context. The app plays the characters; themes from outside moved to #93. Was: "The app shows it in the thread, the session list, the tray and a status line, and the person can install other themes and remove them (#19)." and "Until #19, the Mac app draws a still SwiftUI flame (`Characters/Flame.swift`) as a stand-in, and the Rive view of #19 replaces it."
- 2026-12-04 #19: Decision, the folder. Was: no word on when the app reads `strings.json`.
- 2026-12-04 #19: Decision, data only. Was: "the app refuses one that breaks it (#19)."
- 2026-12-04 #19: Consequences and Confirmation, the test of the Mac app. Was: no `swift test` that loads the committed `characters.riv`.
- 2026-12-07 #103: Context. Was: "The Mac app plays it in the toolbar, the card of an agent and an empty workspace (ADR 0013)".
- 2026-12-07 #103: Decision, the slots. Was: "The app stores a slot number for each agent, in the order the agents are made: the main agent is slot 0, Development slot 1. A theme maps slot n to the n-th pair of its `order`, then to a free pair, one whose detail and colour both differ from the slot before when there is such a pair; when no pair is free, the pairs are reused."
- 2026-12-08 #112: Decision, the slots. Was: "The person can pick another pair, per theme. So no agent id enters the format."

- 2026-12-28 #15: Context. Was: "and in the thread with #15".

## Context

Each agent shows as a small live character (PDR 0023). The Mac app
plays it on the rail, on the tabs of a project and in the centre of the
window (ADR 0013); the person will install other
themes and remove them (#93). The characters are drawn in Rive and
played by its runtime. Rive's paid plan, which
exports a `.riv` with no splash screen, is paid until 2027-01-20 (#18).
The built-in theme is the first theme, and the format must also hold the
themes that live outside this repository.

## Options considered

- Slot 0 in a pair of the theme, crown and violet: dropped on
  2026-12-07 (#103), because an indigo switcher over a violet crown read
  as two things.
- A map of slots that the app stores: dropped on 2026-12-07 (#103),
  because each Mac would keep its own map and could give another order.
- A pair picked on each Mac, kept by the app: dropped on 2026-12-08
  (#112) for keys that the core keeps, because a second Mac and the
  iPhone app would show another pair.
- A Rive file on a view model contract, in a folder with a manifest:
  chosen. One rig serves every agent: colour, detail and state are
  properties, so a new agent needs no new export.
- Native SwiftUI animation for each character: no runtime dependency,
  but each theme is code, so a theme from outside would run code inside
  the app, and every new character needs a release of the app.
- A Lottie file for each state: no view model, so the colour and the
  detail need one file for each combination.
- A contract with no rule of motion, so that a theme may loop its
  states at rest: dropped on 2026-12-04 (#19), because a row of agents
  in the toolbar then moves when nothing happens (PDR 0023).
- The app keeps a theme still by setting `reduceMotion` outside a
  trigger: dropped (#19), because the loop then jumps to the pose in
  one frame, the app must know how long each cycle of each theme is,
  and the input of an accessibility setting gets a second meaning.
- A new trigger in the contract that the app fires at a change of
  state: dropped (#19), because a theme sees a change of `state` by
  itself.

## Decision

We will keep each theme as a folder of data on a versioned view model
contract.

- **The folder.** The app reads three files of a theme's folder and
  ignores the rest: `manifest.json`, `characters.riv` and, optionally,
  `strings.json`; it reads the first two until `strings.json` comes
  with #93. The themes that this repository ships live in
  `themes/`, today only `themes/flame/`. This extends the layout of
  ADR 0002: `packages/` is for code that two apps use, and a theme holds
  no code. The theme is not under `apps/mac`, because the iPhone app
  (#26) ships the same theme, and its check needs no macOS.
- **Data only.** A theme holds no script (Luau, AnimaScript) and no
  shader, and its text, if any, uses a font that its licence lets the
  theme ship. In this repository I-9 checks the RML for script, shader
  and code elements; `make check` refuses a `.luau`, `.as` or `.wgsl`
  file under `themes/`, also in CI; and the theme's test checks that the
  build embeds no asset and that the scene names none, hosted or not;
  for a theme from outside,
  the app refuses one that breaks it (#93).
- **The contract, version 1.** One artboard `Agent`, 144 × 144, which
  clips at its edge, with its default state machine `Agent`. The body
  sits in the central 120 × 120 box; the 12 px margin holds the marks
  and the motion. Its view model `Agent` has `color` and `onColor`
  (Color), `detail` (enum `AgentDetail`, keys of the theme), `state`
  (enum `AgentState`: `idle`, `working`, `waiting`, `prOpen`, `merged`,
  `failed`, `stuck`, `off`), `reduceMotion` (Boolean), `nudge`
  (Trigger), and for the pointer `lookX` and `lookY` (Number, −1 to 1:
  +x is the pointer to the right of the character's centre and +y the
  pointer below it, y growing down as on the artboard; 0, 0 when the
  pointer is away), `hovered` (Boolean) and `poke` (Trigger). The app
  sets the pointer's properties, so the character reacts at any size and
  for a whole row.
  A theme of contract 1 moves only on a trigger: a change of `state`
  plays one cycle of the new state, `hovered` may play the loop of the
  state while it is true (the flame keeps `off` still), and `poke`,
  `nudge`, `lookX` and `lookY` play their own motion. At rest, and at
  load, the character holds the still pose of its state. So the app sets
  the view model's values before a character's first frame. This rule
  joined contract 1 on 2026-12-04 (#19) with no new version, because no
  app read a theme yet and no theme from outside existed.
  A theme of contract 1 declares all eight states. The enum
  `AgentDetail` lists exactly the detail keys of the manifest.
- **The manifest.** `contract`, `id`, `name`, `version`, `author`,
  `license`, `palette` (each entry a key, a colour and its `on` colour),
  `details` (each a key and a name), and `order`, the first pairs of
  detail and colour.
- **The versions.** The contract only grows. The app reads every
  contract from 1 up. For a key that a later version adds, as
  `listening` (#62), the app sets `idle` on a theme of a lower contract.
  A theme with a higher contract than the app knows, or one that fails to
  load, falls back to the built-in theme, which cannot be removed.
- **The slots.** Each agent of a workspace has a slot, in the order
  the agents are made. Slot 0 is the workspace's main agent: the detail
  of the first pair of `order`, in the workspace's own colour, with the
  `on` colour of the palette entry of that key. Slots 1 and up are the
  agents of the workspace's projects, in the order of the welcome: the
  projects in their order, the agents of each in their order. The core
  deletes no project, so that order is the order of making, and the app
  keeps no map of slots; #108, which adds agents, makes the slot a field
  of the agent from the core. A theme maps a slot n from 1, while
  `order` has an entry n, to that entry, and each later slot to a fixed
  sequence, the same for every workspace. The sequence never uses the
  detail of slot 0, differs in both detail and colour from the slot
  before, and uses each pair without that detail once before any pair
  repeats. It steps the detail and the colour at once; when their counts
  have a common factor, the colour shifts by one more after each full
  round. With one detail or one colour, the rule of the slot before
  gives way. The sequence starts after the last entry of `order`, so
  with more than one entry past the crown a pair of `order` can come
  again before all pairs came: no theme has more than one yet. The
  core keeps the pair that the person picks for a project's main agent,
  as keys of the built-in theme (#112, ADR 0009), and that pair wins
  over the slot when the agent has both keys, the theme has both, and
  the detail is not the one of slot 0, which only a workspace's main
  agent wears. A theme without the keys, or a kept detail of slot 0,
  gives the slot's pair. The sheet of a new project starts on the pair
  of the first slot, from the slot after the last agent on, that no
  agent of the workspace wears. A pick for each theme comes with #93.
  So no agent id enters the format.
- **The binaries.** `characters.riv` and `characters.rev` are committed:
  building them needs a login to a paid Rive workspace, which anyone with
  one can do. Once they exist, a commit that changes `scene.rml` changes
  both binaries too. The binaries were last built with Rive CLI 1.12.0
  (#19); the theme's test was tuned on it and notes another version.

## Consequences

Good:

- A new agent, and a new theme, need no release of the app.
- The source is text: a diff shows what changed, and
  `themes/flame-test.sh` checks the contract, the drawing and the motion
  headless.

Bad:

- Each client depends on the Rive runtime and on its file version.
- A change of the built-in theme after 2027-01-20 costs one paid month
  of Rive, or carries the splash screen.
- Whether the committed binaries match `scene.rml` is review only: the
  CLI opens no built `.riv`, and a build needs a login.
- CI does not install the Rive CLI, so only `make check` on a computer
  with the CLI runs the theme's test. `swift test` of the Mac app loads
  the committed `characters.riv` and checks contract 1 in it, where
  there is a Metal device (ADR 0013).

## Invariants

I-9, added.

## Confirmation

I-9 by its check of the RML. Data only, the contract, the drawing and
the motion by `themes/flame-test.sh`, run by
`make check` where the Rive CLI is installed. The contract in the
committed `characters.riv` also by `CharacterThemeTests` of the Mac
app, where there is a Metal device. The rest is review only.
