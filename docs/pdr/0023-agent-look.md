# 0023 How agents look

- Status: accepted
- Level: project
- Date: 2026-11-28

## Decision

- Each agent is a small live character: a flame spirit, "Огонёк", with
  two capsule eyes. The flame flickers, and faster while the agent works.
- The detail of an agent is the shape of its flame, one of six: one
  tongue, crown, twin, curl, with an ember, blaze. Its colour is one of
  nine: red, orange, amber, green, teal, blue, indigo, violet, pink. The
  pair of shape and colour names the agent. The main agent starts as
  crown and violet, Development as one tongue and blue, and each new
  agent gets the next free pair. The person can pick another pair.
- The motion shows what the agent does: idle, working, waiting for you,
  PR open, merged, failed, stuck and off, a short nudge when it finishes,
  and stills when the system's Reduce Motion is on.
- The character turns toward the pointer: the flame leans and its eyes
  look where the pointer is in the window, it perks up while its row or
  thread is under the pointer, and a click squashes it and makes it
  blink. The perk and the click show neither in off nor with Reduce
  Motion; the turn always follows the pointer (2026-11-29).
- There is no separate circle avatar: every agent is its flame, at every
  size from 18 px up.
- Themes change the look: a theme is data only, a manifest, the
  characters and some of the words that the app uses. The person
  installs a theme and removes it in the settings; the built-in theme
  stays (#19, PDR 0005).
- The built-in theme is exported on the owner's personal paid Rive
  workspace, so it plays with no splash screen. The voice states,
  listening and speaking, wait for the voice (#62, PDR 0012).

## Rests on

- The owner's choice on 2026-11-28, on mockups of four directions and
  four variants (#18).
- Rive's word that exported files keep working after a plan ends, "Your
  exports will keep working exactly as they do today — forever"
  (https://rive.app/blog/rive-s-new-9-mo-plan). Rive's terms do not say
  it; a written answer from Rive's support is asked for in #18.

## Revisit when

The UI of the thread is designed (PDR 0018), or a person cannot tell two
agents apart at 18 px.

## Options considered

- Four directions: a sphere with a visor, a blob with eyes, a servo
  head, and a circle with eyes only. The circle with eyes led to the
  four cute variants, and the flame was chosen.
- An abstract circle for every other agent and for the small sizes:
  dropped, because the flame reads at 18 px and a pair of shape and
  colour tells the agents apart.
- A theme as a plugin with code: dropped, because a theme from outside
  would run its code inside the app.

## Links

ADR 0007, PDR 0005, PDR 0012, PDR 0015, PDR 0018, #18, #19, #51, #62

## Got in the way

- 2026-12-02 #16: the list shows the seven statuses of the protocol;
  prOpen and merged are no status of a session, and #19 decides the map
  of the eight states of a character.
- 2026-12-03 #81: the frame draws a still SwiftUI flame, ahead of the
  rule of #19: "The flame flickers" does not hold there until the Rive
  view replaces it.
