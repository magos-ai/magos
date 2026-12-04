# The flame moves only on a trigger (#19) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The built-in theme `themes/flame/` holds a still pose at rest,
plays one cycle on a change of state, loops only under the pointer, and
gives `working` a mark of its own.

**Architecture:** All in the Rive source `themes/flame/scene.rml`: the
layer `State` of the state machine `Agent` gets a boot node, a change
node, and three nodes a state (once, loop, still); the marks get a
fourth badge, `Typing`. `themes/flame-test.sh` drives the Rive CLI and
proves each rule. The docs that describe the motion change with it.

**Tech Stack:** Rive CLI 1.12.0 (RML), bash, `python3` only for a
throwaway generator in the scratchpad.

**Spec:** `docs/superpowers/specs/2026-12-04-flame-moves-on-triggers-design.md`

## Global Constraints

- View model contract 1 stays: no property is added, renamed or removed.
- No script and no shader in a theme (I-9); no generator script in the
  repository.
- Each state animation keeps its keys; the loop of a state and its one
  cycle play the same animation.
- Blends: 150 ms into a cycle, out of a cycle into the still pose, and
  out of the loop when `hovered` turns false; none into a still pose
  under `reduceMotion`, none out of `Boot`, none into `Change`.
- The mark of `working`: a white disc 21 across with a ring of 2.4 in
  `color`, centred at (111, 38) of the artboard; three dots in `color`,
  3.8 across, 5.4 apart; level in `working-still`, each rising 2 px in
  turn in the loop.
- Before each publish, `rive whoami` names the owner's personal paid
  workspace, else stop. Never `rive push`. No account id or email in
  `rive.yaml`, `characters.riv` or `characters.rev`.
- Nothing in a commit, an issue or a PR names a private theme of the
  owner.

## Review Focus

1. A state that changes while the pointer is over the flame: the new
   state loops at once, and returns to its pose when the pointer leaves.
2. A state that changes twice inside one cycle (working, then waiting
   0.3 s later): no stuck loop; the last state plays one cycle, then
   holds.
3. `reduceMotion` turned on in the middle of a one-shot cycle or a
   hover loop: the still pose at once.
4. A change of state back to the state that just finished its cycle
   (working, idle, working): the cycle plays again.
5. The mark of `working` at the edge of the artboard with `lookX` at ±1:
   no pixel on the outer ring.

Task 1 and Task 2 hold a test for each line.

---

### Task 1: The layer `State` moves only on a trigger

**Files:**
- Modify: `themes/flame/scene.rml:334-373` (layer `State`)
- Test: `themes/flame-test.sh`

**Interfaces:**
- Consumes: the nodes of #18. Loop nodes `7:40, 7:42, … 7:54`
  (animations `7:1, 7:3, … 7:15`), still nodes `7:41, 7:43, … 7:55`
  (animations `7:2, 7:4, … 7:16`). Enum values of `state`: idle `3:1`,
  working `3:2`, waiting `3:3`, prOpen `3:4`, merged `3:5`, failed `3:6`,
  stuck `3:7`, off `3:8`.
- Produces: the loop nodes of #18 become `X-once` and keep their ids.
  New: `Boot` `7:60` on `idle-still` (`7:2`). `Change` `7:61`, an
  `AnimationState` with no `animationId`. `X-loop` `7:70 … 7:76` in the
  order of the states, none for off, on the same animations as `X-once`.
- The arguments of `flame-test.sh`: with no argument it runs every case,
  as now; `bash themes/flame-test.sh case_load_pose case_once` runs only
  those cases.

The conditions, as the layer of #18 writes them:

```text
state == v:   <TransitionViewModelCondition><TransitionPropertyViewModelComparator><BindablePropertyEnum><DataBindContext sourcePathIds="2:1-2:13" propertyKey="637"/></BindablePropertyEnum></TransitionPropertyViewModelComparator><TransitionValueEnumComparator value="v"/></TransitionViewModelCondition>
state != v:   the same, with <TransitionViewModelCondition opValue="notEqual">
reduceMotion: sourcePathIds="2:1-2:14", BindablePropertyBoolean, propertyKey="634", TransitionValueBooleanComparator value="true|false"
hovered:      sourcePathIds="2:1-2:18", the rest as reduceMotion
exit time:    <StateTransition stateToId="…" duration="150" enableExitTime="true" exitTime="100" exitTimeIsPercetange="true">
```

(`exitTimeIsPercetange` is the CLI's spelling.)

The transitions:

| From | To | When | Blend |
| --- | --- | --- | --- |
| Entry | `Boot` | always | none |
| `Boot` | `X-still` | `state == X` | none |
| `X-once` | `X-still` | exit time 100 % | 150 ms |
| `X-loop` | `X-still` | `hovered == false` | 150 ms |
| `X-once`, `X-loop`, `X-still` | `Change` | `state != X` | none |
| `Change` | `X-once` | `state == X`, `reduceMotion == false` | 150 ms |
| `Change` | `X-still` | `state == X`, `reduceMotion == true` | none |
| Any State | `X-still` | `state == X`, `reduceMotion == true` | none |
| `X-once`, `X-still` | `X-loop` | `hovered == true`, `reduceMotion == false`; not for off (review round 1: not from the Any State, which a first frame tries before `Boot`) | 150 ms |

A throwaway Python script in the scratchpad may write these lines into
the layer; only `scene.rml` is committed. Replace the comment above the
entry with one that names the five rules.

- [ ] **Step 1: Let `flame-test.sh` run named cases.** The last loop takes
  `"$@"` when it is not empty, else the cases that `grep` finds.

- [ ] **Step 2: Write the failing cases.** In `themes/flame-test.sh`,
  after `case_load`, replace `case_moves` with:

```bash
# At rest the character does not move: loaded in each state, 1 s and 1.5 s
# give the same frame. After a change, case_once checks the rest.
case_rest() {
	for s in "${states[@]}"; do
		shot "rest-$s" --data=state="$s" --advance=1s
		n=$(differ "$tmp/rest-$s.png" --data=state="$s" --advance=1.5s)
		[ "$n" = 0 ] || fail "$s moves at rest: $n pixels"
	done
}

# It loads in its pose: frames 1 and 2 with motion are the pose with reduce
# motion, settled (case_still makes still-<state>.png).
case_load_pose() {
	for s in "${states[@]}"; do
		for a in 1 2; do
			n=$(differ "$tmp/still-$s.png" --data=state="$s" --advance="$a")
			[ "$n" = 0 ] || fail "$s loads $n pixels away from its pose at frame $a"
		done
	done
}

# A change plays one cycle, then holds the pose. The longest cycle is idle,
# 6.4 s; at 8.5 s and 9 s, 2 s after it, every state is back in its pose.
case_once() {
	for s in "${states[@]}"; do
		from=idle; [ "$s" = idle ] && from=working
		go=(--data=state="$from" --advance=1s --data=state="$s")
		shot "once-$s" "${go[@]}" --advance=0.1s
		n=$(differ "$tmp/once-$s.png" "${go[@]}" --advance=0.4s)
		[ "$n" -gt 0 ] || fail "$s does not move after a change"
		for t in 8.5s 9s; do
			n=$(differ "$tmp/still-$s.png" "${go[@]}" --advance="$t")
			[ "$n" = 0 ] || fail "$s is $n pixels from its pose $t after a change"
		done
	done
	# a change back to a state that finished its cycle plays it again
	go=(--data=state=idle --advance=1s --data=state=working --advance=3s --data=state=idle --advance=0.05s --data=state=working)
	shot again "${go[@]}" --advance=0.1s
	n=$(differ "$tmp/again.png" "${go[@]}" --advance=0.4s)
	[ "$n" -gt 0 ] || fail "working does not play again after idle"
	# two changes inside one cycle: the last state holds its pose after its cycle
	n=$(differ "$tmp/still-waiting.png" --data=state=idle --advance=1s --data=state=working --advance=0.3s --data=state=waiting --advance=8.5s)
	[ "$n" = 0 ] || fail "working then waiting ends $n pixels from waiting"
}

# Under the pointer the state loops past its first cycle; when the pointer
# leaves, the pose is back after the blends of 150 ms, the perk too.
case_hover_loop() {
	on=(--data=state=working --data=hovered=true --advance=2.5s)
	shot loop "${on[@]}"
	n=$(differ "$tmp/loop.png" "${on[@]}" --advance=0.3s)
	[ "$n" -gt 0 ] || fail "working does not loop under the pointer"
	n=$(differ "$tmp/still-working.png" "${on[@]}" --data=hovered=false --advance=0.2s)
	[ "$n" = 0 ] || fail "working is $n pixels from its pose 0.2 s after the pointer left"
	# a change under the pointer loops the new state, and leaves to its pose
	on=(--data=state=working --data=hovered=true --advance=1s --data=state=waiting --advance=2s)
	shot loop-change "${on[@]}"
	n=$(differ "$tmp/loop-change.png" "${on[@]}" --advance=0.3s)
	[ "$n" -gt 0 ] || fail "waiting does not loop after a change under the pointer"
	n=$(differ "$tmp/still-waiting.png" "${on[@]}" --data=hovered=false --advance=0.2s)
	[ "$n" = 0 ] || fail "waiting is $n pixels from its pose after the pointer left"
	# reduce motion in the middle of the loop: the pose at once, and the perk
	# eases back in 150 ms as in #18
	n=$(differ "$tmp/still-working.png" --data=state=working --data=hovered=true --advance=1.3s --data=reduceMotion=true --advance=0.2s)
	[ "$n" = 0 ] || fail "reduce motion leaves the loop $n pixels from the pose"
}
```

  Declare the loop variables `local`, as the other cases do.

- [ ] **Step 3: Run them on the scene of #18.**
  Run: `bash themes/flame-test.sh case_still case_rest case_load_pose case_once case_hover_loop`
  Expected: `ok still`, then `FAIL: idle moves at rest: <n> pixels`.
  (After the review, `case_rest` is a check of `case_load_pose`, and a
  named run starts with `case_still` by itself.)
  Run each of the other three alone after `case_still`; each must FAIL
  (`case_load_pose` at frame 1, `case_once` at 8.5 s, `case_hover_loop`
  0.2 s after the pointer left).

- [ ] **Step 4: Write the layer `State`** as the table above says. Keep
  the `ExitState` and the node positions on a grid: once at y 120, still
  at y 240, loop at y 360, under the columns of #18; `Boot` at (0, 60),
  `Change` at (0, 480).

- [ ] **Step 5: Run the new cases.**
  Run: `bash themes/flame-test.sh case_load_pose case_once case_hover_loop`
  Expected: four `ok` lines, `still` first. If the CLI refuses `Change` with no
  `animationId`, drop `Change` and give each node of X a transition to
  each `Y-once` and each `Y-still` with the conditions of `Change`,
  record the ruling, and change the spec's lines on `Change` with it.

- [ ] **Step 6: Fit the cases of #18 that need a loop at load.** Run the
  whole test: `bash themes/flame-test.sh`. A case that read a loop of a
  state loaded with no pointer (`case_reduce_mid_run`, the merged probes
  of `case_nudge`, `edge "off"`, `case_state_chain`) gets
  `--data=hovered=true`, or a change into the state, so that its loop
  plays as it did in #18; the frame times stay unless the probe misses.
  Keep each case's check; change no pixel limit. Delete `case_moves`.
  Expected: every line `ok`.

- [ ] **Step 7: Commit.**

```bash
git add themes/flame/scene.rml themes/flame-test.sh
git commit -m "feat(themes): play a state's cycle once on a change and loop it only under the pointer"
```

### Task 2: The mark of `working`

**Files:**
- Modify: `themes/flame/scene.rml` (node `Marks` `5:50`, the 16 state
  animations `7:1 … 7:16`)
- Test: `themes/flame-test.sh` (`case_pose`, `case_edges`)

**Interfaces:**
- Consumes: Task 1's layer; `Typing` shows in `working-once`,
  `working-loop` and `working-still` because they play `7:3` and `7:4`.
- Produces: node `Typing` `5:89` in `Marks`, first child, so that it
  draws on top; children `TypingA` `5:891`, `TypingB` `5:892`,
  `TypingC` `5:893` (dots), then `TypingDisc` `5:894`.

Coordinates are in `Marks`, which sits at artboard (12, 12): the disc at
(99, 26) as `BadgeDisc`; the dots at (93.6, 26), (99, 26), (104.4, 26).
The ring and the dots bind their colour as the body does:
`<DataBindContext sourcePathIds="2:1-2:10" propertyKey="37"/>` in their
`SolidColor`.

- [ ] **Step 1: Write the failing probes.** In `case_pose`, after the
  probe of `prOpen`:

```bash
	probe FF3D7BF0 111,38 --data=state=working --data=color=FF3D7BF0 "${still[@]}"
	probe FFFFFFFF 111,31 --data=state=working "${still[@]}"
	probe FFF5A623 116,38 --data=state=working --data=color=FFF5A623 "${still[@]}"
	probe FF1D1D1D 111,38 --data=state=idle "${still[@]}"
```

  The two dots of `working` take `color`; the disc around them is white;
  `idle` has no mark there.

- [ ] **Step 2: Run it.**
  Run: `bash themes/flame-test.sh case_pose`
  Expected: `FAIL: probe 111,38: want FF3D7BF0, got …`.

- [ ] **Step 3: Draw `Typing`.** Its node opacity is 0, as the other
  marks. Key its opacity in each of the 16 state animations, beside the
  keys of `5:82`: 1 in `working` (`7:3`) and `working-still` (`7:4`), 0
  in the rest. Key the `y` of each dot: 26 in `working-still`; in
  `working` (60 frames), dot A 26 at frame 0, 24 at 10, 26 at 20; dot B
  26 at 15, 24 at 25, 26 at 35; dot C 26 at 30, 24 at 40, 26 at 50; each
  holds 26 at frames 0 and 60.

- [ ] **Step 4: Run it.**
  Run: `bash themes/flame-test.sh case_pose`
  Expected: `ok pose`.

- [ ] **Step 5: Run the whole test.**
  Run: `bash themes/flame-test.sh`
  Expected: every line `ok`. `case_edges` checks `working` with the mark
  at `lookX=-1`; extend `case_edges` with one `edge "working mark"` with `lookX=1` and
  `hovered=true` at the top of dot C (`--advance=1.67s`).

- [ ] **Step 6: Commit.**

```bash
git add themes/flame/scene.rml themes/flame-test.sh
git commit -m "feat(themes): give working a typing mark at rest"
```

### Task 3: The docs, the build, the issue

**Files:**
- Modify: `docs/adr/0007-themes.md` (*Updates*, the line of `hovered` at 63)
- Modify: `docs/pdr/0023-agent-look.md:10,17-19,69-71`
- Modify: `docs/superpowers/specs/2026-11-28-agent-characters-design.md:96,197-240`
- Modify: `themes/flame/characters.riv`, `themes/flame/characters.rev`

**Interfaces:**
- Consumes: the scene of Tasks 1 and 2.
- Produces: the published build of that scene.

- [ ] **Step 1: ADR 0007.** One dated line in *Updates* (2026-12-04,
  #19): in contract 1, a theme moves only on a trigger (`hovered`,
  `poke`, `nudge`, `lookX`, `lookY`, a change of `state`) and holds a
  still pose at rest; the app sets the view model's values before a
  character's first frame. The line of `hovered` says: the loop of the
  state while true.

- [ ] **Step 2: PDR 0023.** Load `craft:product` first. Line 10: the
  flame stands in the pose of its state and moves when something
  happens. Lines 17-19: one cycle on a change, the loop under the
  pointer, the still pose and its mark at rest. Lines 69-71: the rule of #19
  holds in the theme now; the app's still SwiftUI flame stays until the
  Rive view of #19.

- [ ] **Step 3: The spec of #18.** Line 96, `hovered`: the loop of its
  state, and the perk. *Motion*: the row of `working` in its table (205)
  names the typing mark; "the state reads through the motion" (217)
  becomes: the state reads through its still pose and its mark; the
  sentence on blends at load (232) gives way to the table of the new
  spec, with a pointer to it.

- [ ] **Step 4: Check.**
  Run: `PATH=$HOME/go/bin:$PATH make check`
  Expected: it ends with no error, and the theme test prints every case
  `ok`.

- [ ] **Step 5: Publish.** `rive whoami` names the owner's personal paid
  workspace, else stop. Run:
  `rive themes/flame --publish --rev=themes/flame/characters.rev`
  Expected: no `watermarked:` line. Copy `themes/flame/build/characters.riv`
  to `themes/flame/characters.riv`. `strings` on both files shows no
  account id and no email.

- [ ] **Step 6: Commit.**

```bash
git add docs/adr/0007-themes.md docs/pdr/0023-agent-look.md docs/superpowers/specs themes/flame/characters.riv themes/flame/characters.rev docs/superpowers/plans
git commit -m "docs: record that a theme moves only on a trigger, and publish the flame again"
```

- [ ] **Step 7: The issue.** In #19, under the section of 2026-12-03,
  add the decisions of 2026-12-04: the load in the pose, the mark of
  `working` (A), and that the app sets the values before the first
  frame (`craft:github`).
