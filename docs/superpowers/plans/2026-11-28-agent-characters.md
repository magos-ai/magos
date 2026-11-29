# Agent characters in Rive — implementation plan (#18)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The built-in flame theme as a Rive project in `themes/flame/`, on
the view model contract version 1, with its decisions recorded, published as
`characters.riv` with no watermark before 2027-01-20.

**Architecture:** One RML scene (`scene.rml`) holds one artboard `Agent`
with one view model `Agent` and one state machine `Agent`. Its layers switch
the body by `detail`, play the motion by `state` and `reduceMotion`, and play
`nudge`. A bash test drives the Rive CLI headless (`--data`, `--advance`,
`--probe`, `--compare`, `--data-dump`) and runs from `make check` when the
CLI is installed.

**Tech Stack:** Rive CLI 1.11.0 (RML), bash, make. The Apple runtime
`RiveRuntime` only in a throwaway check outside the repository (Task 6).

**As run:** case_verify, case_values and case_transparent were later dropped as covered by case_no_assets, the probes and case_edges; rive.yaml keeps no logs; the per-state cases became one case per kind that loops the states (case_still, case_moves, case_pose, case_body), the five nudge cases one case_nudge, and review round 1 added case_no_assets, case_edges, case_poke_hovered and case_triggers_stop; the ledger records each ruling.

**Spec:** `docs/superpowers/specs/2026-11-28-agent-characters-design.md`,
with its mockup `docs/superpowers/specs/2026-11-28-agent-characters-mockup.html`.

## Global Constraints

- Artboard `Agent`, 144 × 144, `clip="true"`; the body in the central 120 × 120 box (offset 12, 12); the artboard has no background fill.
- View model `Agent`: `color` (Color), `onColor` (Color), `detail` (enum `AgentDetail`), `state` (enum `AgentState`), `reduceMotion` (Boolean), `nudge` (Trigger), and since Task 7 `lookX`, `lookY` (Number), `hovered` (Boolean), `poke` (Trigger). Default state machine `Agent`.
- `AgentState` keys in this order: `idle`, `working`, `waiting`, `prOpen`, `merged`, `failed`, `stuck`, `off`.
- `AgentDetail` keys in this order: `one`, `crown`, `twin`, `curl`, `ember`, `blaze`.
- Palette and `on` colours, `order`, names: exactly the spec's `manifest.json`.
- The off grey is `#A3A8B4`; the nudge spark is `#F5BE3C`; the waiting dot `#F2A93B`, ringed in `onColor`; merged sparks and the PR mark `#2FB45A`; the sweat drop `#7CC7FF`.
- Hop 6 px up (1.5 s), jump 6 px up (1.3 s), nudge 4 px up (0.6 s), lowered from 8, 10 and 8 after review round 1; every shape, motion and mark stays inside the artboard, also when they meet at their tops.
- No script, no shader, no text, no font, no `rive illustrate`, no sample or library art, no traced icon.
- `rive.yaml` holds no `push:`, `pages:` or `illustrate` key at any indent; `rive push` is never run; the files that `rive create` writes are not committed.
- No file, commit, issue or pull request of this repository says a word about a private theme.
- The theme's files are in `themes/flame/`; its test is `themes/flame-test.sh`, outside the folder; the CLI's `build/` is ignored.
- No two layers of the state machine key the same property: `Detail` keys the bodies' opacity, `State` keys a body node and the marks, `Nudge` keys `Character` (the flame and its spark; the marks sit beside it under `Lean`, so the nudge never lifts them), `Hover` keys `Perk` and `Poke` keys `Squash` and the blink of `Gaze`. A layer that ended keeps its last values, so a shared property would freeze the other layer's motion.

## Review Focus

1. The app changes `state` while a transition runs (working → waiting → idle within a second): the character must end in the last state's pose, never stuck in an earlier one. Pinned in Task 3.
2. The app changes `detail` mid-run (the person picks another shape): only the new body shows. Pinned in Task 2.
3. Reduce Motion switched on while a loop plays: the character stops at once. Pinned in Task 3.
4. A light palette colour (amber): the eyes take the dark `on` colour and stay visible. Pinned in Task 2.
5. A light and a dark window: no mark disappears on either. The CLI captures only on its dark background, so the owner checks the light one against the mockup's light/dark switch in Task 6.

---

### Task 1: The theme folder, the contract and its test

**Files:**
- Create: `themes/flame/rive.yaml`, `themes/flame/scene.rml`, `themes/flame/manifest.json`, `themes/flame-test.sh`
- Modify: `.gitignore`, `Makefile`

**Interfaces:**
- Produces: the test helpers in `themes/flame-test.sh` (`dir` is `themes/flame`), used by every later task:
  - `fail <message>`: prints `FAIL: <message>` to stderr, exits 1.
  - `shot <name> <rive flags…>`: writes `$tmp/<name>.png` at `--viewport=144x144 --fit=contain` (a flag `--viewport=WxH` given later wins).
  - `probe <AARRGGBB> <x,y> <rive flags…>`: captures at 144 × 144 and fails unless the `probe x,y` line prints that colour.
  - `differ <ref.png> <rive flags…>`: captures with `--compare=<ref.png>` and prints the number of differing pixels (the `n` of `(n of N)`).
  - Each case is one function `case_<name>`; the script runs them in file order and prints `ok <name>` for each.
- Produces: the names of the contract (Global Constraints) and `themes/flame/rive.yaml` with `name: characters`, so a publish writes `build/characters.riv`.

- [ ] **Step 1: Write the failing test.** `themes/flame-test.sh`, `#!/usr/bin/env bash`, `set -euo pipefail`, the helpers above, and these cases:
  - `case_verify`: `rive "$dir" --verify` exits 0.
  - `case_inspect`: `rive inspect "$dir" --summary` prints `"problems": []`.
  - `case_contract`: `rive "$dir" --data-dump=- --advance=1` prints the view model `Agent` with, each on its line, `"name": "color"` of type `color`, `onColor` of type `color`, `reduceMotion` of type `boolean`, `nudge` of type `trigger`, and the enum values `"values": ["idle", "working", "waiting", "prOpen", "merged", "failed", "stuck", "off"]` and `"values": ["one", "crown", "twin", "curl", "ember", "blaze"]`, with `detail` and `state` of type `enum` and `"enumType": "AgentDetail"` and `"enumType": "AgentState"`.
  - `case_values`: `--data=color=FFEF4560 --data=onColor=FF1E2030 --data=detail=crown --data=state=waiting --data=reduceMotion=true --advance=1 --data-dump=-` shows each of those values back.
  - `case_manifest_matches`: the `"key"` values of `details` in `manifest.json`, in order, equal the `AgentDetail` values of the dump; `palette` has 9 entries.
  - `case_artboard`: the `<Artboard` line of `scene.rml` carries `name="Agent"`, `width="144"`, `height="144"`, `clip="true"` and a `defaultStateMachineId`.
  - `case_no_account`: `rive.yaml` has no line that matches `^[[:space:]]*(push|pages|illustrate)`.
- [ ] **Step 2: Run it.** `bash themes/flame-test.sh` — Expected: FAIL at `case_verify` (no project yet).
- [ ] **Step 3: Write the project.** `rive.yaml` (`name: characters`, logs under `build/`), `manifest.json` exactly as the spec, and `scene.rml` with the artboard (`clip="true"`), the view model `Agent` and its default instance (`color` `FF3D7BF0`, `onColor` `FFFFFFFF`, `detail` `one`, `state` `idle`, `reduceMotion` false), the enums `AgentState` and `AgentDetail`, and the state machine `Agent` with one layer `State` that enters an empty `idle` animation. Write the files by hand: no `rive create`, no generator script.
- [ ] **Step 4: Run it.** `bash themes/flame-test.sh` — Expected: `ok` for every case.
- [ ] **Step 5: Wire the check.** `.gitignore` gets `themes/*/build/`. `Makefile`: `check: check-magos check-mac check-themes`, and `check-themes` runs `bash themes/flame-test.sh` when `command -v rive` finds the CLI, else prints `Skipped themes/: the Rive CLI is not installed.` Run `make check-themes` — Expected: the cases pass. Run it with `PATH` without the CLI — Expected: the skip line, exit 0.
- [ ] **Step 6: Commit.** `feat(themes): add the flame theme's contract and its test`.

### Task 2: The six bodies, the eyes and the glow

**Files:**
- Modify: `themes/flame/scene.rml`, `themes/flame-test.sh`

**Interfaces:**
- Consumes: Task 1's helpers and contract.
- Produces: the layer `Detail` in the state machine `Agent`; the body point `42,94` and the eye point `62,86` (artboard pixels at 144 px), used by Tasks 3 and 4.

- [ ] **Step 1: Write the failing tests** (all with `--data=reduceMotion=true --advance=1`):
  - `case_body_colour`: for `FFEF4560`, `FFF5A623` and `FF3D7BF0`, `probe <colour> 42,94 --data=color=<colour>`.
  - `case_eye_colour`: `probe FFFFFFFF 62,86 --data=color=FF3D7BF0 --data=onColor=FFFFFFFF`, and `probe FF1E2030 62,86 --data=color=FFF5A623 --data=onColor=FF1E2030`.
  - `case_transparent`: `probe FF1D1D1D 4,4` (the CLI's capture background shows through).
  - `case_details_differ`: one shot per detail at 144 px; each of the 15 pairs differs in more than 207 pixels (1 %). At `--viewport=18x18`, each pair differs in more than 0 pixels.
  - `case_detail_change`: `--data=detail=crown --advance=1 --data=detail=twin --advance=1` gives 0 differing pixels against a shot of `--data=detail=twin`.
- [ ] **Step 2: Run them.** Expected: FAIL at `case_body_colour` (no body).
- [ ] **Step 3: Draw.** Import the spec's six paths, the glow and the ember drop into `scene.rml` (inside a node at 12, 12), fill each body from `color`, the eyes from `onColor`, the glow white at 20 %. The layer `Detail` shows only the body whose key `detail` holds. When two shapes are hard to tell apart at 18 px, sharpen their tips and note it for the owner (Task 6).
- [ ] **Step 4: Run them.** Expected: every case `ok`.
- [ ] **Step 5: Commit.** `feat(themes): draw the six flame shapes`.

### Task 3: The states and reduce motion

**Files:**
- Modify: `themes/flame/scene.rml`, `themes/flame-test.sh`

**Interfaces:**
- Consumes: Task 2's points `42,94`, `62,86` and the layer `Detail`.
- Produces: the layer `State` with one motion per `AgentState` key and its still pose under `reduceMotion`.

- [ ] **Step 1: Write the failing tests.** For each of the eight states:
  - `case_still_<state>`: with `--data=reduceMotion=true`, shots at `--advance=1s` and at `--advance=2s` (one second apart) differ in 0 pixels.
  - `case_moves_<state>`: with motion on, shots at `--advance=1` and at `--advance=1 --advance=0.3s` differ in more than 0 pixels.
  - `case_pose_<state>` (every state but `idle`): its still pose differs from idle's still pose in more than 62 pixels (0.3 %).
  - `case_body_<state>`: `probe FFA3A8B4 42,94` for `off`, and `probe FF3D7BF0 42,94` for the other seven, with `--data=color=FF3D7BF0 --data=reduceMotion=true`.
  Plus:
  - `case_state_chain`: with `reduceMotion=true`, `--data=state=working --advance=0.2s --data=state=waiting --advance=0.2s --data=state=idle --advance=1` differs from a shot of `idle` in 0 pixels.
  - `case_reduce_mid_run`: with motion on in `working`, `--advance=1 --data=reduceMotion=true --advance=0.2s` and the same with `--advance=0.5s` differ in 0 pixels.
- [ ] **Step 2: Run them.** Expected: FAIL at the first `case_moves_*` (no motion yet).
- [ ] **Step 3: Animate.** Draw the eye poses and the marks and key the motion as the spec's table and the mockup show, with the Global Constraints' colours and heights. Marks are paths; the "z" is a path.
- [ ] **Step 4: Run them.** Expected: every case `ok`.
- [ ] **Step 5: Commit.** `feat(themes): animate the eight states and reduce motion`.

### Task 4: The nudge

**Files:**
- Modify: `themes/flame/scene.rml`, `themes/flame-test.sh`

**Interfaces:**
- Consumes: Task 3's layer `State`.
- Produces: the layer `Nudge`, fired by the trigger `nudge`.

- [ ] **Step 1: Write the failing tests** (a nudge is `--data=nudge=1` after `--advance=1`):
  - `case_nudge_plays`: in `idle` with motion on, a shot 0.15 s after the nudge differs from a shot at the same time with no nudge in more than 0 pixels.
  - `case_nudge_returns`: the same, 1.5 s after the nudge: 0 differing pixels.
  - `case_nudge_off`: in `off`, 0.15 s after: 0 differing pixels.
  - `case_nudge_reduced`: with `reduceMotion=true`, 0.15 s after: 0 differing pixels.
  - `case_nudge_merged`: in `merged` with motion on, 0.15 s after: more than 0 differing pixels, and `probe` finds the gold `FFF5BE3C` at the spark's centre.
- [ ] **Step 2: Run them.** Expected: FAIL at `case_nudge_plays`.
- [ ] **Step 3: Animate.** The bounce 4 px up in 0.6 s (8 px as first planned) and a gold four-point spark that turns and fades at the top right, on the layer `Nudge` and the wrapper node, so that the state's loop keeps its time.
- [ ] **Step 4: Run them.** Expected: every case `ok`.
- [ ] **Step 5: Commit.** `feat(themes): add the nudge`.

### Task 5: The decisions on record

**Files:**
- Create: `docs/adr/0007-themes.md`, `docs/pdr/0023-agent-look.md`
- Modify: `docs/pdr/0005-extensions.md`, `docs/PRODUCT.md` (line 85 and the index), `docs/ARCHITECTURE.md` (codemap, the `make check` line, a new I-9, the ADR index), `CLAUDE.md` (Commands)

- [ ] **Step 1: Write ADR 0007** (first numbered 0003; #66 took 0003 to 0006 first) "Themes: a data-only folder on a view model contract", in the form of ADRs 0001 and 0002, with the spec's *Where things go*, *The view model contract*, *The theme format*, the version rule, the slot rule, the committed binaries (who can rebuild them, one commit for source and binaries, match is review only), the dependency on the Rive runtime with the alternative weighed (native SwiftUI animation per character), and the CLI version 1.11.0. It extends the layout of ADR 0002.
- [ ] **Step 2: Write PDR 0023** "How agents look" by `craft:product`'s `store.md`: decisions 2 to 5 and 7 of the spec; *Rests on*: the owner's choice on 2026-11-28 (#18); *Revisit when*: the UI of the thread is designed (PDR 0018). Add its line to the index of `docs/PRODUCT.md`.
- [ ] **Step 3: Rewrite PDR 0005** by `store.md` for a changed decision: a third kind of extension, themes, data only (#19); the old sentence goes under `## Updates` and *Options considered*. Correct `docs/PRODUCT.md` line 85 and the PDR's index line.
- [ ] **Step 4: Update `docs/ARCHITECTURE.md`.** `themes/` in the codemap; `make check` checks `apps/` and `themes/`; the invariant:
  - **I-9** (first numbered I-8). A theme in this repository holds no script and no shader. Check: grep `<(Script|ShaderAsset|CodeFile|LibraryCodeFile|CodeComponent)` in `themes/`. ADR: 0003. (`make check` also refuses script files, in CI too.)
  And ADR 0007 in its index. `CLAUDE.md`, Commands: `make check-themes` runs the theme's test with the Rive CLI (`brew install --cask rive-app/tap/rive-cli`), and skips without it; CI does not install it, so for the themes `make check` does more than CI.
- [ ] **Step 5: Verify.** `bash <craft>/skills/architecture/scripts/invariants.sh` — Expected: I-9 PASS. `make check` — Expected: passes.
- [ ] **Step 6: Commit.** `docs: record the theme format and how agents look`.

### Task 6: The owner's look, the runtime check and the publish

**Files:**
- Create: `themes/flame/characters.riv`, `themes/flame/characters.rev`

- [ ] **Step 1: Screenshots for the owner.** For each state × each shape (48), at 144, 44 and 18 px, into `themes/flame/build/review/`, and one contact sheet. The owner compares it with the mockup (light and dark) and says yes, or what to change. Changes go back to Tasks 2 to 4.
- [ ] **Step 2: Login gate.** The owner runs `! rive login` and sets the personal paid workspace with `rive workspace`. `rive whoami` must name that workspace; else stop.
- [ ] **Step 3: First publish.** `rive whoami` names the personal paid workspace, else stop. `rive themes/flame --publish` — Expected: `build/characters.riv`, and no `watermarked:` line.
- [ ] **Step 4: Runtime check, thrown away.** In the scratchpad, a SwiftPM macOS app with `RiveRuntime` (the latest release of `rive-app/rive-ios`) loads that file, creates the default instance of `Agent`, sets each property and each key of both enums, reads each back, and shows the eight states in one window for the owner to glance at. Any mismatch goes back to Tasks 1 to 4. Nothing of it is committed.
- [ ] **Step 5: Final publish and backup.** `rive whoami` names the personal paid workspace, else stop. `rive themes/flame --publish --rev=themes/flame/characters.rev` — Expected: no `watermarked:` line; then copy `build/characters.riv` to `themes/flame/characters.riv`. `strings` on both files shows no account id and no email. `characters.rev` opens in the editor.
- [ ] **Step 6: Verify.** `make check` — Expected: passes.
- [ ] **Step 7: Commit.** `feat(themes): publish the flame theme`. From here on, a commit that changes `scene.rml` changes both binaries too.

### Task 7: The reaction to the pointer (added on 2026-11-29)

**Files:**
- Modify: `themes/flame/scene.rml`, `themes/flame-test.sh`, `themes/flame/characters.riv`, `themes/flame/characters.rev`, `docs/adr/0007-themes.md`, `docs/pdr/0023-agent-look.md`

**Interfaces:**
- Produces: `lookX`, `lookY` (Number, −1 to 1), `hovered` (Boolean), `poke` (Trigger) in the view model `Agent`; a node `Lean` around `Character` (rotation bound to `lookX`, scale keyed by the layer `Hover`), a node `Gaze` around `Eyes` (x and y bound to `lookX` and `lookY`, scaleY keyed by `poke`).

- [ ] **Step 1: Write the failing tests:** the contract lists the four properties; `case_look` (lookX 1 and −1 differ from 0 and from each other; lookX 5 equals lookX 1); `case_hover` (shows with motion; not with reduce motion; not in off); `case_poke` (plays, returns, not in off, not with reduce motion).
- [ ] **Step 2: Run them.** Expected: FAIL at the contract.
- [ ] **Step 3: Draw.** Add the properties, `Lean`, `Gaze`, the converters, and the layer `Hover` (rest, hovered), with the poke as built later on a layer `Poke` of its own; shift the keyed `Eyes` y by +30 into `Gaze`, and the keyed `Character` y by −116 into `Lean`.
- [ ] **Step 4: Run them.** Expected: every case `ok`.
- [ ] **Step 5: Publish again** after `rive whoami`; the runtime check reads the new properties back; `strings` clean.
- [ ] **Step 6: Records.** ADR 0007 and PDR 0023 name the four properties; #19 sends them.
- [ ] **Step 7: Commit.** `feat(themes): turn the flame toward the pointer`.
