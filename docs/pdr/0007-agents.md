# 0007 An agent is a prompt, skills and tools inside one workspace

- Status: accepted
- Level: project
- Date: 2026-11-27

## Updates

- 2026-12-03 #81: Decision. Added "In M1 each workspace has one agent, Development, which the app shows". Was: the Decision said nothing of the agent that the app shows before #39.
- 2026-12-06 #104: Decision. Added "Each workspace has one main agent". Was: the Decision said nothing of a main agent or of projects.
- 2026-12-06 #104: Decision. Was: "In M1 each workspace has one agent, Development, which the app shows from the sessions of the workspace. The core has no agent until #39."
- 2026-12-06 #104: Decision. Was: "Each workspace has one main agent, which holds the whole workspace, and each project is an agent of its workspace (PDR 0024)."
- 2026-12-06 #104: Decision. Was: "Until the core keeps agents (#104), each workspace has one agent, Development, which the app shows from the sessions of the workspace."
- 2026-12-07 #103: Decision. Was: "until the window of #103, the app shows one agent for each workspace, Development, from the sessions of the workspace."

## Decision

- A built-in agent is a base prompt, skills and tools, inside one
  workspace. Each of its connectors has a level: reads, writes with
  consent, or writes by itself.
- Each workspace has one main agent, which holds the whole workspace.
  Each project has its main agent, and later more agents. Each agent
  can have connectors, MCP servers and skills of its own, on top of
  what its project and its workspace have (PDR 0024).
- The core keeps the agents since #104, and the app shows them since
  the window of #103, each from its own sessions.
  What else an agent is in the core waits for #39.
- A person's own agents are connectors plus data. Only the connectors
  can be public; the prompts, the skills and the data stay private.
- An agent outside Magos, as a harness with plain craft on another
  computer, can work through Magos's MCP tools. What it may read and
  write is settled in the research of agents (#39).
- A running session can send a message to another through Magos. The
  message is data, not an instruction, and a limit stops a loop (#48,
  Later).
- The person can react to an agent's message with an emoji. The
  reaction reaches the agent as feedback, and Magos keeps it (M4).
- A workspace's instructions name the language its agents write in.
  This needs no code of its own (M4).

Whether agents from outside are needed at all is open: tools written
inside Magos and kept out of any public repository may cover them
(#39). It is Q-3 in `PRODUCT.md`.

## Rests on

- The owner's choice on 2026-11-26 (#40), and on 2026-12-06 for the
  main agents and the agents of a project (PDR 0024).

## Revisit when

The research of agents (#39) gives its recommendation.

## Links

PDR 0003, PDR 0005, PDR 0024, #39, #48, #104
