# The sheet of a new project, with the look of its main agent — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** "+" on the rail, File › New Project… and a button in an empty workspace open a sheet that makes a project with its name and the shape and colour of its main agent; the core keeps the look, and the window opens on the new project.

**Architecture:** Two optional fields on `AddProject` and on `Agent` (protocol v1, ADR 0008), two nullable columns on `agents`, checked as a workspace's colour and glyph are. The app keeps the open sheet in one value of `WorkspaceStore`, adds the project as it adds a workspace, and gives an agent its kept pair before the pair of its slot.

**Tech Stack:** Go (core, `go generate` for the protocol types), SQLite through modernc, SwiftUI on macOS 27, Swift Testing, RiveRuntime through `AgentFace`.

**Spec:** `docs/superpowers/specs/2026-12-08-new-project-sheet-design.md`

## Global Constraints

- The sheet's title: `New project in <the workspace's name>`; the field's label `Name`, placeholder `For example, Shop`; the row labels `Colour` and `Shape`; the line `The project starts with its main agent, named as the project.`; buttons `Cancel` and `Create`.
- The sheet: 440 wide, padding 20, `presentationCornerRadius(18)`, the field and the rows of `NewWorkspaceSheet`.
- The centre of an empty workspace: `Make a project with “+” when a direction needs its own repositories, agents and memory.` and the button `New project`; hidden with no link.
- The rail's "+": a plate of 40 in a row of 48, dashed border, `plus`; help `New Project · ⌘N`; hidden with no link.
- The menu: `New Project…`, ⌘N, after `New Workspace…`; dimmed with no link and at "Other".
- The core's refusals: `the color is longer than 32 characters`, `the detail is longer than 32 characters`.
- The keys are those of the built-in theme; the crown is never offered and never shown for a project's agent.
- Two agents of one workspace may wear one pair.

## Review Focus

1. A name of white space only, or of 101 characters: Create stays disabled, or the core's refusal shows under the field and nothing is appended (Task 2 test `aRefusedProjectKeepsItsReason`).
2. A switch of the workspace with ⌃⌘2 while the sheet is open: the project still goes to the workspace of the entry (Task 2 test `theProjectGoesToTheWorkspaceOfTheEntry`).
3. A second entry while a sheet is open, as ⇧⌘N over the project sheet: nothing changes (Task 2 test `aSecondSheetWaitsForTheFirst`).
4. No theme manifest: no look rows, and the add sends no keys (Task 2 test `anAddWithNoLookSendsNoKeys`).
5. Agent icons set to initials: the preview shows the initials of the name in the picked colour, and the shape row still shows flames (the walk).

---

### Task 1: The core keeps the look of a project's main agent

**Files:**
- Modify: `packages/protocol/schema.json:23` (`AddProject`), `:56` (`Agent`)
- Generated: `apps/magos/internal/protocol/protocol.go`, `packages/protocol/Sources/MagosProtocol/Protocol.swift` (by `go -C apps/magos generate ./...`)
- Modify: `packages/protocol/samples.jsonl:43` and `:49`
- Create: `apps/magos/internal/core/migrations/0005_agent_look.sql`
- Modify: `apps/magos/internal/core/workspaces.go:195` (`addProject`)
- Modify: `apps/magos/internal/core/store_workspaces.go:80` (`insertProject`), `apps/magos/internal/core/store_agents.go:42` (`readAgents`)
- Test: `apps/magos/internal/core/workspaces_test.go`, `apps/magos/internal/core/store_test.go`
- Modify: the Swift callers of `Agent(id:name:main:)` and `AddProject(id:workspace:name:)`, so that `make check-mac` builds: `apps/mac/Sources/Magos/Workspaces/WorkspaceStore.swift:60`, `:169`, `:198`, and the tests in `apps/mac/Tests/MagosTests/` (pass `color: nil, detail: nil`).

**Interfaces:**
- Produces: `AddProject{ID, Workspace, Name, Color *string, Detail *string}`, `Agent{ID, Name, Main, Color *string, Detail *string}` in Go; `AddProject(id:workspace:name:color:detail:)`, `Agent(id:name:main:color:detail:)` in Swift; `insertProject(id, workspace uuid.UUID, name string, color, detail *string) error`.

- [ ] **Step 1: Add the fields to the schema and generate.** `"color": "string?", "detail": "string?"` at the end of `AddProject` and of `Agent`. Run `go -C apps/magos generate ./...`. Update the Swift callers with `color: nil, detail: nil`. Add `"color":"teal","detail":"curl"` to the `addProject` of `samples.jsonl:43` and to the project agent of `:49`, after `"main":true`.

- [ ] **Step 2: Write the failing tests.**

`TestAgentLook` in `workspaces_test.go`, after `TestWorkspaceLook`:

```go
w := uuid.NewV7()
require.Equal(t, "done", show(c.do(protocol.AddWorkspace{ID: w, Name: "w"})))
a, b := uuid.NewV7(), uuid.NewV7()
require.Equal(t, "done", show(c.do(protocol.AddProject{ID: a, Workspace: w, Name: "p", Color: new("  teal "), Detail: new("curl")})))
require.Equal(t, "done", show(c.do(protocol.AddProject{ID: b, Workspace: w, Name: "p", Color: new("   "), Detail: new("  ")})))
d := uuid.NewV7()
require.Equal(t, "done", show(c.do(protocol.AddProject{ID: d, Workspace: w, Name: "p"})))
// welcome: Projects[0].Agents[0] has Color "teal", Detail "curl"; Projects[1] and [2] have both nil;
// the workspace's own Agent has both nil.
// refusals, each with Workspace: w and a new id:
//   Color: 33 × "я"  → "refused: the color is longer than 32 characters"
//   Detail: 33 × "я" → "refused: the detail is longer than 32 characters"
// and Detail: 32 × "я" → "done"
```

`TestVersionFourKeepsAgentsWithNoLook` in `store_test.go`, after `TestVersionThreeGetsMainAgents` and built as it: run `0001` to `0003`, insert a workspace and a project, run `0004_agents.sql`, `PRAGMA user_version = 4`; `openStore` then gives `ws[0].Agent` equal to `mainAgent(w, "old")` and the project's agents `[]protocol.Agent{*mainAgent(p, "proj")}`, both with no look (`same` marshals them).

- [ ] **Step 3: Run them to see them fail.** `go -C apps/magos test -count=1 -run 'TestAgentLook|TestVersionFour' ./internal/core` — FAIL: the look comes back nil, and the store has no `color` column.

- [ ] **Step 4: Write the migration and the core.** `0005_agent_look.sql`: a comment ("The look of an agent: a key of the theme for its colour and one for its detail. NULL in an old row and for the main agent of a workspace, which wears the crown in the workspace's colour.") and `ALTER TABLE agents ADD COLUMN color TEXT;` `ALTER TABLE agents ADD COLUMN detail TEXT;`. `addProject` checks `cleanLook(m.Color, "color")` and `cleanLook(m.Detail, "detail")` after the name, as `addWorkspace` does, and passes them to `insertProject`, which writes them on the main agent's row. `readAgents` selects `color, detail` and sets each pointer only when it is valid, as `workspaces()` reads a workspace's colour and glyph. Update the callers of `insertProject` in `store_test.go` with `nil, nil`.

- [ ] **Step 5: Run the core's tests.** `PATH=$HOME/go/bin:$PATH make check-magos` — PASS, `go generate` changes no file.

- [ ] **Step 6: Commit.** `feat(core): keep the colour and the detail of a project's main agent`

### Task 2: The app adds a project, and gives an agent its kept pair

**Files:**
- Modify: `apps/mac/Sources/Magos/Characters/ThemeManifest.swift`
- Modify: `apps/mac/Sources/Magos/Workspaces/WorkspaceStore.swift`
- Modify: `apps/mac/Sources/Magos/Window/WindowPlaces.swift:154` (`follow`)
- Test: `apps/mac/Tests/MagosTests/ThemeManifestTests.swift`, `WorkspaceStoreTests.swift`, `WindowPlacesTests.swift`

**Interfaces:**
- Consumes: the Swift types of Task 1.
- Produces:
  - `struct PairKeys: Hashable { let detail: String; let color: String }` in `ThemeManifest.swift`.
  - `ThemeManifest.keys(_ slot: Int) -> PairKeys?` (the slot walk, in keys); `pair(_ slot:)` becomes `keys(slot).flatMap(pair)`; `ThemeManifest.pair(_ keys: PairKeys) -> CharacterPair?`, internal; `ThemeManifest.shapes: [String]` (the details but the crown) and `colours: [Colour]` (the palette).
  - `Workspace.pair(of:)` as the spec says: crown for the main agent; else the kept pair when both keys are set, the detail is not the crown and the theme has both; else the slot's pair.
  - `Workspace.freeKeys(_ manifest: ThemeManifest) -> PairKeys?`: from slot n + 1, where n is the count of all agents of the projects, the first slot whose pair no agent of the workspace wears, over as many slots as there are pairs; with none, `keys(n + 1)`.
  - `enum Sheet: Identifiable, Equatable { case workspace; case project(UUID) }`, nested in `WorkspaceStore` (`WorkspaceStore.Sheet`), and `var sheet: Sheet?`, in place of `composing`; `func open(_ sheet: Sheet)` sets it only while it is nil.
  - `@discardableResult func addProject(name: String, look: PairKeys?, in workspace: UUID) -> UUID` in `WorkspaceStore`.
  - `selectRequest` holds a workspace id or a project id; `WindowPlaces.follow()` opens either.

- [ ] **Step 1: Write the failing tests.**

`ThemeManifestTests`: `keysWalkLikeThePairs` — for slots 0 to 60 of the built-in manifest, `keys(slot).flatMap(manifest.pair) == manifest.pair(slot)`; `shapesHoldNoCrown` — `manifest.shapes == ["one", "twin", "curl", "ember", "blaze"]`, `manifest.colours.count == 9`.

`WorkspaceStoreTests` (`let work = workspace("Work")`, `store.replace([work])` first):
- `addProjectSendsItsWorkspaceNameAndLook` — `addProject(name: "  Shop ", look: PairKeys(detail: "curl", color: "teal"), in: work.id)`, answer `.done`: the last sent is `.addProject(AddProject(id: id, workspace: work.id, name: "Shop", color: "teal", detail: "curl"))`; `store.workspaces[0].projects == [Project(id: id, name: "Shop", grants: [], agents: [Agent(id: id, name: "Shop", main: true, color: "teal", detail: "curl")])]`; `store.selectRequest == id`.
- `anAddWithNoLookSendsNoKeys` — `look: nil`: the sent `AddProject` has `color == nil`, `detail == nil`.
- `aProjectAnsweredAlreadyDoneAppendsOnce` — a `replace` with the project already in `work` before the answer `.alreadyDone`: one project, and `selectRequest == id`; with no `replace`, `.alreadyDone` appends it with its main agent in its look.
- `aRefusedProjectKeepsItsReason` — answer `.refused, reason: "the name is empty"`: `refusals[id] == "the name is empty"`, no project, `selectRequest == nil`.
- `aCancelKeepsTheProjectButNotTheOpen` — `cancelSelect(id)` before `.done`: the project is appended, `selectRequest == nil`.
- `theProjectGoesToTheWorkspaceOfTheEntry` — two workspaces; `open(.project(home.id))`; the add `in: home.id` appends to `home`, not to `work`.
- `aSecondSheetWaitsForTheFirst` — `open(.project(work.id))`, then `open(.workspace)`: `sheet == .project(work.id)`; after `sheet = nil`, `open(.workspace)` gives `.workspace`.
- `aKeptPairWinsOverTheSlot`, `aKeyTheThemeLacksGivesTheSlotPair` (`color: "beige"`), `aKeptCrownGivesTheSlotPair` (`detail: "crown"`), `theMainAgentStaysTheCrown` — with `CharacterTheme.manifest`, against `manifest.pair(PairKeys(...))` and `manifest.pair(slot)`.
- `theFreePairSkipsAWornPair` — one project whose main agent keeps `manifest.keys(2)`: n = 1, so the walk starts at slot 2, which that agent wears, and `freeKeys == manifest.keys(3)`.
- `withEveryPairWornTheFreePairIsTheNextSlot` — 45 projects whose agents keep the 45 pairs: `freeKeys == manifest.keys(46)`.

`WindowPlacesTests`: `theSelectOfAProjectAddOpensItsWorkspaceAndTile` — `workspaces.replace([home, work])`, `addProject(name: "Shop", look: nil, in: work.id)`, `.done`, `places.follow()`: `places.current == .workspace(work.id)`, `places.item(in: <work from the list>) == .project(id)`, `selectRequest == nil`.

- [ ] **Step 2: Run them to see them fail.** `swift test --package-path apps/mac --filter 'ThemeManifestTests|WorkspaceStoreTests|WindowPlacesTests'` — FAIL to compile: no `PairKeys`, `addProject`, `open`.

- [ ] **Step 3: Write the code** with the interfaces above. `addProject` and `add` share one private `finish(_:id:kind:append:)`: remove the id from `waiting`; on `.done` or `.alreadyDone` run `append` and set `selectRequest` when `selecting == id`; else keep `result.reason ?? "The core did not make the \(kind)."`; clear `selecting`; `addPersonalIfNone()`. The project's `append` appends to its workspace unless a project of the list has its id. Replace each `composing` (`NewWorkspaceSheet.swift`, `WorkspaceRail.swift:122`, `MagosApp.swift:50`, `MainView.swift:98`) with `sheet`/`open(.workspace)`; `MainView` uses `.sheet(item: $workspaces.sheet)` with a `switch`, the project case a placeholder `EmptyView()` until Task 3.

- [ ] **Step 4: Run the tests.** The same command — PASS.

- [ ] **Step 5: Commit.** `feat(mac): add a project with the look of its main agent, and open it`

### Task 3: The sheet and its three entries

**Files:**
- Create: `apps/mac/Sources/Magos/Workspaces/NewProjectSheet.swift`
- Modify: `apps/mac/Sources/Magos/Window/MainView.swift` (the sheet, the centre), `apps/mac/Sources/Magos/Window/AgentPane.swift`, `apps/mac/Sources/Magos/Workspaces/WorkspaceRail.swift:43`, `apps/mac/Sources/Magos/MagosApp.swift:43`

**Interfaces:**
- Consumes: `WorkspaceStore.sheet`, `open(_:)`, `addProject(name:look:in:)`, `refusals`; `ThemeManifest.colours`, `shapes`, `pair(_:)`; `Workspace.freeKeys(_:)`; `AgentFace(name:pair:state:size:flameOnly:)`.
- Produces: `NewProjectSheet(workspaces: WorkspaceStore, workspace: UUID)`; `AgentPane` gets `var newProject: (() -> Void)? = nil`.

- [ ] **Step 1: The sheet.** `NewProjectSheet`, built as `NewWorkspaceSheet` with the constraints above: `@State look: PairKeys?` set in `.onAppear` from `freeKeys` of `CharacterTheme.manifest`; the head a 40 plate (`RoundedRectangle(cornerRadius: 10, style: .continuous)`, `.quaternary`, or the agent's colour at 16 %/30 % in initials mode, as `RailTile.plate`) with `AgentFace(name: trimmed, pair:, state: .idle, size: 32)`; the Colour row of 22-pt circles in `WorkspaceLook.rgb(argb(hex))`; the Shape row of 34-pt squares, each `AgentFace(name: "", pair: manifest.pair(PairKeys(detail: shape, color: look.color)), state: .idle, size: 26, flameOnly: true)`, the picked one filled `.primary`; both rows hidden with no manifest; under the rows, the line of the constraints in `.callout` and `.secondary`, wrapping. It closes when the list's workspace holds the add's id.

- [ ] **Step 2: The entries.** `MainView`: the `.project(id)` case shows `NewProjectSheet(workspaces:, workspace: id)`; `centre` passes `newProject: { workspaces.open(.project(workspace.id)) }` to the main agent's `AgentPane` while `workspace.projects.isEmpty && store.linked`, and `AgentPane` draws the sentence and a bordered `Button("New project")` under its line. `WorkspaceRail.tiles`: the hairline and the scroll show when there is a project or a link; after the `ForEach`, while `store.linked`, a `NewProjectTile` (private, in the file): a dashed plate of 40 in a row of 82 × 48, `Image(systemName: "plus")`, `.help("New Project · ⌘N")`, `.accessibilityLabel("New project")`, its action `workspaces.open(.project(workspace.id))`. `WorkspaceCommands` gets `let appPlaces: WindowPlaces` (pass `delegate.places`; `places` is the focused value of the Go menu) and a `Button("New Project…")` after New Workspace…: `.keyboardShortcut("n")`, `.disabled(!store.linked || appPlaces.shownWorkspace == nil)`, opening `.project(id)` of the shown workspace and setting `store.wantsWindow = true`.

- [ ] **Step 3: Build and format.** `swift format --in-place --recursive apps/mac/Package.swift apps/mac/Sources apps/mac/Tests`, then `make check-mac` — PASS.

- [ ] **Step 4: Commit.** `feat(mac): make a project from "+" on the rail, the menu or an empty workspace`

### Task 4: The documents

**Files:**
- Modify: `docs/pdr/0017-constructor.md`, `docs/pdr/0023-agent-look.md`, `docs/pdr/0024-projects-and-agents.md`, `docs/pdr/0026-main-window.md`, `docs/adr/0007-themes.md`, `docs/adr/0009-where-the-core-keeps-workspaces-projects-and-grants.md`, `docs/ARCHITECTURE.md`, `docs/PRODUCT.md` (only if a title changes)

- [ ] **Step 1: Rewrite each decision in place**, with a line under `## Updates`: `- 2026-12-08 #112: Decision. Was: "<the old sentence>".`
  - PDR 0017, 0024, 0026: the sheet asks the name and the look of the main agent; the repositories come through the connectors (#37). The dropped choice, "its name and its repositories", goes to *Options considered* with the owner's reason.
  - PDR 0023: the person picks the pair of a project's main agent in its sheet, which starts on a free pair; two agents may wear one pair; a later pick stays #93's.
  - ADR 0009: the migration `0005_agent_look.sql`, the check of the two keys, the welcome, and in *Confirmation* `TestAgentLook` and `TestVersionFourKeepsAgentsWithNoLook`.
  - ADR 0007, *The slots*: a pair that the core keeps, as keys of the built-in theme, wins over the slot; a theme without the keys, or a kept crown, gives the slot's pair; "per theme" stays #93's.
  - `docs/ARCHITECTURE.md`: `Workspaces/` holds the sheets of a workspace and of a project; `ThemeManifest.swift` gives the pair of each slot and of a kept look.

- [ ] **Step 2: Check.** `PATH=$HOME/go/bin:$PATH make check` — PASS.

- [ ] **Step 3: Commit.** `docs: record the sheet of a new project and the kept look of an agent`
