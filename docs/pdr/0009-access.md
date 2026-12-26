# 0009 Access is granted per resource

- Status: accepted
- Level: project
- Date: 2026-11-27

## Updates

- 2026-12-03 #8: Decision. Was: "A grant goes to a workspace or to one of its projects. In M1 a resource is a GitHub repository or a GitHub organization, which covers all of its repositories, and the person connects them in the app (#8, #37). Other connectors join the same place later."
- 2026-12-06 #104: Decision, the order of the grants and a new line for the rules that narrow them. Was: "a workspace or to one of its projects. A grant of a workspace covers all of its projects. A grant of a project adds to that project only.", no line for the rules, and in Options considered "A choice of repositories in each project, or a switch that keeps the grants of the workspace from a project: later, as a column, with no new model (#8)".
- 2026-12-18 #37: Decision, a new line for what a connector and a resource are. Was: no line, and "A resource is a GitHub owner, an organization or a user, which covers all of its repositories, or one repository."

## Decision

- Access is granted per resource, never to a whole app: one
  repository, one mailbox, one calendar. Each grant has a hint for the
  model on what it is. One workspace can hold two accounts of one
  service.
- A grant names its connector, its resource and its hint, and goes to
  a workspace or to one of its projects. A grant of a workspace covers
  all of its projects. A grant of a project adds to
  that project only, and comes first for its agents: a workspace can
  hold a whole organization, and a project of it only a few of its
  repositories. An agent's own connectors, MCP servers and skills, on
  top of those of its project, come with the research of agents (#39).
- A rule that narrows the access, as "an agent reads and writes only
  the repositories of its project", is no grant: the person writes it
  in the settings of the workspace or of the agent, in its prompt or
  in the settings of a tool (PDR 0013, #115).
- A connector is a tool with an account, its resources and a level
  (PDR 0027). A resource is a path, and a grant of a path covers each
  path below it, for any connector: the core keeps no form of the names
  of one service. How the core compares two paths, as in case, is in
  ADR 0009.
- In M1 the only connector is GitHub, and the person connects its
  resources in the app (#37): a GitHub owner, an organization or a
  user, which covers all of its repositories, or one repository. A
  workspace may have no GitHub at all. Other connectors, as mail or a
  calendar, join the same place later.
- A session may run with no repository: then no grant is checked.
  Magos refuses only a session that names a repository that no grant
  of its project or of its workspace covers. Later this refusal can
  become a question to the person, or more freedom for an agent.
- In M1 the wall between workspaces is in Magos's data only (PDR
  0003): Magos checks the repository that a session names, and does
  not keep the session out of another repository.

## Rests on

- The owner's choice on 2026-11-26 (#40), and for the scope of a grant
  and the refusal on 2026-12-03 (#8).
- The owner's choice on 2026-12-06 (#104): a project gets what its
  workspace has, with its own first, and a private rule belongs to the
  settings, as the rule for a new topic.
- Magos is broad from the start: hard rules now would make it hard to
  give agents freedom later (#8).
- Most agents do not write code, and a session may run with no
  repository (#39).

## Revisit when

A connector's service cannot grant access to one resource only.

## Options considered

- A grant of a workspace that covers all of its projects, and a grant
  of a project that adds to that project: chosen on 2026-12-03 (#8).
- A switch or a column that keeps some grants of the workspace from a
  project: dropped on 2026-12-06 (#104) for a rule in the settings, in
  the person's words.
- A grant tied to GitHub, with the kinds of GitHub as its fields:
  dropped, because a workspace may have no GitHub, and mail or a
  calendar must go in the same place (#8).
- A session must name a repository that a grant covers: dropped,
  because a session may run with no repository, and hard rules now
  would make it hard to give agents freedom later (#8).
- A GitHub organization as the only owner that a grant covers: dropped,
  because a GitHub user owns repositories too, with a name of the same
  form (#8).
- A form of the names of each service in the core, as `owner/name` for
  GitHub and nested groups for GitLab: dropped on 2026-12-18, because
  Magos knows no service by name (PDR 0027).

## Links

ADR 0009, PDR 0003, PDR 0013, PDR 0024, PDR 0027, #8, #37, #104, #115

## Got in the way

- 2026-12-26 #50: a design tool, as Figma, comes first as a plugin of the
  library with no grant, so its agent reaches the whole account (PDR
  0030). A connector with a sign-in and granted files follows.
