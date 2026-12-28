# 0026 The window: the switcher and the projects on the rail, the agents of a project as tabs, the chat, and the agent's panel

- Status: accepted
- Level: feature
- Date: 2026-12-06

## Updates

- 2026-12-28 #15: Decision, Rests on, Revisit when and Options considered. Was: no word on the field of the chat, "those that wait for the person, those that failed, those that work, then the paused ones", "apart from the chat of #15", "The chat of #15 is built, and the owner walks the window with it." and "because the page of a task shows no talk until #15, so a quote leads nowhere".
- 2026-12-26 #106: Decision, Options considered and Links. Was: "its last row, "Show All Finished Tasks", the older ones, until the list page (#106).", "The list page holds one field and filters by kind: All, Topics, Tasks, Screens, Closed. Typing filters the list at once, by name and by text." and "Whether the page of a project's main agent finds those of each agent of its project is open in #106."
- 2026-12-26 #50: Decision. Was: "A topic, a task, a screen, the list page and the settings page open inside the agent's tab".
- 2026-12-25 #151: Decision. Was: "In M1 the panel holds Chat and Tasks, the agent's sessions."
- 2026-12-18 #94: Decision, Rests on and Options considered. Was: "The pictures, the controls, the rail, the tabs, the toolbar, the panel, the sheets, the tray and the Settings window keep the size of macOS; a symbol inside a line of text scales with it."
- 2026-12-18 #137: Decision, Rests on, Options considered and Links. Was: "The same pane picks the appearance of the app: Auto, which follows macOS, Light or Dark." and "View holds the panel;".
- 2026-12-18 #136: Decision, Rests on, Revisit when and Options considered. Was: "The rail: a floating glass column from the top of the window, tinted as the Dock so that it stands off the chat, which holds the window buttons.", "A flame and "+" stand bare, as the icons in the Dock; initials stand on a plate of the agent's colour.", "The pill at the rail's edge marks the open tile.", "An agent shows as its character's flame, or as its initials by the setting Agent icons in Settings (⌘,)." and "The native window is built (#103) and the owner walks it."
- 2026-12-17 #124: Decision. Was: "The rail: a floating glass column from the top of the window, which holds the window buttons.", "Under them, the switcher of workspaces: a pull-down with the workspaces, a check on the open one, and New Workspace….", "Under it, the main agent of the workspace on a round plate, then a tile for each project of the workspace, on a square plate, with the count of what waits for the person, and "+", which makes a project (#112).", and "No ★ marks a main agent, on the rail, on the tabs or in text: its shape and its first place say it."
- 2026-12-07 #103: Decision. Was: "Under it, the main agent ★ of the workspace, then a tile for each project of the workspace, with the count of what waits for the person, and "+", which makes a project.", "The agents of the open project as tabs above the chat. The project's main agent is the first tab, marked ★ and named as the project.", ""+" ends the strip.", "⌃Tab switches the agents of the open project; ⌘1–9 switch workspaces.", and "The menu bar holds movement and windows: Back, the agents, the projects, the workspaces, the panel, and Open in New Window."
- 2026-12-06 #108: Decision. Was: "When the Constructor comes is Q-8 in `PRODUCT.md`."
- 2026-12-06 #104: Decision and title. Was: "The workspace rail, as it is built: a tile for each workspace, "+" after them, and the runners button at its foot. The sketches also draw a tile for Home on top; Home comes with the main chat above the workspaces (PDR 0008, M4).", "The agents of the workspace as tabs above the chat.", "In M1, "+" and New Agent open a sheet of the agent's name and its repositories, and only that sheet makes an agent (PDR 0017, #112).", and the title "The window: the rail, the agents as tabs, the chat, and the agent's panel".
- 2026-12-08 #112: Decision. Was: "A new project: "+" on the rail and New Project… open a sheet of the project's name and its repositories, which makes the project with its main agent."

## Decision

The window follows Safari. Left to right:

- The rail: a flat grey column from the top to the bottom of the
  window, 90 pt wide, with a hairline on its right edge, which holds
  the window buttons. Under them, the switcher of workspaces: a
  pull-down with the workspaces, a check on the open one, and New
  Workspace…. Its button is the open workspace's tile, with no chevron,
  on a stack, as a stack in the Dock: a layer for each other place, two
  at most, in the tile's own colour, which fan out on hover. Nothing of another workspace shows at rest. Under it, the
  main agent of the workspace, then a tile for each project of the
  workspace, with the count of what waits for the person, and "+",
  which makes a project (#112). A flame of 60 pt and "+" stand bare;
  initials stand on a plate of the agent's colour. A grey plate marks
  the open tile, and a lighter one the tile under the pointer; with
  Increase Contrast, the open plate gets a ring.
  The runners button stays at its foot (PDR 0003, PDR 0024). No tile
  for Home: whether Home and the router stand above the workspaces is
  Q-9 in `PRODUCT.md` (PDR 0008).
- The agents of the open project as tabs, in a row under the toolbar
  over the chat, in the look of the window tabs of macOS 27. The
  project's main agent is the first tab, pinned, with its icon alone:
  the title above it names the project. No ★ marks a main agent, on the
  rail, on the tabs or in text: its flame and its first place say it.
  A tab's label is the agent's name, with no line under it, and the
  count of what waits for the person. With one agent there is no row,
  as macOS shows no tab bar for a window with one tab. From M2, "+"
  ends the row (#108). With many agents the tabs scroll, and the main
  agent stays pinned. The main agent of the workspace has no
  strip of tabs: its place works as one tab, and what this PDR says of
  an agent's tab holds there too.
- The chat with the agent of the open tab, right after the rail. No
  list panel stands between the rail and the chat. The chat with the
  agent is the navigation. The character of the agent stands in its
  centre, and the field "Message <name>" at its foot. A message starts a
  task and opens its page. A line under the field says where the task
  works, and that the agent sees everything that the person can see on this
  Mac. The person picks no repository, no harness and no model.
- The agent's panel on the right, which adds to the agent and its chat:
  Chat on top; then Settings, which opens the agent's settings page
  (PDR 0013); Topics; Tasks, with the agent's routines and their
  schedule (PDR 0010), as its pulse; and Screens. What is open is lit.
  Each section shows the first rows that fit the window's height, and
  its last row, as "All topics · 27 ›", opens the list page. ◫ and the
  View menu show and hide the panel. In M1 the panel holds Chat,
  Settings and Tasks. Tasks shows the open tasks of the agent always:
  those that wait for the person, those that failed, those that work or
  whose reply was seen, then the paused ones (PDR 0029). Under them, Finished shows the finished tasks for
  the days of the setting (PDR 0029). The last row, "All tasks · 57 ›",
  opens the list page, which holds the older ones too.

An agent shows as its character's flame, or as its initials by the
setting Agent icons in the pane Appearance of Settings (⌘,). The same
pane picks the appearance of the app: Auto, which follows macOS, Light
or Dark; and the text size, a slider of five steps, 13, 15, 18, 22 and
26 pt of body text, 13 by default, with Reset off the default. Only the
text of the content scales, as in Messages and Mail: the centre, the
pages of a tab and the chat. The pictures, the controls, the rail, the
tabs, the toolbar, the panel, the sheets, the tray and the Settings
window keep the size of macOS, but the text that a sheet shows to read
scales: the contents of a skill or a plugin, and the changes of an
update with its diff. A symbol inside a line of text scales with it.
No text of the content is smaller than the body, but code: a line under
the title of a row, a hint, a count or a note is body text in a grey of
our own, #646464 in Light and #9e9e9e in Dark, darker than the grey of
macOS. The title of a row is semibold, except a file in the contents
of a skill or a plugin. The lines of a row are 3 pt apart, and the
header of a section is 15 pt in the regular weight. With Increase Contrast on,
the grey is the one of macOS, which macOS makes stronger. The main agent of a workspace is
its flame in the workspace's colour in both (PDR 0023).

The window opens a workspace on its main agent. A switch back to a
workspace shows the project and the tab that were open in it last, and
each tab keeps where the person was in it.

A topic, a task, a screen, an artefact (PDR 0030), the list page and the
settings page open inside the agent's tab; a click on the agent's name in
the title opens its settings page:

- ‹ or ⌘[ goes back. A second click on the open tab goes to the
  agent's chat. ⌃Tab switches the agents of the open project (#108).
  ⌘1 opens the main agent of the workspace, and ⌘2–9 its projects in
  rail order. ⌃⌘1–9 switch workspaces, as the switcher does.
- The page of a task holds its talk (PDR 0018), and at its foot the state
  of the task and one field. The end of the field sends, answers, pauses
  the work or goes on with it, by what the task does; Esc pauses too. ⋯
  at the end of the state holds Finish Task.
- A screen has a field under it that changes it in words; the agent's
  answer stands above the field.
- The list page holds one field and filters by kind: All, Topics,
  Tasks, Screens, Closed. Typing filters the list at once, by name, and
  from #180 by text. Enter sends the text to the agent, which answers
  across kinds: topics, a screen, a task (#181). The page finds what its
  agent holds: a project agent's own topics, tasks and screens, for the
  main agent of a project those of each agent of the project, and for
  the main agent of a workspace those of the whole workspace. It reads
  no other workspace. In M1 it holds tasks, with the filters All and
  Closed, and the filter by name.
- A row of the list page says what the person needs to pick a task: the
  symbol and the words of its state, the question that it waits with or
  its last action, its date, and its agent with a dot in the agent's
  colour. The open tasks come first, then the closed ones by month. The
  commands of a task, as its pause, are in the context menu of the row
  and in a ⋯ menu that shows under the pointer.

No search field stands in the toolbar, anywhere.

The menu bar holds movement, windows and the size of the text. A Go menu, as Finder's, holds
Back, Main Agent, the projects and a Workspace submenu with the
workspaces; View holds the panel, and Make Text Bigger (⌘+), Make
Text Smaller (⌘−) and Make Text Normal Size (⌘0), as Messages; and Open in New Window comes with
#108. Beside
them stand only the commands that make a place to talk in: New
Workspace… (⇧⌘N, as built), New Project…, New Agent (⌘T) and New
Topic. A command that cannot run is
dimmed in the menu bar, never hidden; in the window, a control that
cannot be pressed is hidden. Other work, as a task or a screen, is
asked of an agent in words (PDR 0024).

⌘K opens one field, as Safari's address field. It finds by name the
projects, agents, topics, tasks and screens of the current workspace, and the
commands of the menu bar. With no match, Enter sends the text to the
agent of the open tab.

A new agent of a project: "+" at the end of the tabs, New Agent (⌘T,
also found with ⌘K), or words to a main agent open a new tab with the
Constructor's chat, and the agent's draft beside it, in the open
project or in the project that the words name.
The tab takes the agent's name once the agent is made. The Constructor
comes in M2. A new project: "+" on the rail, New Project… (⌘N) and the
button New project in the centre of a workspace with no project open a
sheet of the project's name and the shape and the colour of its main
agent, which makes the project with that agent and opens it. The
repositories of a project come through the connectors (#37). In M1 an
agent comes only with a new
project or a new workspace, as its main agent (PDR 0017, #112).

The sketches of the rail, the tabs and the settings page are in
[`2026-12-06-workspaces-projects-agents-sketches.html`](../superpowers/specs/2026-12-06-workspaces-projects-agents-sketches.html),
and those of a topic, a screen, the list page and ⌘K in
[`2026-12-06-project-is-an-agent-sketches.html`](../superpowers/specs/2026-12-06-project-is-an-agent-sketches.html),
whose rail and tabs are out of date. PNGs of the main states are
beside them. They show the layout and the flow, not the look.

The work: the window #103, topics #105, the list page #106, ⌘K #107, a
new agent #108, a new project in M1 #112, screens #109, the settings
page #115.

## Rests on

- The owner's choices on 2026-12-07, in the spec of #103: ⌘1 for the
  main agent and ⌘2–9 for the projects, because the person switches
  workspaces rarely; the floating glass rail; tabs that look native;
  the icons by a setting, to judge both in the live app.
- The owner's choices on 2026-12-17, on screenshots of the live app
  in both appearances: the faces with no plate at rest, "+" with no
  frame, and the switcher as a stack.
- The owner's choices on 2026-12-18, on the live app and a throwaway
  build of it in both appearances: a flat grey rail as Grok's, the plate
  on the open tile, faces of 60 pt, a rail of 90 pt between the window
  buttons and Back, and the appearance of the app in Settings. The
  text size, of the content's text only, as Messages and Mail, and
  not in the chat alone. On macOS 27 `dynamicTypeSize` does not
  change the size of text, and Dynamic Type is not a feature of macOS.
- The owner's choice on 2026-12-18, in the walk of #94: the text to
  read in a sheet scales, as the contents of a skill and a diff of a
  thousand lines are read as the content is; the title of the sheet,
  its fields, its buttons and the dialogs of macOS do not.
- The owner's choices on 2026-12-19, in #149, on a throwaway build of
  the live app with a panel of knobs: the lines under the title of a
  row at the size of the body and in a darker grey, as Grok shows
  them; the title of a row semibold; the header of a section 15 pt
  regular. Measured before: the body of 13 pt matched Raycast and Grok,
  and the lines of 10 pt in the grey of macOS, about 4:1, were the gap.
  Declined: a regular title of a row, as Grok's, and the grey of macOS.
- The owner's choices on 2026-12-06, in the brainstorm of #104: three
  levels, a workspace, its projects and the agents of a project; the
  switcher of workspaces on top of the rail, and the projects on the
  rail; the settings as a page in the agent's tab.
- The owner's words on 2026-12-05: the person switches workspaces
  rarely, and shares the screen, so nothing of another workspace shows
  at rest.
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

The owner worked in the window with the chat of #15 for a week.

## Options considered

- The search by text on the list page in M1: put off on 2026-12-26 (#106)
  to #180, because the page of a task showed no talk then, so a quote led
  nowhere.
- The older tasks in the panel, with no page in M1: dropped on 2026-12-26
  (#106). About 45 tasks unfold into the narrow panel after a month.
- A ⋯ button that always shows on each row of the list page: dropped on
  2026-12-26 (#106), as 700 of them are noise.
- The flame of the agent on each row of the list page: dropped on
  2026-12-26 (#106) for a dot in its colour. Each flame is a live view of
  its own (ADR 0016).
- A zoom of the whole window, as Slack's and Chrome's: dropped on
  2026-12-18 (#137) for the text of the content, as Messages and Mail.
  The toolbar and the window buttons keep their size in any case.
- Each sheet at the size of macOS, its text to read too: dropped on
  2026-12-18 (#94) for the contents of a skill or a plugin and the diff
  of an update, which the person reads as the content.
- ⌘1–9 for the workspaces: dropped on 2026-12-07 (#103), for the
  projects, which the person switches more often. The workspaces took
  ⌃⌘1–9.
- ★ on a main agent: dropped on 2026-12-07 (#103), because its shape and
  its first place say it.
- The floating glass rail tinted as the Dock, the pill at the rail's
  edge on the open tile, and the faces of 48 pt: dropped on 2026-12-18
  (#136). The owner found the gradient of the glass heavy, and chose a
  flat grey column with larger faces. A grey ring on the open tile, as
  Slack's, and a raised card, as Ice Cubes', were dropped the same day
  for the plate. A rail of 98 pt, with the window buttons in its middle,
  was dropped because Back runs over it.
- Plain glass on the rail: dropped on 2026-12-17 (#124). On the white
  chat it takes the chat's colour and fades into it, at 1.03:1; the tint
  as the Dock gives 1.40:1, and 1.80:1 in dark mode.
- A rail of solid dark, as Telegram's and Slack's; the rail in the
  workspace's colour; the sidebar material of Finder: dropped on
  2026-12-17 (#124) for the tint as the Dock. The first two leave the
  Liquid Glass of the guidelines, and the colour also hides the
  switcher; the material gives 1.28:1 and changes with the wallpaper.
- A grey plate under each face on the rail, round for the main agent
  and square for a project: dropped on 2026-12-17 (#124). The plates at
  rest drew more than the characters, and the pill marks the open tile.
  A plate on the open tile alone, as a sidebar's selection, was dropped
  too; it came back on 2026-12-18 (#136).
- A dashed frame around "+": dropped on 2026-12-17 (#124). With bare
  faces it was the strongest frame on the rail.
- The switcher as a tile with a chevron: dropped on 2026-12-17 (#124),
  because it looked as a plain select. A stack of grey layers was
  dropped too, as it fades in dark mode, and a stack to the side, as it
  reads as a smear.
- The tabs in the toolbar row, as Safari's compact tabs: dropped on
  2026-12-07 (#103). The title, the tabs and the rail stood out of line.
- A list of projects, agents or topics left of the chat: dropped,
  because it separates the person from the chat.
- A sheet of the project's name and its repositories: dropped on
  2026-12-08 (#112), because the owner chose to connect the
  repositories through the connectors, decided apart (#37).
- A tile for each workspace on the rail, and the agents of the whole
  workspace as tabs: dropped on 2026-12-06 (#104), because a project
  needs several agents, and the tiles of other workspaces are noise
  inside one.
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
PDR 0025, PDR 0029, #15, #63, #81, #103, #104, #105, #106, #107, #108, #109,
#112, #115, #136, #137, #151, #180, #181, #182
