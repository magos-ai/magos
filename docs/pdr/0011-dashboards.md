# 0011 An agent assembles its dashboards from primitives

- Status: accepted
- Level: project
- Date: 2026-11-27

## Updates

- 2026-12-26 #50: Decision and Links. Was: "A research in M2 names the kinds and their order (#50)."
- 2026-12-25 #20: Decision. Was: "The view language is chosen by research (#20)." and no line on new data.
- 2026-12-25 #20: Rests on, Revisit when, Options considered and Links. Was: "The research of #20 chooses the view language.", and no options.
- 2026-12-06 #109: Decision, a new line for the screens of each agent. Was: no line.
- 2026-12-06 #109: Decision, the agents, and the title. Was: the title "The workspace's agent assembles its dashboard from primitives", "the workspace's agent assembles it from primitives" and "The workspace's agent sets the hints above the input field".

## Decision

- Nothing on a dashboard is hard-coded: the agent that keeps it
  assembles it from primitives. It describes them in A2UI, an open
  standard, with a catalog of Magos, which the apps draw as native views
  (ADR 0020).
- New data needs no new dashboard: it is bound to its data. What Magos
  knows by itself comes with no model (PDR 0010).
- The same language draws a card inside a chat answer, and a card can
  be pinned to the dashboard (#20).
- Each agent, not only the main agent, keeps screens: dashboards that
  it assembles from the same primitives. They are listed in its panel,
  open in its tab and change in words (PDR 0026, #109).
- The workspace's main agent sets the hints above the input field, as it
  builds the dashboard (M2).
- Artefacts are a strength of Magos, because development needs them:
  mockups, images and sites, with versions and notes pinned to a
  place. The kinds and their order are in PDR 0030.

## Rests on

- The owner's choice on 2026-11-26 (#40), and on 2026-12-06 for the
  screens of each agent (PDR 0024).
- The owner's choice on 2026-12-25 (#20), after a test of four ways on
  one task board (ADR 0020). The owner asked that the dashboards work on iOS.

## Revisit when

An agent needs a screen that the catalog cannot draw, and a new
component is not the answer; or A2UI stops its Swift renderer.

## Options considered

- A view language of our own: dropped on 2026-12-25 (#20), because a
  form that a cheap model writes well is A2UI again, with all its parts
  ours to write (ADR 0020).
- HTML in a web view, as in an MCP App: dropped on 2026-12-25 (#20) for
  dashboards and cards, because each screen is then a web page with a
  look of its own.

## Links

ADR 0020, PDR 0010, PDR 0014, PDR 0024, PDR 0026, PDR 0030, #20, #50,
#109
