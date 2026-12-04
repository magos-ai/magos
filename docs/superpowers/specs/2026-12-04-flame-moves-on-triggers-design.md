# The flame moves only on a trigger — design (#19)

A short design: a change to the built-in theme `themes/flame/` of #18. The
rest of #19, the Rive view in the app and the install of themes, is not in
it.

## Intent

In the window that the owner chose on 2026-12-03, the agents of a workspace
stand as a row of flames in the toolbar. Each flame loops its state on its
own, so the row moves all the time and reads as noise. The owner's rule: a
character moves only on a trigger. At rest, the still pose and the mark of a
state say what the agent does.

## Goals

- At rest, each of the eight states shows its still pose and its mark,
  `working` and `waiting` too.
- A change of state plays one cycle of the new state, then holds its pose.
- The pointer over the character plays the loop of its state.
- The click, the nudge, the look toward the pointer and Reduce Motion work as
  in #18.
- `working` gets a mark of its own, so that it reads apart from `idle` at
  rest.

## Non-goals

- New properties in the view model contract: contract 1 stays.
- The map of the session's statuses to the states of the character: #19.
- The voice states: #62.

## Anti-goals

- A row that moves when nothing happened, as at the opening of a window.
- A state that reads only through motion.

## Decided by the owner

- 2026-12-03, in #19: motion only on a trigger; the triggers are `hovered`
  (the loop of the state, while the pointer stays), `poke`, `nudge`, and
  `lookX` and `lookY`; a change of state plays one cycle, then the still pose.
- 2026-12-04: the flame before the private theme of the owner.
- 2026-12-04: when a row shows (a window opens, a workspace changes), each
  character loads straight in its pose, with no cycle.
- 2026-12-04: `working` gets a mark, chosen on the canvas "Working mark
  options": A, a white badge with three dots in `color`, where the badge of
  `prOpen` sits.
- 2026-12-04: the design below.

## Approaches

- **(chosen) The theme does it, in its state machine.** Each state gets a
  node for one cycle, a node for the loop under the pointer, and its still
  pose. A change of state goes through one shared node, `Change`.
- **The Any State for each change.** Rejected: the Any State of a layer is
  tried before the current state's own transitions, and it refuses only a
  move into the current state. So an Any State move into a cycle that ends
  in its still pose starts the cycle again from that pose, without end
  (checked with the Rive CLI 1.11.0 on a copy of the scene).
- **The app drives `reduceMotion`** (true unless the pointer is over the
  flame or the state just changed). Rejected: the loop jumps to the pose in
  one frame (up to 4094 of 20736 pixels), the app must know how long each
  theme's cycles are, and the input of an accessibility setting gets a
  second meaning.
- **A new trigger in the contract,** fired by the app at a change of state.
  Rejected: the theme can see a change of `state` by itself.

## The design

| Moment | What the character does |
| --- | --- |
| Load | Straight in the still pose of its `state`, from the first frame |
| At rest | The still pose and the mark of its state |
| A change of `state` | One cycle of the new state, then the still pose in 150 ms; under `reduceMotion`, the still pose at once |
| `hovered` true | The loop of its state, while the pointer stays, with the perk of #18 |
| `hovered` false | The still pose in 150 ms; the perk eases back in 150 ms |
| `poke`, `nudge`, `lookX`, `lookY` | As in #18 |
| `reduceMotion` | The still pose at once, and `hovered`, `poke` and `nudge` show nothing, as in #18 |
| `off` | A change into `off` plays its cycle (the "z" floats up once); `hovered` and `poke` show nothing in `off`, as in #18 |

The state machine `Agent`, layer `State`:

- `Entry` → `Boot`, a node of one frame. `Boot` → the still pose of the
  `state` that is set, with no blend. So the app sets the view model's values
  before the character's first frame.
- For each state X: `X-once` plays its loop animation; at the end of one
  cycle (exit time 100 %) it goes to `X-still` in 150 ms. `X-loop` plays the
  same animation; when `hovered` is false it goes to `X-still` in 150 ms.
- From each node of X: when `state` is not X, to `Change`, with no blend.
  `Change` holds the pose it got and goes to `Y-once` for the new state Y in
  150 ms, or to `Y-still` at once under `reduceMotion`.
- From `X-once` and `X-still`: to `X-loop` when `hovered` is true and
  `reduceMotion` is false, in 150 ms; there is no `X-loop` for `off`. Not
  from the Any State: a first frame tries the Any State before `Boot`, so
  a character loaded under the pointer would fade in from the design pose
  (review round 1).
- The Any State: to `X-still` when `state` is X and `reduceMotion` is true,
  at once.
- Each blend of 150 ms exits early: reduce motion or another change takes
  over at once, also inside a blend (the last review pass).

The layers `Nudge`, `Hover`, `Poke` and `Detail` stay as in #18.

The mark of `working`: a white disc, 21 across, with a ring of 2.4 in
`color`, centred at (111, 38) of the artboard, as the badge of `prOpen`;
three dots in `color`, 3.8 across, 5.4 apart. In the still pose they sit
level; in the loop they rise 2 px in turn, as a typing indicator.

## What changes beside the scene

- ADR 0007: a line in *Updates*. Motion only on a trigger is a rule of
  contract 1, for every theme; the app sets the view model's values before
  a character's first frame.
- PDR 0023: "The flame flickers, and faster while the agent works" and the
  motion line change; its line of 2026-12-03 under *Got in the way* is
  answered.
- `docs/superpowers/specs/2026-11-28-agent-characters-design.md`: the
  section *Motion*, the meaning of `hovered`, and the load rule.
- `themes/flame/characters.riv` and `characters.rev`, published again on the
  owner's personal paid workspace, after `rive whoami`.

## Checks

`themes/flame-test.sh` gets these cases, each failing on the scene of #18:

- At rest: each of the eight states, 2 s after one cycle, shows 0 changed
  pixels between two frames 0.5 s apart.
- Load: a character loaded in each state shows its still pose (0 pixels
  from the reduce-motion pose) from the first frames.
- One cycle: after a change, the new state moves during its cycle, and is
  still after it.
- Hover: the loop moves while `hovered` is true, past the first cycle; after
  `hovered` turns false, the pose holds after 150 ms.
- The mark of `working`: its pixels show in the still pose and not in
  `idle`.
- The edges of the artboard, with the mark of `working`, the loop under the
  pointer, the perk and the nudge.

## Left to the builder

The keyframes of the dots, the ids and the layout of the new nodes, and how
the existing cases of `flame-test.sh` change to fit the rule.
