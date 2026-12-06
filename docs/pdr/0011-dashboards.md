# 0011 An agent assembles its dashboards from primitives

- Status: accepted
- Level: project
- Date: 2026-11-27

## Updates

- 2026-12-06 #109: Decision, a new line for the screens of each agent. Was: no line.
- 2026-12-06 #109: Decision, the agents, and the title. Was: the title "The workspace's agent assembles its dashboard from primitives", "the workspace's agent assembles it from primitives" and "The workspace's agent sets the hints above the input field".

## Decision

- Nothing on a dashboard is hard-coded: the agent that keeps it
  assembles it from primitives. The view language is chosen by
  research (#20).
- The same language draws a card inside a chat answer, and a card can
  be pinned to the dashboard (#20).
- Each agent, not only the main agent, keeps screens: dashboards that
  it assembles from the same primitives. They are listed in its panel,
  open in its tab and change in words (PDR 0026, #109).
- The workspace's main agent sets the hints above the input field, as it
  builds the dashboard (M2).
- Artefacts are a strength of Magos, because development needs them:
  mockups, images and sites, with versions and notes pinned to a
  place. A research in M2 names the kinds and their order (#50).

## Rests on

- The owner's choice on 2026-11-26 (#40), and on 2026-12-06 for the
  screens of each agent (PDR 0024).

## Revisit when

The research of #20 chooses the view language.

## Links

PDR 0010, PDR 0014, PDR 0024, PDR 0026, #20, #50, #109
