# The list page of an agent: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One page in the agent's tab lists every task that the agent
holds, filters them by name as the person types, and takes the place of
"Show All Finished Tasks" (#106).

**Architecture:** The Mac app alone. Pure functions give the tasks of the
page, the filter and the words of a row; `ListPage` shows them as a page of
the agent's stack; the panel gets one row that opens it.

**Tech Stack:** SwiftUI on macOS 27, Swift 6.4, swift-testing.

**Spec:** `docs/superpowers/specs/2026-12-26-agent-list-page-design.md`

## Global Constraints

- No change of the core, the protocol or `packages/protocol`.
- Before an edit of Swift code, load `swiftui-specialist` and
  `swiftui-expert-skill` of `apps/mac`.
- Content text: `contentFont(weight: .semibold)` for the title of a row,
  `contentFont()` in `.contentSecondary` for each other line, 3 pt between
  the lines. The field, the filters and the panel keep the size of macOS.
- Copy: "Filter by name", "All · N", "Closed · N", "All tasks · N ›",
  "No tasks yet.", "No closed tasks yet.", "No task has “x” in its name."
- Format with
  `swift format --in-place --recursive apps/mac/Package.swift apps/mac/Sources apps/mac/Tests`.
- Commit messages: `type: sentence`, no `Co-Authored-By:`.

## Review Focus

1. Two agents with the page open: the text typed on one never shows on the
   other. Walk step in Task 4.
2. A task ends, or a new one starts, while the page is open with a text in
   the field: the list follows, and the text and the focus stay. Walk step
   in Task 4.
3. A title longer than the row: one line, cut at the end, and the filter
   still finds a word of the cut part. Test in Task 1, walk step in Task 4.
4. 700 tasks: typing stays smooth. Walk step in Task 4.
5. The window at 700 pt with the panel open, at the text size 26: the row
   keeps its state and its date readable. Walk step in Task 4.

---

### Task 1: The tasks of the page, the filter and the words of a row

**Files:**
- Modify: `apps/mac/Sources/Magos/Sessions/TaskList.swift`
- Modify: `apps/mac/Sources/Magos/Sessions/SessionDisplay.swift`
- Modify: `apps/mac/Sources/Magos/Workspaces/SessionPlaces.swift`
- Test: `apps/mac/Tests/MagosTests/TaskListTests.swift`
- Test: `apps/mac/Tests/MagosTests/SessionPlacesTests.swift` (new)

**Interfaces:**
- Produces, in `TaskList`:
  `func named(_ text: String, closed: Bool) -> [TaskSummary]`. The open tasks, then `finished`; with `closed`, only `finished`. A list made with `keepDays: 0` has every ended task in `finished`.
- Produces, in `SessionDisplay.swift`:
  `func dateWords(_ task: TaskSummary) -> String`. The day of `endedAt`, else "started" and the day of the start of the first step, each by `.formatted(date: .abbreviated, time: .omitted)`.
- Produces, in the extension of `WorkspaceStore` in `SessionPlaces.swift`:
  - `func sessions(listedBy agent: Agent, in workspace: Workspace, overview: Overview) -> [Session]`
  - `func owner(of task: TaskSummary, listedBy agent: Agent, in workspace: Workspace) -> String?`

- [ ] **Step 1:** Write the failing tests.

In `TaskListTests.swift` the helper `task` gets a parameter
`title: String = "Fix the login bug"`. New tests:

```swift
@Test func theFilterFindsAPartOfTheNameInAnyCaseAndWithNoAccents() {
  let billing = task(.working, title: "#21 Billing migration")
  let menu = task(.done, ended: 2, title: "Café menu")
  let prices = task(.done, ended: 1, title: "Поднять Цены")
  let page = list([billing, menu, prices], keepDays: 0)
  #expect(page.named("bill", closed: false) == [billing])
  #expect(page.named("#21", closed: false) == [billing])
  #expect(page.named(" CAFE ", closed: false) == [menu])
  #expect(page.named("цены", closed: false) == [prices])
  #expect(page.named("shop", closed: false) == [])
}

@Test func theFilterTakesTheNameThatTheRowShows() {
  let end = String(repeating: "long ", count: 60) + "needle"
  let long = task(.done, ended: 2, title: end)
  let blank = task(.done, ended: 1, title: " ")
  let page = list([long, blank], keepDays: 0)
  #expect(page.named("needle", closed: false) == [long])
  #expect(page.named("claude", closed: false) == [blank], "it shows its harness")
}

@Test func thePageShowsTheOpenTasksFirstAndClosedOnlyTheEndedOnes() {
  let working = task(.working, started: 1)
  let waiting = task(.waiting, started: 2)
  let old = task(.done, ended: ago(days: 90))
  let new = task(.failed, ended: ago(days: 1))
  let page = list([working, waiting, old, new], keepDays: 0)
  #expect(page.named("", closed: false) == [waiting, working, new, old])
  #expect(page.named("  ", closed: true) == [new, old])
  #expect(page.named("login", closed: true) == [new, old])
}

@Test func theDateIsTheEndOfAClosedTaskAndTheStartOfAnOpenOne() {
  let day = { (ms: Int) in
    Date(timeIntervalSince1970: Double(ms) / 1000).formatted(date: .abbreviated, time: .omitted)
  }
  let (start, end) = (ago(days: 9), ago(days: 2))
  #expect(dateWords(task(.done, started: start, ended: end)) == day(end))
  #expect(dateWords(task(.working, started: start)) == "started \(day(start))")
}
```

`SessionPlacesTests.swift` makes a workspace "Work" with the projects "Shop"
(the main agent and "Development") and "Blog" (its main agent), a second
workspace "Home", and one session for each of: the main agent of Work, the
two agents of Shop, the agent of Blog, Home, and no workspace. Tests:

```swift
@Test func theMainAgentOfAWorkspaceListsTheWholeWorkspace()  // the 4 sessions of Work, and none of Home
@Test func theMainAgentOfAProjectListsEachAgentOfItsProject()  // the 2 of Shop
@Test func anotherAgentListsItsOwnTasks()  // the 1 of Development
@Test func aRowNamesItsOwnerOnlyWhenItIsAnotherAgent()
// on Work: nil for its own, "Shop", "Development", "Blog"
// on the main agent of Shop: nil for its own, "Development"
```

- [ ] **Step 2:** Run
  `swift test --package-path apps/mac --filter 'TaskList|SessionPlaces'`.
  Expected: it does not compile, as `named`, `dateWords`,
  `sessions(listedBy:)` and `owner(of:)` are missing.
- [ ] **Step 3:** Implement the four functions. `named` trims the text with
  `.whitespacesAndNewlines`, and compares `displayTitle(task.steps[0])` with
  `localizedStandardContains`; an empty text finds all, which that function
  does not. `sessions(listedBy:)` picks one of the three look-ups that are
  there. `owner` takes `location(of: task.steps[0])`: nil for the agent
  itself, the name of the project for its main agent, else the name of the
  agent.
- [ ] **Step 4:** Run the same command. Expected: PASS.
- [ ] **Step 5:** Commit `feat: find the tasks that the list page of an agent holds, by name`.

### Task 2: The page and its row in the panel

**Files:**
- Create: `apps/mac/Sources/Magos/Window/ListPage.swift`
- Modify: `apps/mac/Sources/Magos/Window/WindowPlaces.swift:208` (`Page`)
- Modify: `apps/mac/Sources/Magos/Window/AgentInspector.swift`
- Modify: `apps/mac/Sources/Magos/Window/MainView.swift`
- Modify: `apps/mac/Sources/Magos/Sessions/TaskList.swift` (`older` goes)
- Test: `apps/mac/Tests/MagosTests/TaskListTests.swift:52`, `WindowPlacesTests.swift`

**Interfaces:**
- Consumes: the four functions of Task 1.
- Produces: `Page.list`;
  `struct ListPage: View { let tasks: TaskList; let owners: [UUID: String] }`,
  where `owners` holds the name for each task of another agent;
  `AgentInspector` gets `let listed: Int`, the count of the page.

- [ ] **Step 1:** Change the tests. `aFinishedTaskStaysForTheDaysOfTheSetting`
  loses its line on `older`. New in `WindowPlacesTests`:

```swift
/// A task opened from the list page goes back to it, and a second click on
/// the tab goes to the chat.
@Test func backFromATaskOfTheListPageShowsTheList() {
  workspaces.replace([work])
  places.choose(.workspace(work.id))
  places.choose(.project(shop.id), in: work)
  places[path: shopMain.id] = [.list, .task(UUID())]
  places.back(for: shopMain.id)
  #expect(places[path: shopMain.id] == [.list])
  places.choose(shopMain, in: shop)
  #expect(places[path: shopMain.id] == [])
}
```

- [ ] **Step 2:** Run
  `swift test --package-path apps/mac --filter 'TaskList|WindowPlaces'`.
  Expected: it does not compile, as `Page.list` is missing.
- [ ] **Step 3:** `ListPage`: a `List` of `NavigationLink(value: Page.task(id))`,
  each with a row of the title and one line under it: the owner, `stateTitle`
  and `dateWords`, joined by " · ", with "Waiting for you" in `.tint`. A
  `safeAreaBar(edge: .top)` holds `SheetField("Filter by name", …)` and a
  segmented `Picker` of All and Closed. Their counts are of the whole page,
  `open.count + finished.count` and `finished.count`, not of the hits.
  `@State` holds the text and the filter, and a `@FocusState` puts the focus
  into the field when the page opens. The field has no `onSubmit`, so Enter
  does nothing. With no hit, the middle shows the first text that fits: with
  a text in the field "No task has “x” in its name.", with Closed "No closed
  tasks yet.", else "No tasks yet.".
- [ ] **Step 4:** `AgentInspector`: `Row` gets `list`; the selection reads
  `path.first`; after both sections comes the row "All tasks · N ›" while
  `listed > 0`, with the accessibility label "All tasks, N". `showsOlder`,
  its button and `older` go.
- [ ] **Step 5:** `MainView`: the sessions of the page are
  `sessions(listedBy:)`, at "Other" those of `.other`; the page gets
  `.id(key)`, so that each agent has its own text and filter; the `.id(key)`
  of the inspector goes.
- [ ] **Step 6:** Run `make check-mac`. Expected: it passes.
- [ ] **Step 7:** Commit `feat: list all tasks of an agent on one page and filter them by name`.

### Task 3: The documents

**Files:** `docs/pdr/0026-main-window.md`, `docs/pdr/0008-above-workspaces.md`,
`docs/ARCHITECTURE.md`, `apps/mac/AGENTS.md`, `apps/mac/README.md`.

- [ ] **Step 1:** PDR 0026, by `store.md` of `craft:product`: the panel ends
  with "All tasks · N ›"; the list page has the filters All and Closed and
  the filter by name in M1; the search by text is #180, Enter is #181, and the agent that brings up
  an abandoned task is #182;
  the page of a project's main agent finds the tasks of each agent of its
  project. One line in *Updates* with the old words, the options of the spec
  that were dropped in *Options considered*, and the new numbers in *Links*.
- [ ] **Step 2:** PDR 0008: the search by text and the question name #180
  and #181, with a line in *Updates*.
- [ ] **Step 3:** `docs/ARCHITECTURE.md`: `ListPage.swift` in the codemap,
  and the text on `TaskList.swift`.
- [ ] **Step 4:** `apps/mac/AGENTS.md:124` and `apps/mac/README.md:21`: the
  name of an Apple or GitHub skill in Claude Code. With the skills of one
  folder loaded it is plain, as `xctrace`; with those of two, it has the path
  of the folder from the start folder of the session, as `apps/mac:xctrace`,
  and in a worktree under `.claude/worktrees/` the whole path.
- [ ] **Step 5:** Commit `docs: describe the list page of an agent and the names of the Swift skills`.

### Task 4: The walk

- [ ] **Step 1:** In the scratchpad: a scratch core, `magos serve --data
  <dir>/core`, with two workspaces, three projects, a second agent of one
  project, and about 700 made-up tasks in every state, written into its log
  while it is stopped.
- [ ] **Step 2:** Run the debug build with `MAGOS_CORE_DATA=<dir>/core`, and
  walk: the row and its lit state on the page and under a task; the filter,
  Closed, and each text of no hit; a task and back with ‹ and ⌘[, with the
  text and the filter kept; another agent and back, with an empty field;
  Enter in the field, which does nothing; the
  owner in the rows of a workspace; "Other"; each line of *Review Focus*;
  Light and Dark; the labels of VoiceOver.
- [ ] **Step 3:** Fix what the walk finds, each fix with its reason in the
  commit.
- [ ] **Step 4:** Run `make check`. Expected: it passes.
