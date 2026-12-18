# 0016 Which motion of the apps Rive draws

- Status: accepted
- Date: 2026-12-18

## Context

The agents' characters are a theme on a Rive view model contract
(ADR 0007), and the Mac app plays them with rive-ios (ADR 0013). The
Rive plan that exports with no splash screen is paid until 2027-01-20,
and a later export costs one month of Cadet, $17 (#62). #80 asked which
other motion of the Mac app, and later of the iPhone app (#26), to draw
in Rive before then.

The rest of the window's motion is the motion of controls. Today the
switcher's stack fans out and a tile of the rail answers the pointer
(`WorkspaceRail.swift`), loading is a `ProgressView`, and an empty
workspace shows its main agent's character (`AgentPane.swift`). Planned
are a new tile on the rail and a new tab, sheets, popovers, menus, the
inspector and notifications (PDR 0026). These are system views: Rive
draws only into a view of its own, which takes no click and no
accessibility (`AgentCharacter.swift`).

A probe measured the cost of Rive (#80): an AppKit window with N
characters of `themes/flame/` at 48 pt, rive-ios 6.31.0, a release
build on an M4 Pro with its built-in display, the default frame rate,
one run for each row, the CPU of the process only. With each view
paused at its settle, as in the app, the runtime and the file take
about 9 MB, and each more character about 0.3 MB and no CPU: 61.5 MB
of footprint for 120. With the views never paused, the process holds
about 115 MB more, and takes about 14 % of a core for one character
and 45 % for ten. Both fall back when the views pause. The probe does
not show the time of the GPU and of the window server, the cause of
the 115 MB, the iPhone, or a scrolling list.

## Options considered

- Rive only for the characters, SwiftUI and AppKit for every other
  motion: chosen.
- Rive also for the drawings of the apps, as an empty state, the first
  run or a celebration, in a `.riv` of the apps outside `themes/`, as
  the design of #19 planned, a second `File` on the same `Worker`: a
  theme cannot replace an animation of the app. Dropped, because the
  drawn things that it would hold are a character already, or still:
  an empty workspace shows its character, a merge has the character's
  state `merged` of contract 1, and #51 draws the other empty states as
  still drawings (PDR 0015). A `.riv` outside `themes/` would also leave
  the check of I-9, while the runtime runs scripts (ADR 0013).
- Rive for all motion of the apps: dropped, because the controls are
  system views, and SwiftUI gives their motion, the system's timing and
  Reduce Motion with no runtime.
- A trigger `appear` in the contract, played once when an agent is
  made: dropped on 2026-12-18 (#80), because the transition of its tile
  or its tab is enough.
- The voice states of #62, drawn and exported before the plan ends:
  dropped on 2026-12-18 (#80), because the voice has no design yet
  (PDR 0012), and speaking lasts as long as the talk, against a motion
  only on a trigger (ADR 0007), so a drawing now could need a second
  paid month anyway.

## Decision

We will draw in Rive only the agents' characters, as a theme
(ADR 0007). Every other motion of the Mac app and the iPhone app is
SwiftUI or AppKit, with the system's transitions and springs. Under
`accessibilityReduceMotion`, a motion across the window or in depth, as
a slide, a zoom or a fan, is still or a cross-fade, as the switcher's
stack does. A lasting state of an agent, as working, is its
character's still pose and mark (PDR 0023), and a wait for the app's
own data is the system's `ProgressView`. A drawing of an empty state
is still (#51). A drawn thing that should come alive is a character: a
new state or a new trigger of the contract, not an animation of the
app.

Where no Rive view runs, as the tray, a notification, a widget or a
Live Activity (#75), no character moves. A still image of a pose,
which the Rive CLI renders (`themes/flame-test.sh`), is decided there.

Nothing more is exported before 2027-01-20.

## Consequences

Good:

- One `.riv`, one export and one kind of Rive view: the theme's.
- The motion of the controls follows the system's timing and Reduce
  Motion, costs no Rive view, and changes with no Rive plan.

Bad:

- Nothing but a character moves as a drawing. A drawing that should
  move needs this decision again.
- A change of a character after 2027-01-20, as the voice states of
  #62, costs one paid month of Rive, or carries the splash screen
  (ADR 0007).

## Invariants

None.

## Confirmation

Review only.
