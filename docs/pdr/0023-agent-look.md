# 0023 How agents look

- Status: accepted
- Level: project
- Date: 2026-11-28

## Updates

- 2026-12-04 #19: Decision. Was: "two capsule eyes. The flame flickers, and faster while the agent works."
- 2026-12-04 #19: Decision. Was: "The motion shows what the agent does: idle, working, waiting for you, PR open, merged, failed, stuck and off, a short nudge when it finishes, and stills when the system's Reduce Motion is on."
- 2026-12-04 #19: Decision. Was: "it perks up while its row or thread is under the pointer".
- 2026-12-04 #19: Decision, the map of the states. Was: no map from the sessions to the states.
- 2026-12-04 #19: Decision, themes. Was: "stays (#19, PDR 0005)."
- 2026-12-06 #104: Decision, which main agent. Was: "The main agent starts as crown and violet".
- 2026-12-07 #103: Decision. Was: "The main agent of a workspace starts as crown and violet, Development as one tongue and blue, and each new agent gets the next free pair.", "The state of an agent comes from the sessions of its workspace", and "every agent is its flame, at every size from 18 px up."
- 2026-12-08 #112: Decision. Was: "The agents of its projects take the theme's pairs in order, then a fixed sequence that uses each pair without the crown once before any repeats (ADR 0007). The person can pick another pair."
- 2026-12-28 #15: Decision, the map of the states. Was: "a session waits, waiting".
- 2026-12-29 #41: Decision, the map of the states. Was: no word on the steps of a task, and "A session that ends done while the app runs plays one nudge".

## Decision

- Each agent is a small live character: a flame spirit, "Огонёк", with
  two capsule eyes. It stands in the pose of its state and moves only
  when something happens.
- The detail of an agent is the shape of its flame, one of six: one
  tongue, crown, twin, curl, with an ember, blaze. Its colour is one of
  nine: red, orange, amber, green, teal, blue, indigo, violet, pink. The
  pair of shape and colour names the agent. The main agent of a
  workspace is the crown in the workspace's own colour, so the switcher
  and its main agent are one colour. The person picks the shape and the
  colour of a project's main agent in the sheet that makes the project
  (#112), and the core keeps them, so each client shows the same pair.
  The sheet starts on the first free pair: in the order of the theme's
  pairs, then of a fixed sequence that uses each pair without the crown
  once before any repeats, the first that no agent of the workspace
  wears (ADR 0007). Two agents may wear one pair. An agent with no kept
  pair takes the pair of its place in that order. A pick after the add
  comes with the themes and the agent's settings (#93, #115).
- The pose and the mark of each state show what the agent does: idle,
  working, waiting for you, PR open, merged, failed, stuck and off. A
  change of state plays one cycle of the new state, a short nudge plays
  when the agent finishes, and the character loads in its pose; at rest
  it holds still. With the system's Reduce Motion, each change is
  instant (2026-12-03).
- The state of an agent comes from its own sessions, by the first row
  that holds: no link to the core, off; a session waits with a question
  or with a reply that was not seen, and its task does not finish
  (PDR 0029), waiting; a session starts or works, working; no runner online, off;
  the session that ended last by its end time failed or was lost,
  failed; else idle. A step that the agent of a task started (PDR 0029)
  counts only while it works or asks the person, and an agent that waits
  for a step that works is working. A task that ends done while the app runs plays
  one nudge, and a cancelled one leaves the agent idle. PR open, merged
  and stuck show in no place yet: a session has no state of its pull
  request, and stuck comes with #70 (2026-12-04, #19).
- The character turns toward the pointer: the flame leans and its eyes
  look where the pointer is in the window, it perks up and plays its
  state while its row or thread is under the pointer, and a click
  squashes it and makes it blink. The perk, the loop and the click show
  neither in off nor with Reduce Motion; the turn always follows the
  pointer (2026-11-29).
- There is no separate circle avatar: every agent is its flame, at every
  size from 18 px up. By the setting Agent icons in Settings, the tiles
  of projects and the tabs show an agent's initials instead, in its
  colour; the main agent of a workspace and the centre keep the flame
  (#103).
- Themes change the look: a theme is data only, a manifest, the
  characters and some of the words that the app uses. The person
  installs a theme and removes it in the settings; the built-in theme
  stays (#93, PDR 0005).
- The built-in theme is exported on the owner's personal paid Rive
  workspace, so it plays with no splash screen. The voice states,
  listening and speaking, wait for the voice (#62, PDR 0012).

## Rests on

- The owner's choice on 2026-11-28, on mockups of four directions and
  four variants (#18).
- The owner's rule of 2026-12-03 in #19: a character moves only on a
  trigger, because a row of flames that loop on their own reads as noise.
- The owner's choice on 2026-12-08 (#112): "если у нас проект создается
  вместе с агентом, то мы же можем сразу выбрать форму и цвет агента?"
  (if a project is made with its agent, can we pick the agent's shape
  and colour at once?), the pick kept by the core, and two agents may
  wear one pair.
- Rive's word that exported files keep working after a plan ends, "Your
  exports will keep working exactly as they do today — forever"
  (https://rive.app/blog/rive-s-new-9-mo-plan). Rive's terms do not say
  it; a written answer from Rive's support is asked for in #18.

## Revisit when

The UI of the thread is designed (PDR 0018), or a person cannot tell two
agents apart at 18 px.

## Options considered

- The pair of an agent's place only, with a pick later (#93): dropped
  on 2026-12-08 (#112), because a project is made with its agent, and
  the person picks the agent's look there.
- A pick kept on each Mac: dropped on 2026-12-08 (#112), as for the look
  of a workspace (ADR 0009), because a second Mac and the iPhone app
  would show another pair.
- One pair for each agent of a workspace, never worn twice: dropped on
  2026-12-08 (#112); the sheet starts on a free pair, and the person may
  pick a worn one with the preview in sight.
- The main agent as crown and violet in every workspace: dropped on
  2026-12-07 (#103), because an indigo switcher over a violet crown
  read as two things.
- Four directions: a sphere with a visor, a blob with eyes, a servo
  head, and a circle with eyes only. The circle with eyes led to the
  four cute variants, and the flame was chosen.
- An abstract circle for every other agent and for the small sizes:
  dropped, because the flame reads at 18 px and a pair of shape and
  colour tells the agents apart.
- A theme as a plugin with code: dropped, because a theme from outside
  would run its code inside the app.
- A character that loops its state all the time, the flame flickering
  faster while the agent works: dropped on 2026-12-03 (#19), because a
  row of agents in the toolbar then moves when nothing happens.

## Links

ADR 0007, ADR 0013, PDR 0005, PDR 0012, PDR 0015, PDR 0018, #18, #19,
#51, #62, #70, #93

## Got in the way

- 2026-12-02 #16: the list shows the seven statuses of the protocol;
  prOpen and merged are no status of a session, and #19 decides the map
  of the eight states of a character. #19 decided it: see *Decision*.
