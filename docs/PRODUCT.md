# Magos

The product's direction, its constraints, its open questions and the
index of its decisions. Each decision is a PDR in [`pdr/`](pdr/). The
decisions of the code are in [`ARCHITECTURE.md`](ARCHITECTURE.md) and
its ADRs in [`adr/`](adr/).

## What Magos is, and for whom

- Magos is an open-source orchestrator of AI agents on the person's
  own computers. Its first job is development: an agent takes a task
  from a GitHub issue to a pull request, with coding agents such as
  Claude Code and Codex on the person's own subscriptions (PDR 0004,
  PDR 0006). The same orchestrator runs agents for each other area of
  one person's work and life: family and home, personal projects,
  career. Each area is a workspace with its own agents, connectors,
  memory and data (PDR 0003). A workspace holds projects, each with
  its own agents, and opens on its own main agent (PDR 0024).
- The person talks to Magos in a chat or by voice, in native apps for
  the Mac and the iPhone (PDR 0015).
- The first user is the owner, who builds Magos with Magos. Then
  people who run it on their own computers, on their own
  subscriptions. A commercial version for teams comes later (PDR
  0016).
- Most agents do not write code. Development is one kind of work among
  others: a session may run with no repository, no worktree, no commit
  and no pull request. Its work is data that it reads and writes
  through connectors, and the person sees it on dashboards, in chats
  and in notifications (#39).
- The value is in specialised agents and skills that work with the
  person's own data, not in a general chat.

## Direction and the current goal

The milestones go in order, M1 to M6, then Later (PDR 0002). The
current goal is M1 · Tasks run through Magos: the development of Magos
itself runs through Magos.app on one Mac, from `#N` in a chat to a
merged pull request, three sessions at once, nothing lost after a
reboot.

## How Magos differs

- Simple on top: a chat, connectors, and an agent that writes its own
  skills.
- No lock to one vendor: any harness and any model, on the person's
  own subscriptions (PDR 0004).
- A way to go deep: the full log of a session, a session opened in
  Terminal, skills as files (PDR 0005, PDR 0018).
- For development, the agent picks the harness, the model and the
  review of each step, with a fallback when a limit runs out and the
  cost of each step (PDR 0006). A market research of about 425
  products on 2026-11-16 found no other product that does all of this.
  Real tasks in Hermes (#45), bb and Paseo (#58) did not show it either:
  bb and Paseo pick the harness and the model of each step, and count no
  cost of a step.

The closest products, checked again on 2026-11-28:

- Development:
  - [Multica](https://github.com/multica-ai/multica): a board where
    the person gives issues to coding agents on their own computers.
    The person picks the agent of each issue.
  - [bb](https://getbb.app/): a local-first IDE for coding agents. It
    comes nearest, with Paseo Hub: when the person asks, its
    orchestrating agent starts threads and picks the provider of each,
    and by default a review runs on another agent than the builder.
    Its docs name no choice of the model, no fallback when a limit
    runs out, and no cost of each thread.
  - [Paseo Hub](https://paseo.sh): starts agents on the person's
    computers from GitHub, Linear, Slack and schedules. Its
    orchestrating agent picks the provider and the model of each
    worker, guided by the person's notes. Its docs name no fallback
    when a limit runs out, no rule to review on another provider, and
    no cost of each worker.
  - [Orca](https://github.com/stablyai/orca): runs CLI agents in
    parallel worktrees on the person's own subscriptions; a
    coordinating agent splits a task and starts workers.
- Personal agents:
  - [OpenClaw](https://github.com/openclaw/openclaw): an assistant on
    the person's own devices, through chat channels and native apps.
  - [Hermes](https://github.com/NousResearch/hermes-agent): an
    open-source personal agent by Nous Research, reached through
    messengers. A real task ran in it in #45.
  - [Grok Bot](https://x.ai/blog/introducing-grok-bot): a closed agent
    in the cloud of xAI, on xAI models only, that works in apps and
    sites.

## What Magos will not do

- Be a to-do app beside its agents: dashboards, chats and
  notifications cover that work.
- Have a format of its own for skills and tools, or run code from a
  theme (PDR 0005), or run a skill itself (PDR 0004).
- Know a service, a skill or a flow by name in its code: any process
  is built from skills, tools and connectors (PDR 0027).
- Hold a harness login, or start another person's harness (PDR 0004).
- Give a session what the person installed in a harness on the
  computer: its skills and plugins come from Magos's library (PDR
  0005).
- Let an agent see across workspaces (PDR 0003, PDR 0008). In M1 the
  wall is in Magos's data only, and the app says so (PDR 0003).
- Require a relay of a third party (PDR 0010).
- Ship apps for Windows, for Linux on a desktop or for Android, for
  now (PDR 0015, #42).
- Keep the code of a closed add-on in this repository (PDR 0001).
- Take code from outside before the rules of #44 (PDR 0021).

## Constraints

### The law

- Everything in this repository is under the Apache License 2.0 (PDR
  0001).
- Each Servo runs the unmodified harness CLI under the login of the
  person who owns the computer. The terms of every provider are read
  again, and shown to a lawyer, before the first release for other
  people (Q-1, #32).
- The rules for personal data are set before personal data comes in
  (PDR 0020, #35).

### The client

- The owner is the first client. M1 is measured against the flow that
  the owner runs in a terminal today (#17).

### The money

- On the person's own computers, sessions run on the person's own
  subscriptions, and later on their own API key too (PDR 0004, #47).
- On servers of a hosted cloud, agents run on API keys or on the
  person's own Servo. Magos keeps no subscription login there (#29).
- The open core is free for one person. Functions for a team and for a
  hosted cloud are closed add-ons (PDR 0001); their prices are open
  (Q-6).

## Open questions

### Q-1 Do the terms of each harness provider allow how Magos runs its CLI? May the core copy the harness log of a session, or serve it through the core? Do the terms of a design tool, as Figma, allow an agent on the person's account?

- Answers: lawyer
- Blocks: the first release for other people, #32, PDR 0004, PDR 0018
- Since: 2026-11-27; the design tools since 2026-12-26 (#50)

### Q-2 Which model provider may the router use, as it reads a message before its workspace is known?

- Answers: person, after the research of #35
- Blocks: #35, PDR 0008, PDR 0020
- Since: 2026-11-27

### Q-3 Are agents from outside needed at all?

- Answers: person, after the research of #39
- Blocks: #39, PDR 0007
- Since: 2026-11-27

### Q-4 Which store does the memory of agents use, and which embedding model does Magos recommend?

- Answers: person, after the research of #34
- Blocks: #34, PDR 0019
- Since: 2026-11-27

### Q-6 What do the add-ons for a team and a hosted cloud cost?

- Answers: person
- Blocks: #29, PDR 0001
- Since: 2026-11-27

### Q-9 Does Magos need a router above the workspaces, or does the person always pick the workspace?

- Answers: person, after a test of routing on labelled real messages (PDR 0008)
- Blocks: PDR 0008, Home (M4)
- Since: 2026-12-06: the owner doubts that a model routes a message well among many similar projects of all the workspaces, while a message written inside the workspace that the person picked works (#104)

### Q-10 How does Magos see the events of a service, as a new issue, and read its state, as the checks of a pull request, with no code for that service?

- Answers: person, when the routines of M2 are designed
- Blocks: PDR 0010, PDR 0018, the lines of M2 on a new issue within 2 minutes, on the checks in the merge question and on a dashboard that refreshes after a merge or a new issue
- Since: 2026-12-18: PDR 0027 keeps the code of Magos free of any service, and PDR 0010 has Magos poll GitHub itself

## Decisions

- [0001 Apache-2.0 open core, with team and cloud as closed add-ons](pdr/0001-licence.md) — accepted; revisit when: the first add-on needs a part that one person needs too (#29), or a person from outside offers code for a team (#44)
- [0002 The order of the milestones, M1 to M6, then Later](pdr/0002-milestones.md) — accepted; revisit when: a milestone closes, or a check of PDR 0006 shows a product that does all that it names
- [0003 A workspace for each area of life, and nothing crosses between them](pdr/0003-workspaces.md) — accepted; revisit when: a task needs the data of two workspaces at once, and the summaries for Home do not cover it
- [0004 Magos drives unmodified harnesses on the person's own logins](pdr/0004-harnesses.md) — accepted; revisit when: a provider's terms forbid it (#32), or `claude -p` stops working on a subscription (#46)
- [0005 Standard extensions, and themes as data, added at runtime](pdr/0005-extensions.md) — accepted; revisit when: Codex loads a plugin for one session (#5), or a harness takes neither Agent Skills nor MCP servers
- [0006 An agent plans the steps, and Magos runs them](pdr/0006-development.md) — accepted; revisit when: another product does all of it
- [0007 An agent is a prompt, skills and tools inside one workspace](pdr/0007-agents.md) — accepted; revisit when: #39 recommends
- [0008 Only the router, Home, search and the memory of the whole of Magos stand above the workspaces](pdr/0008-above-workspaces.md) — accepted; revisit when: #35 is settled, or the test of routing models runs (M4)
- [0009 Access is granted per resource](pdr/0009-access.md) — accepted; revisit when: a service cannot grant one resource only
- [0010 A routine proposes, and a tap applies](pdr/0010-routines.md) — accepted; revisit when: most kinds of action run by themselves, or a core with a public address comes (M3)
- [0011 An agent assembles its dashboards from primitives](pdr/0011-dashboards.md) — accepted; revisit when: an agent needs a screen that the catalog cannot draw, or A2UI stops its Swift renderer
- [0012 Read, listen and talk on every document, question and task](pdr/0012-voice.md) — accepted; revisit when: #49 moves from Later into M1 to M6
- [0013 The settings of an agent are a page in its tab, changed in place or in words](pdr/0013-settings.md) — accepted; revisit when: the page is built (#115) and the owner walks it
- [0014 A feature reaches every client at once](pdr/0014-client-releases.md) — accepted; revisit when: a client cannot draw the view language (ADR 0020)
- [0015 Native apps for Apple devices only](pdr/0015-clients.md) — accepted; revisit when: people from outside ask for another platform, or a commercial version comes
- [0016 Shared workspaces lead the commercial version](pdr/0016-commercial-version.md) — accepted; revisit when: the add-ons are planned (#29)
- [0017 The Constructor creates agents and workspaces through chat](pdr/0017-constructor.md) — accepted; revisit when: the spec of the Constructor (#108) starts
- [0018 What the thread shows in M1](pdr/0018-thread.md) — accepted; revisit when: the person reads the output of an action or the log in most tasks, or misses a question on the page
- [0019 Memory at three levels, which the system fills by itself](pdr/0019-memory.md) — accepted; revisit when: #34 recommends
- [0020 Personal data comes in only after its rules](pdr/0020-personal-data.md) — accepted; revisit when: #35 is settled, or M5 starts
- [0021 Built in public, with no code from outside yet](pdr/0021-outside-contributions.md) — accepted; revisit when: the first person from outside offers code, or the first release for other people is planned (#44)
- [0022 One download, with no setup at the first start](pdr/0022-install.md) — accepted; revisit when: the app goes to other people (#33)
- [0023 How agents look](pdr/0023-agent-look.md) — accepted; revisit when: the UI of the thread is designed (PDR 0018), or a person cannot tell two agents apart at 18 px
- [0024 A project is a direction inside its workspace, with its own agents](pdr/0024-projects-and-agents.md) — accepted; revisit when: an agent needs to work in two projects, or the projects of one workspace no longer fit on the rail
- [0025 An agent's talk splits into topics, by the agent's own rule](pdr/0025-topics.md) — accepted; revisit when: the model that routes topics is picked (#105, #101), or the person turns the automatic routing off in most agents
- [0026 The window: the switcher and the projects on the rail, the agents of a project as tabs, the chat, and the agent's panel](pdr/0026-main-window.md) — accepted; revisit when: the owner worked in the window with the chat of #15 for a week
- [0027 Any process is built from skills, tools and connectors, and Magos's code names no service, skill or flow](pdr/0027-parts-of-a-process.md) — accepted; revisit when: a process needs a part that no skill, tool or plan holds, or Magos needs a service's events or state that no tool gives (Q-10)
- [0028 What a session does after a restart](pdr/0028-session-after-a-restart.md) — accepted; revisit when: a resumed session does a step again that the person did not want, or fewer than 4 of 5 restarts of a harness come back with the right state
- [0029 A task has steps in one folder, and a stop of it is a pause](pdr/0029-task-with-steps.md) — accepted; revisit when: the person looks for a finished task or its files after the days of the setting, or two steps that run at once overwrite each other's work
- [0030 Artefacts belong to a task, and Magos keeps their versions, notes and approval](pdr/0030-artefacts.md) — accepted; revisit when: five tasks with a design step ran through the review of mockups, or the sign-in to Figma does not hold in a session of Magos
