# 0013 The settings of an agent are a page in its tab, changed in place or in words

- Status: accepted
- Level: project
- Date: 2026-11-27

## Updates

- 2026-12-06 #104: Decision and title. Was: "Settings are a chat: a pinned summary first, then cards with live controls, for agents, workspaces and connectors alike.", and the title "Settings are a chat".

## Decision

- The settings of an agent are a page in the agent's tab, as the list
  page (PDR 0026), not a popover. The main agent of a workspace has no
  strip of tabs; its page opens in its place in the same way. The
  agent's name in the title of the window, or Settings in its panel,
  opens the page; ‹ goes back to its chat.
- The page holds the agent's name and look, its prompt, its rules in
  the person's words, its rule for a new topic (PDR 0025), what starts
  its work, what it gets from its project and from its workspace, what
  is its own, its memory, and the computers it runs on. The page of a
  workspace's main agent also holds its channels, as its Telegram bot
  (#28).
- Each changes in place. The field under the page changes them in
  words, as "never run ads on weekends", and the agent's answer, with
  Undo, stands above the field.
- The settings of a workspace, as its connectors, its channels and its
  rules for each of its agents, are on the page of its main agent; the
  settings of a project, as its repositories and connectors, on the
  page of the project's main agent (PDR 0024). The page of another
  agent shows them, and links there.
- A rule that narrows the access, as "an agent reads and writes only
  the repositories of its project", is a rule on this page, not a grant
  (PDR 0009).

In M1 the page holds only the connections of a workspace and of a
project (#37); the rest comes with #115.

## Rests on

- The owner's choice on 2026-12-06, in the brainstorm of #104: the
  settings are a separate screen, as the list page, where the person
  changes everything and talks to the agent, not a popover; a private
  rule is set in the settings, as the rule for a new topic.

## Revisit when

The page is built (#115) and the owner walks it.

## Options considered

- Settings as a chat: a pinned summary first, then cards with live
  controls: dropped on 2026-12-06 (#104) for the page, which keeps the
  talk in the field under it and shows every setting at once.
- The agent's details in a popover on its name: dropped on 2026-12-06,
  because the settings need room to change everything and to talk to
  the agent.

## Links

PDR 0009, PDR 0011, PDR 0024, PDR 0025, PDR 0026, #37, #104, #115
