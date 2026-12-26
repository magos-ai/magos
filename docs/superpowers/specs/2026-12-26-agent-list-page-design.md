# One page lists all tasks of an agent and filters them by name (#106)

**Problem:** when a task ended longer ago than the days of the setting,
the person reaches it only through "Show All Finished Tasks", which
unfolds every older task into the narrow panel, with no filter and no
date.

**Touches:** `apps/mac/Sources/Magos/Window/AgentInspector.swift:50` the
sections Tasks and Finished, and the row to replace;
`apps/mac/Sources/Magos/Sessions/TaskList.swift:5` the groups and the
order of the tasks; `apps/mac/Sources/Magos/Window/WindowPlaces.swift:208`
`Page`, the pages of a tab;
`apps/mac/Sources/Magos/Window/MainView.swift:162` the view of each page,
and `:76` the inspector;
`apps/mac/Sources/Magos/Workspaces/SessionPlaces.swift:47` the sessions
of an agent, a project and a place;
`apps/mac/Sources/Magos/Sessions/SessionDisplay.swift` the title and the
state words of a task;
`apps/mac/Sources/Magos/Workspaces/SheetLook.swift:14` `SheetField`, the
text field to use again.

**Verdict:** do it another way. Both readers of `craft:product` (Opus and
Codex, each with a web search) said: build the page now with a filter by
name, and put off the search by text and the question to the agent.

- M1 asks only that the older tasks are on this page.
- At the rate of the last 30 days, 60 merged pull requests, about 45 tasks
  are out of the panel after a month, and about 350 after half a year.
- A quote has nowhere to lead: the page of a task shows no talk until #15.
- Enter has nobody to send to: there is no chat with an agent until #15.

**Rests on:** the person knows an old task by its number, its name or its
date. This is the weak point: the name of a task is the first line of its
first message, and 14 of 32 sessions on the development of Magos start
with only an issue number. #41 now holds the fix.

**Touches decisions:** PDR 0026. The filter Tasks, which the owner chose on
2026-12-25, waits for topics. PDR 0008 and ADR 0005 stay as they are.

## Goals

- The last row of the tasks in the panel, "All tasks · 57 ›", opens the
  page in the agent's tab. It takes the place of "Show All Finished Tasks".
- The page lists every task that its agent holds, and typing filters the
  list at once, by name.
- The filter Closed shows only the tasks that ended.
- A click on a row opens the page of the task. ‹ and ⌘[ go back to the
  list, with the typed text and the filter as they were.

## Not here

| What | Where |
| --- | --- |
| The search by text, with a quote | #180 |
| Enter, which asks the agent in words | #181 |
| The agent brings up an abandoned task by itself | #182 |
| Topics and screens on the page, and the filters by kind | #105, #109 |
| A way to end a task | #15, #41 |
| Copy Session ID and Open in Terminal in the menu | #142 |
| A button to pause a task on its page | #15 |

The core and the protocol do not change: the protocol has the pause of a
task since #151, and the app sends it here for the first time.

## The page

```
‹  Shop
[ Filter by name                         ]
( All · 57 | Closed · 45 )

Open
 ?  #21 Billing migration                      since 3 Dec
    Waiting for you · Round the tax for each line?  ● Shop

October 2026
 ✓  #19 Retention policy                            12 Oct
    Done · took 2 days                          ● Marketing
```

- The field and the two filters stay above the list while it scrolls. The
  field has the focus when the page opens, so the person can type at once.
- **The filter by name** takes the title that the row shows. It ignores the
  case and the accents, in each alphabet, by the rules of the system
  (`localizedStandardContains`). Spaces around the text do not count. An
  empty field shows all. A number, as "#21", is a part of the title: a
  task has no number of its own.
- **Closed** and the text work together: the list shows the closed tasks
  whose name has the text.
- **The counts** beside All and Closed count the tasks of the page, not the
  hits.
- **The order:** the open tasks in the order of the panel (they wait for
  the person, they failed, they work, they are paused) under the header
  Open, then the closed ones, the last one that ended first, under a
  header for each month.
- **A row** has at its start the symbol of its state. Only the two states
  that ask for the person have a colour: the accent colour for a task that
  waits, red for one that failed. The words beside it say the same.
  - The title, and under it the state as in the panel (`stateTitle`, so a
    named step gives "Review · failed") with more: the question that waits
    for the person, else the last action of a task that works; for a closed
    task its count of steps, when it had several, and the time that it took.
    "Waiting for you" is in the accent colour, as in the panel.
  - At the end of the row, the date: the end of a closed task, and "since"
    with the start of an open one. Under it, the owner of the task when it
    is another agent than the one of the page, with a dot in its colour. In
    a narrow window or with large text, both stand under the other lines, so
    the title keeps the width.
- **The commands of a task** are in the context menu of its row, and in a ⋯
  menu that shows while the pointer is over the row, as on the rows of the
  library: Show in <the owner>, which opens the task at its own agent;
  Pause, or Continue for a paused one, and both when a message woke a step
  of a paused task; and Copy Name. A command that cannot run is left out, as
  the pause of a task from an older build. When the core refuses a pause, the
  row says why while the task is open.
- **With the keyboard,** Tab goes from the field to the list, the arrow keys
  choose a row and Return opens its task.
- **No row to show:** "No tasks yet.", "No closed tasks yet." or "No task
  has “x” in its name."
- Enter in the field does nothing, and the page draws no ↑ and no hint of
  it.
- The text follows the text size of the content (`apps/mac/AGENTS.md`). The
  field and the filters are controls, and keep the size of macOS.

## What the page holds

| The page of | Its tasks | The owner in a row |
| --- | --- | --- |
| The main agent of a workspace | Each task of the workspace | The project, or the agent when it is not the main one |
| The main agent of a project | Each task of the project | The agent |
| Another agent of a project | Its own tasks | None |
| "Other", which has no agent | Each task of no workspace | None |

This answers the open question of #106: the main agent of a project sees
its whole project, as the main agent of a workspace sees its whole
workspace. In M1 a project has one agent, so nothing differs yet.

The panel still shows only the agent's own tasks. The count in
"All tasks · 57 ›" is the count of the page, so on the main agent of a
workspace it can be larger than the panel shows.

## The panel

- "All tasks · N ›" is the last row, under Tasks and Finished. It shows
  while the page has a task, also when the agent has none of its own.
- What is open is lit (PDR 0026): the row while the page shows. Under a task
  that the person opened from the page, the row of that task is lit, when the
  panel has one. A click on "All tasks" then goes back to the page. The first
  design kept "All tasks" lit there. The review of the build changed it: a
  list takes no click on the row that is lit, so there was no way back by it.
- Finished keeps the tasks of the days of the setting.

## The code

- `Page` gets the case `list`.
- `Window/ListPage.swift`, new: the page and its row. The name is the one
  of PDR 0026, as topics and screens join it.
- `TaskList` loses `older`, which only the old row and one test read. The
  test changes with it. The page makes a
  `TaskList` with `keepDays: 0`, which keeps every closed task in
  `finished`. The filter by name is a pure function beside it.
- `SessionPlaces.swift` gets one function for the table above, which uses
  the three look-ups that are there, and one for the owner.
- `SessionStore` sends the pause and the way on, and keeps why the core
  refused one.
- The typed text and the filter are state of the page. The page has the
  identity of its agent, so the text of one agent never shows on the page
  of another. A switch to another tab and back opens the page with an
  empty field.
- The identity on the inspector, `.id(key)`, goes: it was only for the old
  row.

No new structure, dependency or data store, so no ADR. The change keeps
each invariant of `docs/ARCHITECTURE.md`: they are about the core, the
Servo, licences and names of services.

## Approaches

1. **The page in the app, with a filter by name.** Picked by the owner on
   2026-12-26: "by name for now, the full search later". The names, the
   states and the dates are in the app already. The next likely change,
   the search by text, adds hits to the same list.
2. **The search by text now.** A command of the protocol, an index with a
   migration, quotes and an order of hits. On a made-up year of work with
   121 MB of talk, an index answers in 1 to 3 ms and takes 134 to 358 MB;
   a scan with no index takes about 1 s. Put off to #180, because a quote
   has nowhere to lead yet.
3. **Keep the row in the panel, and move #106 back to M2.** Dropped: about
   45 tasks unfold into the narrow panel after a month.

## The look of the rows

On 2026-12-26 the owner saw the first build, two plain lines in each row,
and asked for a review with the design skill for the Mac: more to read in a
row, a less dull list, and the commands of a task in a menu, with three dots
or by a right click. The review by Apple's guidelines gave:

- The right half of the page was empty, each state looked the same, and 700
  rows ran with no break. So: a symbol, the date and the owner at the end of
  the row, and the months.
- The question that a task waits with was not on the page. It is what the
  person needs first.
- Both menus, from one list: the context menu is what a Mac user tries, and
  the guidelines ask to show its commands in the window too. A ⋯ on each of
  700 rows is noise, so it shows under the pointer.
- No flame in a row, only a dot in the agent's colour: each flame is a live
  Metal view of its own (ADR 0016), and nobody measured a list of them.

## Decided by whom

The owner: the page in M1 (2026-12-25), the filter by name first
(2026-12-26), a richer row with a menu (2026-12-26), and from PDR 0026 the field above the list, no field in the
toolbar, and the page in the tab.

My calls, open to correction: the scope of a project's main agent; no
filter Tasks until topics come; the count of the page in the panel; the
order; the dates; the focus in the field; the empty field after a switch
of the tab; what a row shows, and the commands in its menus.

## The check

- Tests of the pure parts: the filter by name (case, accents, Cyrillic,
  spaces, no text), Closed with a text, the order, the three scopes and
  "Other", the name of the owner, the groups, the words of a row, and the
  pause with a refusal.
- A walk in a debug build on a scratch core with made-up tasks: the row in
  the panel and its lit state, the filter, a task and back, two agents
  with the page open, the largest text size, Light and Dark, and VoiceOver
  labels.
- `make check`.

## Docs

PDR 0026: the panel, the list page and the open question, with a line in
Updates; the issues of the parts put off. PDR 0008: the numbers of those
issues. The codemap of `docs/ARCHITECTURE.md`: `ListPage.swift`.
