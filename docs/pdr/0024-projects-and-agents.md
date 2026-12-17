# 0024 A project is a direction inside its workspace, with its own agents

- Status: accepted
- Level: project
- Date: 2026-12-06

## Updates

- 2026-12-06 #108: Decision. Was: "When the Constructor comes is open: Q-8 in `PRODUCT.md`."
- 2026-12-06 #104: Decision and title. Was: "A project is an agent: one entity, not a project and an agent apart.", and the title "A project is an agent of its workspace".
- 2026-12-06 #104: Decision. Was: "(#104). Until then, the app shows one agent for each workspace, Development (PDR 0007)."
- 2026-12-07 #103: Decision. Was: "Until the window of #103, the app shows one agent for each workspace, Development (PDR 0007)."
- 2026-12-08 #112: Decision. Was: "in M1 only a sheet makes a project with its main agent: its name and its repositories (PDR 0017, #112)."

## Decision

- Magos has three levels: a workspace, an area of life or work (PDR
  0003); its projects; and the agents of each project.
- A project is a direction inside its workspace, as Shop or Health: a
  tile on the rail (PDR 0026). A project and its agents are separate
  entities. A project is made inside a workspace, and at once makes
  its main agent, which takes the project's name. More agents join the
  same project later, as one for the experiments with landing pages.
  An agent whose work ends is archived (#114). Each agent is a tab of
  its project, and a session belongs to an agent.
- Each workspace has a main agent too, which holds the whole
  workspace, and the window opens the workspace on it (PDR 0026). It
  sends a message only to a project of its own workspace, or to an
  agent of one, and keeps it as its own topic when no project fits.
  It is the agent to which the router of PDR 0008 hands a message for
  its workspace. Its Telegram bot can be this agent (#28).
- A workspace with no project works: its main agent talks, keeps each
  subject as a topic, and has the connectors of the workspace. A
  project comes when a direction needs its own repositories, agents or
  memory.
- The repositories and connectors of a project reach each of its
  agents. The project also gets what its workspace has, and its own
  come first (PDR 0009). An agent can have connectors, MCP servers and
  skills of its own on top (#39, #115).
- An agent writes into its chat by itself: the pulse of its work, what
  is done, what matters, the changes and the news of the night or the
  week. A pulse is a routine with a schedule (PDR 0010, #110). The
  pulse of a workspace's main agent covers the whole workspace. A
  question that waits for the person shows as a card in the chat of
  the workspace's main agent, under its pulse, as the sketches draw a
  question of Shop · Development. Where else it shows is open in #63.
- An agent shows parts of a UI in its chat, and makes separate screens
  or dashboards from primitives (PDR 0011, #109), so that the person
  can look at the work with their eyes.
- Work is asked of an agent in words. No button does what an agent
  does on words, as "Make a task" or "Ask for a screen". A task comes
  only from a talk with the agent (PDR 0025).
- The person makes a new agent of a project in a chat with the
  Constructor (PDR 0017), which opens in a new tab of the open project,
  with the agent's draft beside it (PDR 0026, #108). It comes in M2;
  in M1 only a sheet makes a project with its main agent: its name, and
  the shape and the colour of that agent (PDR 0017, PDR 0023, #112).
  The repositories of a project come through the connectors (#37).
- The core keeps the agents: the main agent of each workspace, and the
  agents of each project (#104), and the window shows them (PDR 0026,
  #103).

## Rests on

- The owner's choices on 2026-12-06, in the brainstorm of #104: a
  project and an agent are separate entities, because an agent has its
  own fields, permissions, tools and MCP servers, a project holds the
  grants that each of its agents needs, and a project needs several
  agents; a workspace is an area, as Personal, Work or Freelance, and
  the rail holds its projects; a workspace with no project works.
- The owner's doubt on 2026-12-06 that a model routes a message well
  among many similar projects of all the workspaces, while a message
  written inside the workspace that the person picked works.
- On 2026-12-05 the owner rejected a window in which agents stood
  apart from projects: "these agents are tied to nothing", and a chat
  started through projects.

## Revisit when

An agent needs to work in two projects, or the projects of one
workspace no longer fit on the rail.

## Options considered

- A project is an agent, one entity: chosen in the morning of
  2026-12-06 and dropped the same day (#104), because an agent has its
  own fields and tools, a project holds the grants of all its agents,
  and a project needs several agents.
- A workspace as one direction, as one product, with its agents and
  no projects: dropped (#104), because the rail then fills with every
  direction of every area, and a level of areas is needed anyway.
- The areas as a level of the account, in the user menu: dropped for
  the switcher on top of the rail (#104).
- A project and an agent, each made apart: dropped, because they are
  closely tied: a project makes its main agent.
- A sheet that makes a project with its name and its repositories:
  dropped on 2026-12-08 (#112), because the owner chose to connect the
  repositories through the connectors, decided apart (#37).
- A list of projects and agents in a panel left of the chat: dropped,
  because it visually separates the person from the chat with the agent
  (PDR 0026).

## Links

PDR 0003, PDR 0007, PDR 0008, PDR 0009, PDR 0010, PDR 0011, PDR 0017,
PDR 0025, PDR 0026, #28, #39, #63, #103, #104, #108, #109, #110, #112,
#114, #115
