# 0027 Any process is built from skills, tools and connectors, and Magos's code names no service, skill or flow

- Status: accepted
- Level: project
- Date: 2026-12-18

## Updates

- 2026-12-28 #15: Decision, Options considered and Links. Was: "A **plan** is the order of the steps of a task, each with its harness, its model and its fallback. An agent writes it, and Magos runs it after one yes, for any work (PDR 0006). It is data."
- 2026-12-18 #94: Decision. Was: "as a skill from a link does (#38)."

## Decision

- The person can build any process in Magos, not only development and
  not only the flow of craft. Magos knows no service, no skill and no
  flow by name: its code has none of them. It names only the harnesses
  that it drives, with their own tools, and its own MCP tools (PDR
  0005).
- Each part answers for one thing:
  - A **skill** says how: a process, its steps, its rules and its
    scripts. It is an Agent Skill, a folder with `SKILL.md` (PDR 0005).
    The flow of development of craft is one set of skills; "open a site
    in a browser, collect its data and write a report" is another.
  - A **tool** says what an agent can do: an MCP server, a CLI on the
    computer, as `gh`, or a tool of the harness itself. A browser for an
    agent is a tool too.
  - A **connector** is a tool with an account, the resources granted to
    it and a level: reads, writes with consent, or writes by itself (PDR
    0007, PDR 0009). GitHub is one connector, as mail or a calendar is.
  - An **agent** is a prompt, skills, tools and connectors, in a
    workspace or a project (PDR 0007, PDR 0024).
  - A **harness** is where the model works, as Claude Code or Codex. A
    Servo starts it (PDR 0004).
  - A **plan** is the order of the steps of a task. It is the agent's
    own: Magos stores none, and runs each step that the agent asks for
    (PDR 0006).
- A process is a skill of the library that a project or a workspace
  connects, so each of them can work in its own way. A skill that leads
  the work, which says the steps and when the person is asked, is written
  for one host: an agent adapts it to Magos and to the person (#185). An
  applied skill, which does one job, goes to the harness as it is.
- A scenario of a process says what a run of it must leave behind and what
  the person is told or asked. It serves to check an adapted skill, and
  Magos runs nothing from it.
- An agent in Magos writes a skill with its scripts, for itself or for
  another agent, in the same format. Its scripts run in a harness
  session, as the scripts of any skill do (PDR 0004). A new skill, or a
  change of one, comes into use after the person sees it and says yes,
  as a skill from a link does (#94). The person can let an agent change
  its own skills by itself, and take that back, as for a routine (PDR
  0010).
- The core knows a resource only as a path: a grant of `a` covers `a/b`
  and each path below it. So a GitHub owner covers its repositories, and
  a GitLab group its subgroups, with no code for either (PDR 0009).

## Rests on

- The owner's choice on 2026-12-18, in the talk on #37: Magos must not
  tie a process to craft or to one flow of ours, and needs parts that
  are abstract enough to configure for anything.
- On 2026-12-18 no code in `apps/` or `packages/` names craft; only a
  comment of the lint config does. The one part shaped for one service
  is the grant check of GitHub
  (`apps/magos/internal/core/workspaces.go:258`,
  `apps/magos/internal/core/store_workspaces.go:142`), the
  `owner/name` of `Dispatch.repository`
  (`packages/protocol/schema.json:17`), and the checkouts of the Servo,
  keyed by `owner/name` in lower case
  (`apps/magos/internal/servo/folder.go:27-29`). #37 makes them
  general.
- An Agent Skill can hold executable code in `scripts/`, beside its
  `SKILL.md` (https://agentskills.io/specification).

## Revisit when

A process needs a part that no skill, tool or plan can hold, or Magos
needs the events or the state of a service that it cannot reach through
a tool (Q-10).

## Options considered

- A connector as any tool with its access: chosen on 2026-12-18.
- A connector as an MCP server only: dropped, because a coding harness
  needs a checkout, `git` and `gh`, and none of them is an MCP server.
- A module of Magos for each service, as the nodes of n8n or Zapier:
  dropped, because each new service would be code in Magos, against PDR
  0005.
- A process as skills and the plan of an agent, with the scripts that
  Magos writes for a skill: chosen on 2026-12-18.
- A format of Magos's own for a process, as a graph of steps with an
  editor: dropped, because PDR 0005 keeps no format of Magos's own for
  skills and tools, and it needs an engine and an editor.
- Skills only, with no plan: dropped, because the choice of a harness and
  a model for each step is what sets Magos apart (PDR 0006).
- A plan that Magos stores and runs after one yes: dropped by the owner on
  2026-12-27 (#15), as it nails a flow into the code (PDR 0006).

## Links

PDR 0004, PDR 0005, PDR 0006, PDR 0007, PDR 0009, PDR 0010, PDR 0024,
Q-10, #15, #37, #38, #41, #185
