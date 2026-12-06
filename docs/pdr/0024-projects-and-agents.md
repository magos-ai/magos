# 0024 A project is an agent of its workspace

- Status: accepted
- Level: project
- Date: 2026-12-06

## Updates

- 2026-12-06 #108: Decision. Was: "When the Constructor comes is open: Q-8 in `PRODUCT.md`."

## Decision

- A project is an agent: one entity, not a project and an agent apart.
- Each workspace has one main agent. It holds the whole workspace, and
  the window opens the workspace on it (PDR 0026). It is the agent to
  which the router of PDR 0008 hands a message for its workspace. The
  other agents of the workspace are project agents, as Marketing,
  Support and Compliance in the workspace of one product.
- An agent writes into its chat by itself: the pulse of its work, what
  is done, what matters, the changes and the news of the night or the
  week. A pulse is a routine with a schedule (PDR 0010, #110). The
  pulse of the main agent covers the whole workspace. A question that
  waits for the person shows as a card in the main agent's chat, under
  its pulse, as the sketches draw a question of Compliance. Where else
  it shows is open in #63.
- An agent shows parts of a UI in its chat, and makes separate screens
  or dashboards from primitives (PDR 0011, #109), so that the person
  can look at the work with their eyes.
- Work is asked of an agent in words. No button does what an agent
  does on words, as "Make a task" or "Ask for a screen". A task comes
  only from a talk with the agent (PDR 0025).
- The person makes a new agent in a chat with the Constructor (PDR
  0017), which opens in a new tab of the window, with the agent's
  draft beside it (PDR 0026, #108). It comes in M2; in M1 only a
  sheet makes a project agent: its name and its repositories (PDR
  0017, #112).
- The core keeps the agents of each workspace: its main agent, and
  each project as an agent (#104). Until then, the app shows one agent
  for each workspace, Development (PDR 0007).

## Rests on

- The owner's choice on 2026-12-06, on the sketches of the window:
  "the idea that a project is an agent is the right idea"; before, the
  owner thought of a project and an agent apart, "but in fact they are
  very closely tied entities".
- On 2026-12-05 the owner rejected a window in which agents stood
  apart from projects: "these agents are tied to nothing", and a chat
  started through projects.

## Revisit when

A project needs two agents of its own, or an agent needs to work in two
projects.

## Options considered

- A project and an agent as two entities, each made apart: dropped on
  2026-12-06, because they are closely tied.
- A list of projects and agents in a panel left of the chat: dropped,
  because it visually separates the person from the chat with the agent
  (PDR 0026).

## Links

PDR 0003, PDR 0007, PDR 0008, PDR 0010, PDR 0011, PDR 0017, PDR 0025,
PDR 0026, #39, #63, #103, #104, #108, #109, #110, #112
