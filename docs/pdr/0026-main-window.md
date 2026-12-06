# 0026 The window: the rail, the agents as tabs, the chat, and the agent's panel

- Status: accepted
- Level: feature
- Date: 2026-12-06

## Updates

- 2026-12-06 #108: Decision. Was: "When the Constructor comes is Q-8 in `PRODUCT.md`."

## Decision

The window follows Safari. Left to right:

- The workspace rail, as it is built: a tile for each workspace, "+"
  after them, and the runners button at its foot. The sketches also
  draw a tile for Home on top; Home comes with the main chat above the
  workspaces (PDR 0008, M4).
- The agents of the workspace as tabs above the chat. The main agent
  is the first tab, marked ★. A tab's label is the agent's name, with
  the count of what waits for the person. "+" ends the strip. With many
  agents the tabs scroll, and the main agent stays pinned.
- The chat with the agent of the open tab, right after the rail. No
  list panel stands between the rail and the chat. The chat with the
  agent is the navigation.
- The agent's panel on the right, which adds to the agent and its chat:
  Chat on top; then Topics; Tasks, with the agent's routines and their
  schedule (PDR 0010), as its pulse; and Screens. What is open is lit.
  Each section shows the first rows that fit the window's height, and
  its last row, as "All topics · 27 ›", opens the list page. ◫ and the
  View menu show and hide the panel.

The window opens a workspace on its main agent. A switch back to a
workspace shows the tab that was open in it last, and each tab keeps
where the person was in it.

A topic, a task, a screen and the list page open inside the agent's
tab:

- ‹ or ⌘[ goes back. A second click on the open tab goes to the
  agent's chat. ⌃Tab switches agents; ⌘1–9 switch workspaces.
- A screen has a field under it that changes it in words; the agent's
  answer stands above the field.
- The list page holds one field and filters by kind: All, Topics,
  Tasks, Screens, Closed. Typing filters the list at once, by name and
  by text. Enter sends the text to the agent, which answers across
  kinds: topics, a screen, a task. The page finds what its agent
  holds: a project agent's own topics, tasks and screens, and for the
  main agent those of the whole workspace. It reads no other
  workspace.

No search field stands in the toolbar, anywhere.

The menu bar holds movement and windows: Back, the agents, the
workspaces, the panel, and Open in New Window. Beside them stand only
the commands that make a place to talk in: New Workspace… (⇧⌘N, as
built), New Agent (⌘T) and New Topic. A command that cannot run is
dimmed in the menu bar, never hidden; in the window, a control that
cannot be pressed is hidden. Other work, as a task or a screen, is
asked of an agent in words (PDR 0024).

⌘K opens one field, as Safari's address field. It finds by name the
agents, topics, tasks and screens of the current workspace, and the
commands of the menu bar. With no match, Enter sends the text to the
agent of the open tab.

A new agent: "+" at the end of the tabs, New Agent (⌘T, also found
with ⌘K), or words to the main agent open a new tab with the
Constructor's chat, and the agent's draft beside it. The tab takes the
agent's name once the agent is made. The Constructor comes in M2. In
M1, "+" and New Agent open a sheet of the agent's name and its
repositories, and only that sheet makes an agent (PDR 0017, #112).

The sketches of each state are in
[`2026-12-06-project-is-an-agent-sketches.html`](../superpowers/specs/2026-12-06-project-is-an-agent-sketches.html),
with a PNG of each beside it. They show the layout and the flow, not
the look.

The work: the window #103, topics #105, the list page #106, ⌘K #107, a
new agent #108, and its sheet in M1 #112, screens #109.

## Rests on

- The owner's choices on 2026-12-06, on the sketches: the agents as
  tabs, the main agent first; no list panel left of the chat, because
  it visually separates the person from the chat with the agent; the
  panel on the right for topics, tasks and links to the agent's screens
  and dashboards; Back to the agent's chat from every topic, for every
  agent; the menu bar with movement and windows, plus ⌘K; no search
  field in the toolbar, because it stands too far from the content;
  the list page inside the tab, as long as it keeps the rules of every
  page and has Back.
- A review of the sketches against Apple's Human Interface Guidelines
  and the SwiftUI skills on 2026-12-06. The owner kept the chat as the
  navigation, against the guideline that puts navigation on the leading
  side.

## Revisit when

The native window is built (#103) and the owner walks it.

## Options considered

- A list of projects, agents or topics left of the chat: dropped,
  because it separates the person from the chat.
- The agents in the rail, with a toolbar for each screen: dropped on
  2026-12-05, because the agents were tied to nothing and a chat
  started through projects.
- The agents in the toolbar as a row of characters (#81): dropped for
  the tabs.
- A search field in the toolbar: dropped, because it stands too far
  from the content.
- The full list of a section in the ⌘K field, or in a window of its
  own: dropped for the list page inside the tab. A palette closes on a
  click outside it, and a window of its own adds windows to manage.

## Links

PDR 0003, PDR 0008, PDR 0010, PDR 0013, PDR 0017, PDR 0023, PDR 0024,
PDR 0025, #15, #63, #81, #103, #105, #106, #107, #108, #109, #112
