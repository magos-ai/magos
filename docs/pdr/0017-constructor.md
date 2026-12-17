# 0017 The Constructor creates agents and workspaces through chat

- Status: accepted
- Level: project
- Date: 2026-11-27

## Updates

- 2026-12-06 #108: Decision. Was: "The Constructor is a separate helper that creates and edits agents and workspaces through chat (M6)."
- 2026-12-06 #104: Decision. Was: "In M1 only a sheet makes a project agent: its name and its repositories (#112)", and "the main agent open a new tab with its chat".
- 2026-12-06 #104: Rests on. Was: "a project is an agent (PDR 0024)".
- 2026-12-06 #104: Decision. Was: "a sheet makes a workspace, from "+" on the rail and New Workspace… (#81)", and in Options considered "because a project is an agent now".
- 2026-12-08 #112: Decision. Was: "In M1 only a sheet makes a project with its main agent: its name and its repositories (#112), from "+" on the rail, as a sheet makes a workspace now. The repositories are connected as #37 connects them (PDR 0013)."
- 2026-12-08 #112: Rests on. Was: "M1 needs only a project with its name and its repositories, which makes its main agent".

## Decision

- The Constructor is a separate helper that creates and edits agents
  and workspaces through chat. It comes in M2, first for agents
  (#108): "+" at the end of the agent tabs, New Agent (⌘T) or words to
  a main agent open a new tab with its chat, and the agent's draft
  beside it (PDR 0026). The tab opens in the open project, or in the
  project that the words name. Until it makes workspaces too, a sheet
  makes a workspace, from New Workspace… in the switcher of the rail
  and in the menu bar (#81).
- In M1 only a sheet makes a project with its main agent: its name, and
  the shape and the colour of that agent (#112), from "+" on the rail,
  File › New Project… and an empty workspace, as a sheet makes a
  workspace now. The repositories of a project come through the
  connectors, apart from the sheet (#37, PDR 0013). The first run makes
  "Personal" by itself, with no Constructor (#81).

## Rests on

- The owner's choice in an earlier session, recorded in #2 and #40.
- The owner's choice on 2026-12-06: each project has its own agents
  (PDR 0024), so the person makes agents long before M6. M1 needs only
  a project with its name, which makes its main agent; #37
  connects repositories and organizations to a workspace or to a
  project (PDR 0024, #104).
- The owner's choice on 2026-12-08 (#112): "давай пока создание проекта
  без github, репозитории будут через коннекторы-интеграции отдельно
  решать" (for now, make a project without GitHub; the repositories come
  through the connectors, decided apart).

## Revisit when

The spec of the Constructor (#108) starts.

## Options considered

- The Constructor in M6: dropped on 2026-12-06, because each project
  has its own agents now, and the person makes agents from the first
  milestone.
- The Constructor's tab in M1: dropped, because M1 needs only a name and
  repositories, and the chat needs a session that fills the draft.
- A sheet until M6: dropped, because the owner chose the Constructor's
  chat as soon as M2.
- A sheet of the project's name and its repositories, each line of them
  a grant: dropped on 2026-12-08 (#112), because the owner chose to
  connect the repositories of a project through the connectors, decided
  apart (#37).

## Links

PDR 0007, PDR 0013, PDR 0024, PDR 0026, #37, #81, #108, #112
