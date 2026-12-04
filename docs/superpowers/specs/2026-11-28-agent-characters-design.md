# Agent characters in Rive — design (#18)

**Problem:** The person sees an agent only as a name: at a glance there is
no way to tell which agent it is and whether it thinks, waits for an answer
or has a merged pull request. The art must be exported while the Rive plan is
paid, before 2027-01-20.
**Touches:** `apps/mac/Sources/Magos/MagosApp.swift:1` is the only Swift
file (one window, no resources, no Rive); `docs/pdr/0005-extensions.md:9`
allows two kinds of extension only; `docs/pdr/0015-clients.md:19` names the
characters' style for #51; #19 shows the characters in the app.

**Verdict** of the product panel (Fable and Codex, 2026-11-28): do it another
way — a narrow slice before the deadline, the rest when its agents come.
The owner took the narrow slice; later answers below narrowed it further.

## Intent

Each agent has a small live character. Its colour and shape say which agent
it is; its motion says what the agent does now. It reads in the thread, the
session list, the tray and a status line, from 18 px up.

One rig serves every theme: the animations are drawn once, and the colour,
the detail and the state are view model properties. A new agent needs no new
export. A theme from outside this repository replaces the characters with
its own, on the same contract.

## Goals

- The built-in theme: a flame spirit, six shapes, nine colours, the states
  of M1, a nudge and a reduce-motion mode.
- The view model contract and the theme format, version 1, written down, so
  other themes follow them.
- The theme's source is text in this repository; its `.riv` is published on
  the owner's paid personal workspace; the editor's `.rev` is kept.
- The product decisions written as PDRs, the structure as an ADR.

## Non-goals

- Showing the characters in the app, and installing or removing themes: #19.
- The voice states, listening and speaking: #62.
- The list of string keys that a theme may replace: #19.
- Any theme that lives outside this repository.

## Anti-goals

- A shape or colour that needs 44 px to read: at 18 px the shape and the
  colour must still tell two agents apart.
- A copy of another product's characters. The reference was Grok Bot's
  mechanic (shape plus colour, motion shows the state); the drawing, the
  eyes and the motion are ours.
- Anything in this repository that comes from a third party's art, or a
  word about a private theme.

## Decided by the owner on 2026-11-28

1. Scope: the rig, the states of M1 (working, waiting for you, PR open,
   merged, failed, stuck; #16), idle and off, a nudge, reduce motion. Voice
   states wait in #62.
2. The look: "Огонёк", a small flame spirit with two capsule eyes; the flame
   flickers, faster while it works (since #19, only in the cycle that a
   trigger plays). Chosen from four directions and then four cute variants,
   on mockups.
3. The detail of an agent is the shape of its flame, one of six. Its colour
   is one of nine. The two together name the agent.
4. No circle avatar: every agent, at every size, is its flame.
5. Themes are data only — a manifest, the characters, string overrides —
   installed and removed in the settings, all in M1 (#19).
6. The source is RML built with the Rive CLI, in this repository.
7. The `.riv` is published on the owner's personal paid workspace.

## Approaches considered

- **RML with the Rive CLI (chosen).** The scene is text: reviewable diffs,
  checks offline (`--verify`, `inspect`, `--screenshot`, `--data-dump`), and a
  fix after the plan ends needs one paid month only for the publish.
- **The desktop editor through its MCP server.** The source would be the
  binary `.rev`: no diffs, no review, and every change needs the editor.
- **The owner draws in the editor.** The owner's hours, and the same binary
  source.

## The view model contract, version 1

One artboard `Agent`, 144 × 144, with its default state machine `Agent`.
The body sits in the central 120 × 120 box; the 12 px margin holds the marks
and the motion, and the artboard clips at its edge (`clip="true"`; Rive's
default is `false`). Its view model `Agent`:

| Property | Type | Set by the app | Meaning |
| --- | --- | --- | --- |
| `color` | Color | the agent's colour from the theme's palette | the body |
| `onColor` | Color | that palette entry's `on` colour | the eyes, and a ring where a mark overlaps the body |
| `detail` | enum `AgentDetail` | the agent's detail key | which shape (in another theme, which detail) |
| `state` | enum `AgentState` | the session's state | the still pose and the mark; one cycle on a change (#19) |
| `reduceMotion` | Boolean | the system's Reduce Motion | each change of state is instant; no cycle, no loop under the pointer |
| `nudge` | Trigger | when an agent finishes | one short motion |
| `lookX`, `lookY` | Number, −1 to 1 | where the pointer is, from the character's centre, over the whole window: +x is the pointer to the right of the character's centre and +y the pointer below it (y grows down, as on the artboard); 0, 0 when the pointer is away | the flame leans (up to ±6°) and the eyes turn (4 px across, 3 px up and down) toward it |
| `hovered` | Boolean | the row or the thread of this agent is under the pointer | the flame perks up and plays the loop of its state (#19) |
| `poke` | Trigger | a click on the row, the thread or the character | a squash and a blink |

The owner added `lookX`, `lookY`, `hovered` and `poke` on 2026-11-29, before
any app reads contract 1. With `reduceMotion`, and in `off`, `hovered` and
`poke` show nothing; `lookX` and `lookY` still turn the character, since
they follow the person's own hand.

`AgentState` keys: `idle`, `working`, `waiting`, `prOpen`, `merged`,
`failed`, `stuck`, `off`. A theme of contract 1 declares all eight; it may
draw any of them as its idle pose. A later version adds keys, as `listening`
and `speaking` (#62): for a theme whose `contract` is lower than the version
that added a key, the app sets `idle` instead.

`AgentDetail` keys belong to each theme. The enum in the `.riv` lists exactly
the detail keys of its manifest.

## The theme format, version 1

A theme is a folder. The app reads three files and ignores the rest:

- `manifest.json`, as below;
- `characters.riv`, on the contract above;
- `strings.json`, optional: new text for keys of a closed list (#19).

Data only: a theme's `.riv` holds no script (Luau, AnimaScript) and no
shader, and its text, if any, has a font that its licence lets the theme
ship. For this repository the check is an invariant; for a theme from
outside, #19 refuses one that breaks it.

The contract only grows. The app reads every contract from 1 up; a theme
with a higher `contract` than the app knows, or one that fails to load, falls
back to the built-in theme, which cannot be removed.

The built-in theme's `manifest.json`:

```json
{
  "contract": 1,
  "id": "flame",
  "name": { "en": "Flame", "ru": "Огонёк" },
  "version": "1.0.0",
  "author": "Magos",
  "license": "Apache-2.0",
  "palette": [
    { "key": "red", "hex": "#EF4560", "on": "#FFFFFF" },
    { "key": "orange", "hex": "#FF7A2F", "on": "#FFFFFF" },
    { "key": "amber", "hex": "#F5A623", "on": "#1E2030" },
    { "key": "green", "hex": "#2FB45A", "on": "#FFFFFF" },
    { "key": "teal", "hex": "#14B8A6", "on": "#FFFFFF" },
    { "key": "blue", "hex": "#3D7BF0", "on": "#FFFFFF" },
    { "key": "indigo", "hex": "#5B5FE8", "on": "#FFFFFF" },
    { "key": "violet", "hex": "#8A5CF5", "on": "#FFFFFF" },
    { "key": "pink", "hex": "#F04FA0", "on": "#FFFFFF" }
  ],
  "details": [
    { "key": "one", "name": { "en": "One tongue", "ru": "Язычок" } },
    { "key": "crown", "name": { "en": "Crown", "ru": "Корона" } },
    { "key": "twin", "name": { "en": "Twin", "ru": "Двойной" } },
    { "key": "curl", "name": { "en": "Curl", "ru": "Завиток" } },
    { "key": "ember", "name": { "en": "With an ember", "ru": "С угольком" } },
    { "key": "blaze", "name": { "en": "Blaze", "ru": "Костёр" } }
  ],
  "order": [["crown", "violet"], ["one", "blue"]]
}
```

**What the app stores for an agent's look.** A slot number, given in the
order the agents are made: the main agent is slot 0, Development slot 1.
A theme maps slot n to the n-th pair of its `order`. After the list, each
next slot takes a free pair whose shape and colour both differ from the slot
before it; a pair that the person picked by hand counts as taken. When all
pairs are taken, they are reused from the start. The person can pick another
pair for an agent, per theme. So no agent id enters the format, and a switch of
theme keeps each agent apart from the others. #19 builds it.

The built-in theme has no `strings.json`: it keeps the app's own words.

## The drawing

From the approved mockup, `2026-11-28-agent-characters-mockup.html` next to
this file, in the 120 × 120 body box (SVG path data, y down; the artboard
offsets the box by 12 px):

```text
one    M60 8 C68 30 96 44 96 70 C96 92 80 104 60 104 C40 104 24 92 24 70 C24 44 52 30 60 8 Z
crown  M60 10 C64 22 70 27 75 18 C79 33 96 45 96 70 C96 92 80 104 60 104 C40 104 24 92 24 70 C24 45 41 33 45 18 C50 27 56 22 60 10 Z
twin   M47 12 C51 24 57 28 60 31 C63 28 69 24 73 12 C81 34 96 46 96 70 C96 92 80 104 60 104 C40 104 24 92 24 70 C24 46 39 34 47 12 Z
curl   M80 8 C67 13 69 29 77 37 C89 47 96 57 96 72 C96 93 80 104 60 104 C40 104 24 93 24 72 C24 49 43 37 54 27 C62 19 69 10 80 8 Z
ember  M60 26 C68 42 94 52 94 75 C94 94 80 104 60 104 C40 104 26 94 26 75 C26 52 52 42 60 26 Z
       plus a floating drop: M60 4 C63 10 66 12 66 16 A6 6 0 0 1 54 16 C54 12 57 10 60 4 Z
blaze  M60 8 C66 26 78 34 84 40 C86 34 88 30 92 26 C98 40 98 56 96 70 C96 92 80 104 60 104 C40 104 24 92 24 70 C22 56 22 40 28 26 C32 30 34 34 36 40 C42 34 54 26 60 8 Z
glow   M60 54 C70 66 80 74 80 86 C80 96 71 101 60 101 C49 101 40 96 40 86 C40 74 50 66 60 54 Z   (white, 20 % opacity)
eyes   two capsules 8.8 × 17, radius 4.4, centred at (50, 74) and (70, 74), in onColor
```

The body takes `color`; the eyes take `onColor`. The six bodies share one
set of eyes and one glow, and only the body of the current `detail` shows.
When two shapes are hard to tell apart at 18 px, the builder may sharpen
their tips, and shows the change to the owner with the screenshots.

## Motion

The mockup holds the poses, the marks and the timing; it plays them and
shows reduce motion and a dark window.

Since #19, a character moves only on a trigger
(`docs/superpowers/specs/2026-12-04-flame-moves-on-triggers-design.md`):
the loop of a state in the table plays once on a change into that state,
and while `hovered` is true; at rest the character holds the still pose
and the mark of its state.

| State | Body | Eyes | Mark |
| --- | --- | --- | --- |
| idle | breathes (scale 1 → 1.035/0.975, 3.4 s); slow flicker (skew ±4°, 1.6 s) | drift left and right, blink every ~4 s | — |
| working | quick nod (0.7 s); fast flicker (0.5 s) | narrowed to 72 %, read left to right | a typing badge: a white disc ringed in `color`, three dots in `color` that rise in turn (#19) |
| waiting | hops 6 px up (1.5 s) | 21 high instead of 17 | a pulsing ring in `color`; an amber dot (#F2A93B) top right, ringed in `onColor` |
| prOpen | sways ±5° | look up and to the side | a pull-request badge: a white disc, green mark |
| merged | jumps 6 px up once a cycle (1.3 s) | happy arcs | green sparks |
| failed | sags | `>` `<` | a light-blue sweat drop slides down |
| stuck | sways | small, looking up | a swirl in `color` spins above |
| off | still; the body grey (#A3A8B4) | closed arcs | a grey "z", drawn as a path, floats up |

Marks never depend on the window's background: they take `color`, a fixed
mid-tone, or a ring in `onColor` where they overlap the body. Every mark is a
path or a shape: no text, so no font.

At 18 px the agent must read; the state reads through its still pose, its
mark and the text that the app shows beside the character. A mark may be lost at 18 px.

Every shape, with its motion and marks, stays inside the 144 × 144
artboard, also when a hop or a jump, the perk of `hovered` and a nudge meet
at their tops: the hop and the jump are 6 px, the flicker stretches 2 %, the
ring of waiting grows to 1.15 and the sparks of merged to 1, and the
`ember` drop is smaller (0.85) with its top at 8, like the other tips
(lowered after review round 1, 2026-11-29). `hovered` scales the body only,
not the marks, by 1.03; `poke` squashes the body only, on a node of its own,
so a click on a hovered row starts from the perk. The poke and the nudge
stop at once when `reduceMotion` or `off` comes, and the perk eases back in
150 ms. The marks sit beside the flame, so the nudge lifts the flame only.
A character loads straight in its pose. Under `reduceMotion`, a change of
state is instant; with motion, it plays one cycle of the new state,
blended in 150 ms, and then holds the still pose (#19). The perk eases back
in 150 ms in both cases.

`nudge`: one bounce 4 px up (0.6 s) and a gold four-point spark
(#F5BE3C) that turns and fades at the top right, then back to the state. It
plays over every state but `off`; over `merged` the gold spark and the green
sparks both show. With
`reduceMotion`, each state is its pose, still: no loop, no flicker, the marks
shown without motion, and `nudge` does nothing.

## Where things go

- `themes/flame/`: `rive.yaml`, `scene.rml`, `manifest.json`, and the
  committed `characters.riv` and `characters.rev`. `themes/` is a new
  top-level folder for the themes that this repository ships. It extends the
  layout of ADR 0002: `packages/` is for code that two apps use, and a theme
  holds no code. It is not under `apps/mac`, because the iPhone app (#26)
  ships the same theme and the theme's check needs no macOS.
- The `.riv` needs a login to a paid workspace to build: anyone with one can
  rebuild it. The `.rev` needs a login too; it is kept as a hedge, so the
  drawing opens in the editor even if the young CLI changes. Once the
  binaries exist, a commit that changes `scene.rml` changes both binaries
  too; whether they match the source is review only.
- `themes/flame-test.sh`: the theme's test, beside the folder and not in
  it, so that no app that ships the folder ships the script.
- `.gitignore`: `themes/*/build/`.
- `docs/ARCHITECTURE.md`: `themes/` in the codemap; `make check` covers it;
  a new invariant: no script or shader in a theme, checked by a grep for
  the RML elements `<Script…>`, `<ShaderAsset>` and the code elements
  under `themes/`. A `.luau` or `.wgsl` file dropped into the folder is
  built with no element, so `make check` also refuses such a file, and
  the theme's test checks the build's embedded assets.
- `make check`: `rive themes/flame --verify` and
  `rive inspect themes/flame --summary` with no problems, when the Rive CLI
  is installed; without it the check says that it skipped the theme. CI does
  not install the Rive CLI. `CLAUDE.md` says so in Commands.
- PDR 0023 "How agents look": decisions 2 to 5 and 7 above.
- PDR 0005 rewritten: a third kind of extension, themes, data only.
  `docs/PRODUCT.md` line 85 ("a format of its own for extensions") and its
  index line change with it.
- ADR 0007 "Themes: a data-only folder on a view model contract": the
  folder, the contract and the format version 1, the version rule, the slot
  rule, the committed binaries, the dependency on the Rive runtime (the
  alternative weighed: native SwiftUI animation per character), and the Rive
  CLI version used (1.11.0).

## Licence and account

The drawing is original and goes under Apache-2.0 (I-7). So:

- no `rive illustrate`, no sample, no library import, no traced icon: the
  pull-request badge is drawn here;
- the files that `rive create` writes (`AGENTS.md`, `CLAUDE.md`) are not
  committed;
- the publish counts against the owner's personal paid workspace, never a
  team one; there is no `rive push`;
- `rive.yaml` holds no `push:`, `pages:` or `illustrate` ids, and `strings`
  on both binaries shows no account id or email before the commit.

## Checks

- `rive themes/flame --verify`, and `rive inspect themes/flame --summary`
  with no problems.
- For each state and each shape: a screenshot at 144, 44 and 18 px
  (`--viewport`, `--fit=contain`, `--data=state=…`, `--data=detail=…`), and
  `--data-dump` shows the values that were set. With `reduceMotion` on, two
  screenshots of one state a second apart are the same.
- The owner compares the screenshots with the mockup before the publish.
- A first publish, then a throwaway app in the scratchpad loads that
  `characters.riv` with the current Apple runtime (`RiveRuntime`), sets each
  property and renders each state. It finds a mismatch between the CLI and
  the runtime before the plan ends. Nothing of it is committed.
- The final `characters.riv` has no watermark, before 2027-01-20, and
  `characters.rev` opens in the editor.
- The owner runs `! rive login` once and sets the personal paid workspace
  with `rive workspace`; before each publish the agent checks `rive whoami`
  and stops if the workspace is not that one.

## Left to the builder

The keys, the eases and the durations within the table above; how the
`detail` layer switches the bodies; how the grey of `off` is drawn; the size
of the marks.
