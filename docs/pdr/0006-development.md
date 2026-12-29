# 0006 An agent plans the steps, and Magos runs them

- Status: accepted
- Level: project
- Date: 2026-11-27

## Updates

- 2026-12-28 #15: Decision and Options considered. Was: "it writes a plan, with the order and what runs where, and Magos asks once before it runs the plan.", "The agent picks the harness and the model of each step as it writes the plan, and names a fallback for it.", "Magos runs the steps in their order", "When the limit of a step's harness runs out, Magos takes the fallback from the plan; with no fallback, it asks the agent." and "the plan, its one "Run?" and the run of its steps on Claude Code and Codex".
- 2026-12-18 #37: Decision and title. Was: the title "The development agent plans the steps, and Magos runs them", and no line for work other than development.
- 2026-12-18 #37: Decision, the name of the agent, as PDR 0007 has it since #104. Was: "the development agent of a workspace, or the agent of one project".
- 2026-12-25 #151: Decision. Was: "The plan comes in two milestones. In M2: the plan, its one "Run?" and the run of its steps on Claude Code and Codex".
- 2026-12-29 #41: Decision. Was: "Another tool tells it which harnesses and models there are, how much of each limit is left, and what each costs." and "the word that a limit ran out, and the cost of each step (#41)."
- 2026-12-29 #41: Rests on. Was: "No other product runs development with an agent that chooses the harness, the model and the review of each step".
- 2026-12-29 #41: Revisit when. Was: "A real task in bb and in Paseo Hub checks it before #41 starts (#58)."

## Decision

- Development is the work of an agent: the main agent of a workspace,
  or an agent of one of its projects (PDR 0024). The agent plans; harnesses
  are its hands, and each step of the plan runs in a harness session.
- The agent spreads the steps over the harnesses and models that it is
  given: a cheap model for a simple step, as a component or a test;
  the next step on another harness when the limit of one runs out; a
  review on another harness than the one that wrote the code.
- The plan is the agent's own: Magos stores none, and asks no "Run?" of
  its own. Whether the person says yes to a plan first is a rule of the
  process that the project uses (PDR 0027).
- The agent asks for each step through a tool of Magos, and names its
  harness and its model. Another tool tells it which harnesses and
  models there are, and later how much of each limit is left and what
  each costs. The last text of a step comes back to the agent as a
  message.
- Magos runs each step that the agent asks for, and the steps of one task
  go on in the same branch and worktree. Magos tells the agent why a step
  ended. When the limit of its harness ran out, the agent asks for the
  step again on another one. Magos counts the cost of each step, and
  gives the counts to the agent.
- The steps come in parts. In M1, for one task (PDR 0029): a step on
  Claude Code or Codex, with the review on the other harness (#41), then
  the word that a limit ran out and the cost of each step (#196). A plan for a
  goal of many tasks comes later. In M3: GLM and the
  other harnesses, and the limits left read in advance, so the cheap
  steps go to GLM (#22, #23). Empryo, a harness with many providers
  and cheap or local models, is checked there too (#22).
- A plan is for any work, not only for development: each agent can
  plan the steps of its task in the same way, each step with its
  harness and its model (PDR 0027). The plan comes first
  for development (#41).

## Rests on

- No other product does all of it: a market research of about 425 products
  on 2026-11-16 (#2), and real tasks run in Hermes (#45), bb and Paseo
  (#58). Paseo and bb start steps on other harnesses as well as Magos does.
  Magos adds the one page of the task, and later the cost of each step and
  the way on at a limit (#196). See *Checked*.

## Revisit when

A product does all of it: a plan, the harness and the model of each
step chosen by an agent, a fallback when a limit runs out, and the
review on another harness. The list of the closest products is in
`PRODUCT.md`, *How Magos differs*.

## Options considered

- A plan for development only: dropped on 2026-12-18, because the
  owner wants any process built in Magos (PDR 0027).
- A plan that Magos stores, asks one "Run?" for and runs, with a fallback
  for each step: dropped by the owner on 2026-12-27 (#15). It nails one
  flow into the code and the protocol, while each project can work in its
  own way, and it asks the person for more than a terminal does.

## Links

PDR 0002, PDR 0004, PDR 0007, PDR 0024, PDR 0027, PDR 0029, #15, #22, #23,
#41, #45, #56, #58, #151, #196, ADR 0022

## Checked

- 2026-11-28 #45: a real task ran in Hermes, an open-source agent by
  Nous Research. Hermes did as well as the craft flow in a terminal: 2
  turns of the person and 1 h 16 min. But the flow of that run came
  from craft: the task was in the repository of craft, and Hermes read
  its rules from the files. Every step ran on one model. Hermes's board
  of tasks for agents (Kanban) can give a task its own model, but it
  took no part in the run. The check was one task; a repository
  without craft would show Hermes's own flow. The claim stands, and M1
  stays as planned (#56).
- 2026-11-28 #2: the closest products were checked again. Two come
  nearest, and each does a part. In Paseo Hub, an orchestrating agent
  picks the provider and the model of each worker, guided by notes
  that the person writes (https://paseo.sh/docs/agent-profiles.md).
  Its docs name no fallback when a limit runs out, no rule to review
  on another provider, and no cost of each worker. In bb, when the
  person asks, an orchestrating agent starts threads and picks the
  provider of each, and by default a review runs on another agent than
  the builder
  (https://getbb.app/guides/orchestrate-coding-agents). Its docs name
  no choice of the model, no fallback when a limit runs out, and no
  cost of each thread. A public set of Claude Code rules
  (https://github.com/rwspatin/agent-orchestration) maps kinds of task
  to a harness and a model and reviews across vendors, as rules that
  one session follows, with no fallback. No product found does all
  that the decision names.
- 2026-12-25 #58: a real task ran in bb and another one in Paseo, each with
  2 turns of the person before the merge question. In both, the orchestrating
  agent picked the harness and the model of each step, and another agent
  reviewed the code. In Paseo the last text of each step came back to the
  orchestrator as a message, and no plan was stored. In bb one step was
  refused by its provider, and the orchestrator gave it to another harness.
  Limits of the check: the request itself asked for steps and for a second
  reviewer, no limit ran out, and craft was on in the bb run. So #41 was
  built small, and one real task comes before #196.
