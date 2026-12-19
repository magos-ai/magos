# Skills and plugins on the page of a main agent (#94, part 2) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The person adds a skill or a plugin from a git link to a workspace or a project, sees what is inside before the yes, updates it after its diff, and removes it, on the page of the main agent; the Servo takes the last release when no ref is named.

**Architecture:** Optional protocol fields carry the ref and the kind of an item, `ahead` of an inspection, and two link templates of a connector. The Servo picks the last release; the core stores ref and kind, refuses a clash of names, and sends an `inspect` with no Servo to the lowest id. The Mac app gets `CoreLink.inspect`, store methods beside the grants, a model of the checks, pure functions in files with no SwiftUI, and the views in a new folder `Library/`.

**Tech Stack:** Go (core, Servo), SQLite migrations, SwiftUI on macOS 27, Swift Testing, the protocol generator (`go -C apps/magos generate ./...`).

**Spec:** `docs/superpowers/specs/2026-12-18-extension-screens-design.md`. Each text of a screen is in its section *The app*; the plan does not repeat them.

## Global Constraints

- Before the first edit of a `.go` file, load `craft:go-conventions`. Before Swift, read *Agent skills* and *The layout of Swift code* in `apps/mac/AGENTS.md`.
- Each new protocol field is optional (ADR 0003): `refused.jsonl` gets no line.
- No Go or Swift code names a service (I-10). A Go test that names one goes in `apps/magos/internal/core/connectors_test.go`.
- New Swift code of this feature goes in `apps/mac/Sources/Magos/Library/`, one main type a file. The pure functions go in files with no `import SwiftUI`.
- The look and each text are the spec's *The app*, on the canvas https://claude.ai/artifact/8gdZMsRXL4xNgzigRdd7xT. Hook events show as the harness names them.
- Commands always show; a control that cannot be pressed is hidden, but the default button of a sheet stays, disabled. A press never changes a width: a spinner goes in a reserved slot. A ⋯ menu is a pull-down with no help tag.
- Go checks: `PATH=$HOME/go/bin:$PATH make check-magos`. Swift checks: `make check-mac`; one test: `swift test --package-path apps/mac --filter <name>`.
- Commits: `type: one sentence`, at most 5 bullets, no `Co-Authored-By:`.

## Review Focus

- A source with no version tag and a detached `HEAD`: the answer has no `ref`, the row says "commit 3f9c2e1" with no " of …", and nothing breaks (Task 3, Task 7).
- A tag with `/`, `#` or `%` in its name: its link escapes each part (Task 7).
- A diff with a binary file, or one cut at 4 MiB in the middle of a line: the counts and the lines come out, with no crash (Task 8).
- The page opened twice while its checks run: an item that a check holds gets no second `inspect` (Task 10).
- A version tag past `Int`, as `v99999999999999999999.0`: the order still holds, in Go and in Swift (Task 3, Task 7).

---

### Task 1: Move the lookups of sessions and the agents of a workspace out of `WorkspaceStore.swift`

**Files:**
- Create: `apps/mac/Sources/Magos/Workspaces/SessionPlaces.swift`: `extension WorkspaceStore` with `place(of:)` through `newestFirst(_:)` (`WorkspaceStore.swift:283-341`)
- Create: `apps/mac/Sources/Magos/Workspaces/WorkspaceAgents.swift`: the `extension Workspace` and `extension Project` (`WorkspaceStore.swift:344-406`)
- Modify: `apps/mac/Sources/Magos/Workspaces/WorkspaceStore.swift`

- [ ] **Step 1: Move the code**, with no change but `private` that must become `fileprivate` or internal to compile, and the comment of the store's type, which no longer names the lookups.
- [ ] **Step 2: Check.** Run: `make check-mac` and `git diff -M --color-moved=dimmed-zebra --stat HEAD`. Expected: the check passes and no test changes.
- [ ] **Step 3: Commit** `refactor: move the lookups of sessions and the agents of a workspace out of the workspace store`.

### Task 2: The new fields of the protocol

**Files:**
- Modify: `packages/protocol/schema.json:59-64`
- Generated: the Go and Swift types that `go -C apps/magos generate ./...` writes
- Modify: `packages/protocol/samples.jsonl`
- Modify: each Swift and Go caller of a generated initializer that the build names

**Interfaces:**
- Produces: `Extension.ref`, `Extension.kind`, `AddExtension.ref`, `AddExtension.kind` (`string?`); `Inspected.ref` (`string?`), `Inspected.ahead` (`bool?`); `Connector.webCommit`, `Connector.webTag` (`string?`). In Swift each is an optional property and a new parameter of the generated `init`.

- [ ] **Step 1: Add the fields to `schema.json`** with the types above, each optional.
- [ ] **Step 2: Generate.** Run: `go -C apps/magos generate ./...`. Expected: the Go and Swift files of the protocol change, and nothing else.
- [ ] **Step 3: Add the samples:** one `inspected` with `"ref":"refs/tags/v2.15.0","ahead":true`, one `addExtension` with `"ref":"refs/tags/v2.14.0","kind":"plugin"`, and in the sample welcome one extension with `ref` and `kind` and the connector with `"webCommit":"https://example.com/{path}/commit/{commit}","webTag":"https://example.com/{path}/tag/{tag}"`.
- [ ] **Step 4: Fix the callers** that the build names, passing `nil` for each new parameter.
- [ ] **Step 5: Check.** Run: `PATH=$HOME/go/bin:$PATH make check-magos` and `make check-mac`. Expected: both pass.
- [ ] **Step 6: Commit** `feat: carry the ref and kind of an item, the ahead of an inspection and the version links of a connector`.

### Task 3: The Servo takes the last release

**Files:**
- Create: `apps/magos/internal/servo/release.go`, `apps/magos/internal/servo/release_test.go`
- Modify: `apps/magos/internal/servo/inspect.go:45-110`
- Test: `apps/magos/internal/servo/inspect_test.go`

**Interfaces:**
- Consumes: `Inspected.Ref`, `Inspected.Ahead` (Task 2); `commitIn` (`extensions.go:227`), `mirror` (`extensions.go:169`).
- Produces:
  - `func versionOf(tag string) ([]string, bool)`: the numbers of `v?N(.N)*`, as text; false for anything else, as `v1.9.0-rc1`, `nightly` or a number with a leading zero, as `v01.2`.
  - `func versionLess(a, b []string) bool`: by each number, a shorter text first, then by text; more numbers win when the rest are equal.
  - `func (s *servo) lastRelease(ctx context.Context, mirror, path string) (string, error)`: the tags of `git for-each-ref --format=%(refname:strip=2) refs/tags`, the version ones from the greatest down, and the first whose commit holds `path` (`git cat-file -e <tag>:<path>`; the first for `""`), or `""`.
  - `func (s *servo) refName(ctx context.Context, mirror, ref string) (*string, error)`: `rev-parse --verify --symbolic-full-name --end-of-options <ref>`, kept only with `refs/heads/` or `refs/tags/` first.

- [ ] **Step 1: Write the failing tests of the order** in `release_test.go`:

```go
func TestVersionOrder(t *testing.T) {
	tags := []string{"v1.2.0", "1.10.0", "v1.9.0", "v1.9.0-rc1", "nightly", "v1.10", "v99999999999999999999.0"}
	var got []string
	for _, tag := range tags {
		if _, ok := versionOf(tag); ok {
			got = append(got, tag)
		}
	}
	slices.SortFunc(got, func(a, b string) int { /* by versionLess of versionOf */ })
	assert.Equal(t, []string{"v1.2.0", "v1.9.0", "v1.10", "1.10.0", "v99999999999999999999.0"}, got)
}
```

- [ ] **Step 2: Write the failing tests of the inspection** in `inspect_test.go`, with `gitRepo`, `repo.tag` and `inspectOn`:
  - `TestInspectTakesTheLastRelease`: tags `v1.2.0`, `v1.10.0` (annotated: `tag -a -m x`), `v1.9.0` and `nightly` on four commits, and one more commit with no tag. `inspectOn(t, repo, protocol.Inspect{})` gives the commit of `v1.10.0` and `Ref` `refs/tags/v1.10.0`.
  - `TestInspectWithNoReleaseTakesTheDefaultBranch`: no tag; the head commit and `Ref` `refs/heads/main`.
  - `TestInspectSkipsAReleaseWithoutTheFolder`: `v1.0.0` on a commit with no `skills/pdf`; the next commit adds `skills/pdf/SKILL.md`. With `Path` `skills/pdf`: the head commit and `Ref` `refs/heads/main`.
  - `TestInspectNamesItsRef`: a named tag gives `refs/tags/<tag>`; a named branch `refs/heads/next`; a commit id `nil`; `refs/pull/1/head` (made with `update-ref` in the source) `nil`.
  - `TestInspectOfADetachedHead`: the source checks out `--detach` and has no tag; `Ref` is `nil` and `Commit` is its head.
  - `TestInspectAhead`: commits `a` then `b`. `{Ref: b, From: a}` gives `Ahead` true; `{Ref: a, From: b}` false; `{Ref: a, From: a}` false.
  - `TestInspectOfAPinnedCommitNeedsNoFetch`: inspect once, then move the source folder away; `{Ref: <commit>}` still answers with no `Error`.
- [ ] **Step 3: Run them to see them fail.** Run: `go -C apps/magos test -count=1 -run 'TestVersionOrder|TestInspect' ./internal/servo`. Expected: FAIL.
- [ ] **Step 4: Implement** `release.go`, then in `inspection`: with no `m.Ref`, `lastRelease` gives the ref (`refs/tags/<tag>`), else `HEAD`; a `m.Ref` that matches `commitPattern` takes its mirror through `commitIn`, with no fetch; `got.Ref` from `refName` of what was resolved; with `m.From`, `got.Ahead` is true when `git rev-list --count <commit>..<from>` prints `0` and the two differ.
- [ ] **Step 5: Run the tests.** Expected: PASS, and `TestInspectFollowsTheDefaultBranch` still passes.
- [ ] **Step 6: Commit** `feat: take the last release of a link when an inspection names no ref`.

### Task 4: The core keeps the ref and the kind, and refuses two items of one name

**Files:**
- Create: `apps/magos/internal/core/migrations/0007_extension_ref_kind.sql`
- Modify: `apps/magos/internal/core/store_extensions.go`, `apps/magos/internal/core/extensions.go:89-130`
- Test: `apps/magos/internal/core/extensions_test.go`

**Interfaces:**
- Consumes: `AddExtension.Ref`, `AddExtension.Kind`, `Extension.Ref`, `Extension.Kind` (Task 2); `checkRef` (`inspect.go:14`), `cleanLook` (`workspaces.go:92`).
- Produces:
  - columns `ref` and `kind`, `TEXT NOT NULL DEFAULT ''`;
  - `scanExtension` reads `id, source, path, sha, name, ref, kind`, then the extra columns;
  - `func (s *store) clash(workspace, project *uuid.UUID, kind, name, source, path string) (place, other string, err error)`: the name of the place and the source of a live item of that place with the same kind and name and another source or path; `""` for none, or for `kind == ""`.
  - `func sourceLine(source string) string`: the source with no scheme, no user and no `.git`, in the form of the source line of the app (Task 7).

- [ ] **Step 1: Write the failing tests:**
  - `TestExtensionRefAndKind`: an add with `Ref` `refs/tags/v2.14.0` and `Kind` `plugin` comes back in the welcome with both; an update of the same source and path with `refs/tags/v2.15.0` replaces it, with the new ref; an add with neither comes back with `Ref` and `Kind` nil, not `""`.
  - `TestExtensionRefAndKindChecks`: `Ref` `main` is refused with "the ref is not the full name of a branch or a tag"; `refs/pull/1/head` the same; a `Kind` of 33 characters is refused by the reason of `cleanLook`.
  - `TestExtensionNameClash`: in workspace `Work`, a plugin `craft` from `https://h.example/a/craft.git`, then a plugin `craft` from `git@h.example:b/craft.git` is refused with "Work has a plugin named craft from h.example/a/craft: remove it first."; a skill `craft` is not refused; an add of the first source and path again replaces it; an item of no kind takes no part.
  - In `TestForwardOfCarriesExtensions`: the forwarded `Start` carries the `Ref` and `Kind` of each item.
  - `TestPlaceExtensionsByKindAndName`: the project has a plugin `craft` from a fork, its workspace a plugin `craft` from the first source and an item `craft` of no kind from a third; `placeExtensions` gives the project's plugin and the item of no kind. With `placeItems`, the twin of the same source and path is still left out.
- [ ] **Step 2: Run them to see them fail.** Run: `go -C apps/magos test -count=1 -run 'TestExtension|TestPlaceExtensions' ./internal/core`. Expected: FAIL.
- [ ] **Step 3: Implement:** the migration; `putExtension` writes `ref` and `kind`; the two queries read them; `addExtension` checks `ref` (`checkRef`, then the prefix) and `kind` (`cleanLook(m.Kind, "kind")`), then `clash`, whose source shows with no scheme and no `.git`; `placeExtensions` also drops an item whose kind, when not `""`, and name an earlier one has.
- [ ] **Step 4: Run the tests.** Expected: PASS, with the tests of part 1.
- [ ] **Step 5: Commit** `feat: keep the ref and kind of an item, and refuse two items of one name in a place`.

### Task 5: An inspection with no Servo goes to the lowest id, and a connector gives version links

**Files:**
- Modify: `apps/magos/internal/core/inspect.go:30-60`, `apps/magos/internal/core/fetch.go:76-78`, `apps/magos/internal/core/connectors.go:32-109`, `apps/magos/internal/core/connectors.json`
- Test: `apps/magos/internal/core/inspect_test.go`, `apps/magos/internal/core/connectors_test.go`

**Interfaces:**
- Consumes: `Connector.WebCommit`, `Connector.WebTag` (Task 2).
- Produces: `func (c *core) firstServo() (uuid.UUID, bool)`, the lowest id, used by a fetch and by an `inspect` with no `servo`; `connectorEntry.WebCommit`, `WebTag` (`json:"webCommit"`, `json:"webTag"`), passed into the welcome.

- [ ] **Step 1: Write the failing tests:**
  - `TestInspectGoesToTheLowestServo`: two Servos connected; an `inspect` with no `servo` reaches the one of the lower id, and no "more than one Servo" refusal comes.
  - In `TestConnectorsFile`: the entry `github` has `WebCommit` `https://github.com/{path}/commit/{commit}` and `WebTag` `https://github.com/{path}/releases/tag/{tag}`.
  - In `TestLoadConnectorsRefuses`: a `webCommit` with no `{commit}`, a `webTag` with no `{tag}`, and an `http://` one are each refused.
- [ ] **Step 2: Run them to see them fail.** Run: `go -C apps/magos test -count=1 -run 'TestInspect|TestConnectors|TestLoadConnectors' ./internal/core`. Expected: FAIL.
- [ ] **Step 3: Implement** `firstServo`, its use in `startFetch` and in `startInspect` when `m.Servo` is nil (a named Servo still goes through `pick`); the two fields, their checks in `validate()`, and the two addresses in `connectors.json`.
- [ ] **Step 4: Run the tests.** Expected: PASS.
- [ ] **Step 5: Commit** `feat: send an inspection to the lowest Servo, and give the version links of a connector`.

### Task 6: `CoreLink.inspect`

**Files:**
- Modify: `apps/mac/Sources/Magos/Helper/CoreLink.swift:55-60`, `:153-200`
- Test: `apps/mac/Tests/MagosTests/CoreLinkTests.swift`

**Interfaces:**
- Produces:
  - `struct InspectAnswers` beside `FetchParts`: `mutating func start(_ id: UUID)`, `mutating func add(_ answer: Inspected)` (kept only for a started id), `mutating func restart()` (drops each answer, keeps the ids), `mutating func take(_ id: UUID) -> Inspected?`.
  - `func inspect(_ inspect: Inspect) async -> (CommandResult, Inspected?)` on `CoreLink`, as `fetch`; `take` adds each `.inspected`, and a welcome calls `restart()`.

- [ ] **Step 1: Write the failing tests:** `anInspectAnswerWaitsForItsResult` (start, add, take gives it; take again gives nil); `anAnswerOfAnotherIdIsDropped`; `aReconnectDropsAnAnswer` (start, add, restart, take gives nil).
- [ ] **Step 2: Run them.** Run: `swift test --package-path apps/mac --filter CoreLinkTests`. Expected: FAIL.
- [ ] **Step 3: Implement** `InspectAnswers` and `CoreLink.inspect`.
- [ ] **Step 4: Run them.** Expected: PASS.
- [ ] **Step 5: Commit** `feat: let the app send an inspection and take its answer`.

### Task 7: The source, the version and its links

**Files:**
- Create: `apps/mac/Sources/Magos/Library/GitSource.swift`, `apps/mac/Sources/Magos/Library/Versions.swift`
- Modify: `apps/mac/Sources/Magos/Workspaces/ResourceList.swift:50-65`
- Test: `apps/mac/Tests/MagosTests/GitSourceTests.swift`, `apps/mac/Tests/MagosTests/VersionsTests.swift`, `apps/mac/Tests/MagosTests/ResourceListTests.swift`

**Interfaces:**
- Consumes: `Extension.ref`, `Inspected.ref`, `Inspected.ahead`, `Connector.webCommit`, `Connector.webTag` (Task 2).
- Produces:
  - `struct GitSource: Equatable { let host: String; let path: String; let isWeb: Bool; init?(_ source: String); func line(folder: String?) -> String }`. `isWeb` is true for `https`. `line` is the source with no scheme, no user and no `.git`, `host/path` or, for the scp form, `host:path`, then " › " and the folder.
  - In `ResourceList.swift`: `func page(_ template: String?, path: String, _ values: [String: String] = [:]) -> URL?` on `Connector`, which `page(of:)` calls with `web`; each value escaped as each part of the path.
  - `func connector(of source: GitSource, in connectors: [Connector]) -> Connector?`: the connector whose `page(of: source.path)?.host()` is `source.host`.
  - `func versionNumbers(_ ref: String?) -> [String]?`: the numbers of a `refs/tags/` ref by the rule of Task 3, else nil; `func versionLess(_ a: [String], _ b: [String]) -> Bool`, the order of Task 3.
  - `func versionText(kind: String?, ref: String?, commit: String, checked: String?) -> String`: "Plugin · v2.14.0", "Skill · commit 3f9c2e1", "… of main", "…, no release" when `checked`, the `ref` of the answer of a check, names a branch too. No kind reads as a plugin, as its icon.
  - `func isNewer(_ answer: Inspected, than item: Extension) -> Bool`: when both refs are version tags, by `versionLess`; else `answer.ahead == true`.
  - `func offersUpdate(_ item: Extension, _ answer: Inspected) -> Bool`: no `error`, another commit, `isNewer`, and a `diff` that is not empty.
  - `func updateLabel(_ answer: Inspected) -> String`: "Update to v2.15.0…", or "Update to 9e1f3b2…".
  - `func twin(source: String, path: String?, kind: String?, name: String?, in items: [Extension]) -> Extension?`: the item with the same source and path, or, when `kind` is not nil, the same kind and name; the rule of the dispatch of Task 4, for the note of a project's page and the line of an add.

- [ ] **Step 1: Write the failing tests:**

```swift
@Test func theLineOfEachFormOfASource() {
  #expect(GitSource("https://github.com/kalinichenko88/craft-skills.git")?.line(folder: nil) == "github.com/kalinichenko88/craft-skills")
  #expect(GitSource("ssh://git@host.example:2222/acme/agent-skills.git")?.line(folder: "skills/pdf") == "host.example/acme/agent-skills › skills/pdf")
  #expect(GitSource("git@gitlab.com:globex/lint-plugin.git")?.line(folder: nil) == "gitlab.com:globex/lint-plugin")
  #expect(GitSource("git@gitlab.com:globex/lint-plugin.git")?.isWeb == false)
  #expect(GitSource("file:///tmp/x") == nil)
}

@Test func aTagLinkEscapesEachPart() {
  let c = Connector(/* web: "https://h.example/{path}", webTag: "https://h.example/{path}/releases/tag/{tag}", webCommit: "https://h.example/{path}/commit/{commit}" */)
  #expect(c.page(c.webTag, path: "acme/x", ["tag": "release/v1#2"])?.absoluteString == "https://h.example/acme/x/releases/tag/release/v1%232")
  #expect(c.page(c.webCommit, path: "acme/x", ["commit": sha])?.absoluteString == "https://h.example/acme/x/commit/" + sha)
  #expect(connector(of: GitSource("https://h.example/acme/x.git")!, in: [c]) == c)
  #expect(connector(of: GitSource("git@h.example:acme/x.git")!, in: [c]) == c)
  #expect(connector(of: GitSource("ssh://git@h.example/acme/x.git")!, in: [c]) == c)
  #expect(connector(of: GitSource("https://other.example/acme/x")!, in: [c]) == nil)
}

@Test func theVersionText() {
  #expect(versionText(kind: "plugin", ref: "refs/tags/v2.14.0", commit: sha, checked: nil) == "Plugin · v2.14.0")
  #expect(versionText(kind: "skill", ref: "refs/heads/main", commit: sha, checked: nil) == "Skill · commit 3f9c2e1 of main")
  #expect(versionText(kind: "skill", ref: "refs/heads/main", commit: sha, checked: "refs/heads/main") == "Skill · commit 3f9c2e1 of main, no release")
  #expect(versionText(kind: nil, ref: nil, commit: sha, checked: nil) == "Plugin · commit 3f9c2e1")
}

@Test func anUpdateIsOfferedOnlyForANewerChange() {
  // item refs/tags/v1.2.1, answer refs/tags/v1.9.0, ahead false, a diff: offered (release branches)
  // item refs/heads/main, answer refs/heads/main, ahead true, diff "": not offered
  // ahead nil (an older Servo): not offered; the same commit: not offered; an error: not offered
  // refs/tags/v99999999999999999999.0 is newer than refs/tags/v9.0
}

@Test func aTwinBySourceOrByKindAndName() {
  // the same source and path: found; another source, the same kind and name: found
  // another kind, the same name: none; kind nil: only by source and path
}
```

  `sha` is `3f9c2e1` followed by 33 more hex digits.
- [ ] **Step 2: Run them.** Run: `swift test --package-path apps/mac --filter 'GitSourceTests|VersionsTests|ResourceListTests'`. Expected: FAIL.
- [ ] **Step 3: Implement** the two files and the change of `page`. `GitSource` parses `https://` and `ssh://` with `URL`, and the scp form `user@host:path`.
- [ ] **Step 4: Run them.** Expected: PASS, with the tests of `page(of:)`.
- [ ] **Step 5: Commit** `feat: show the source and the version of an item, with links to its pages`.

### Task 8: The diff and what runs

**Files:**
- Create: `apps/mac/Sources/Magos/Library/DiffSummary.swift`, `apps/mac/Sources/Magos/Library/Runs.swift`
- Test: `apps/mac/Tests/MagosTests/DiffSummaryTests.swift`, `apps/mac/Tests/MagosTests/RunsTests.swift`

**Interfaces:**
- Produces:
  - `struct DiffSummary { let files: [String]; let added: Int; let removed: Int; let lines: [DiffLine]; init(_ diff: String) }`, with `struct DiffLine { enum Kind { case file, hunk, context, added, removed }; let kind: Kind; let text: String }`. A file is the `b/` path of `diff --git a/… b/…`; `+++` and `---` count for nothing.
  - `func summaryText(_ d: DiffSummary) -> String`: "4 files · 7 lines added · 2 removed", with "1 file" and "1 line" in the singular.
  - `func runsSummary(_ answer: Inspected) -> [String]`: "6 hooks: SessionStart, SubagentStart, PreToolUse, UserPromptSubmit.", each event once in the order of the first hook; "1 MCP server: github."; "1 language server: gopls."; "81 files can run as programs.", "1 file can run as a program.". Empty for nothing that runs.
  - `func runChanges(old: Inspected, new: Inspected, changed: [String]) -> [String]`: "Hook SessionStart, new: <run>", "Hook SessionStart, gone: <run>"; "MCP server github, new: <run>", "…, gone: <run>", "…, changed: <run>"; the same with "Language server"; "hooks/rules.sh can run, and changed." for each changed file that `new.files` marks executable.

- [ ] **Step 1: Write the failing tests:** the counts of the canvas's diff (4 files, 7 added, 2 removed); a diff with `Binary files a/x and b/x differ`, which counts the file and no line; a diff cut in the middle of a line; `runsSummary` of six hooks of four events, of one hook, and of nothing; `runChanges` of a new hook, a gone hook, a server whose `run` changed, and a changed executable file.
- [ ] **Step 2: Run them.** Run: `swift test --package-path apps/mac --filter 'DiffSummaryTests|RunsTests'`. Expected: FAIL.
- [ ] **Step 3: Implement** the two files.
- [ ] **Step 4: Run them.** Expected: PASS.
- [ ] **Step 5: Commit** `feat: count a diff and tell what runs in a skill or a plugin`.

### Task 9: The store adds, updates and removes an item

**Files:**
- Modify: `apps/mac/Sources/Magos/Workspaces/WorkspaceStore.swift` (beside `addGrant`, `removeGrant`, `grants(of:)` and `change(grantsOf:)`)
- Test: `apps/mac/Tests/MagosTests/WorkspaceStoreTests.swift`

**Interfaces:**
- Consumes: `AddExtension.ref`, `.kind` (Task 2).
- Produces:
  - `func extensions(of owner: GrantOwner) -> [Extension]`, by name.
  - `@discardableResult func addExtension(to owner: GrantOwner, source: String, path: String?, answer: Inspected) -> UUID`: an `AddExtension` with `answer.commit`, `.ref`, `.kind` and `.name`; at `done` or `alreadyDone` the item takes the place of the one of the same source and path, or joins; a refusal goes to `refusals[id]`; `waiting` holds the id until the result.
  - `func removeExtension(_ item: UUID, from owner: GrantOwner)`, as `removeGrant`, with `removing` and `refusals[item]`.

- [ ] **Step 1: Write the failing tests** with `FakeCore`: `anItemJoinsItsOwnerAtItsResult` (the sent `AddExtension` has the workspace, the source, the path and the four fields of the answer); `anUpdateTakesThePlaceOfItsSourceAndFolder`; `aRefusedItemKeepsItsReason`; `aRemovedItemLeavesAtItsResult`; `itemsComeByName`.
- [ ] **Step 2: Run them.** Run: `swift test --package-path apps/mac --filter WorkspaceStoreTests`. Expected: FAIL.
- [ ] **Step 3: Implement** the three methods and `change(extensionsOf:)`.
- [ ] **Step 4: Run them.** Expected: PASS.
- [ ] **Step 5: Commit** `feat: add, update and remove a skill or a plugin in the store`.

### Task 10: The model of the checks

**Files:**
- Create: `apps/mac/Sources/Magos/Library/LibraryChecks.swift`
- Modify: `apps/mac/Sources/Magos/AppDelegate.swift`, `apps/mac/Sources/Magos/MagosApp.swift`, `apps/mac/Sources/Magos/Window/MainView.swift` (pass it on)
- Test: `apps/mac/Tests/MagosTests/LibraryChecksTests.swift`

**Interfaces:**
- Consumes: `CoreLink.inspect` (Task 6).
- Produces:

```swift
@MainActor @Observable
final class LibraryChecks {
  init(inspect: @escaping @MainActor (Inspect) async -> (CommandResult, Inspected?))
  /// The last answer of the check of each item, by its id, while the app runs.
  private(set) var answers: [UUID: Inspected]
  private(set) var checking: Set<UUID>
  /// The error of the last check of an item that failed.
  private(set) var failures: [UUID: String]
  /// Sends one inspect with `from`, no ref and no Servo for each item that no check holds:
  /// a check that still runs from the last open gives its answer to this one (a call of the plan).
  func check(_ items: [Extension])
  /// One inspect; a refusal or an unavailable result comes back as an answer with its reason in `error`.
  func read(source: String, path: String?, ref: String?, from: String?) async -> Inspected
}
```

  A success clears the item's failure. `AppDelegate` holds it as `lazy var checks`, with `inspect` through `link`; `MagosApp` passes it to `MainView`, which puts it in the environment (`.environment(checks)`), so each sheet reads it.

- [ ] **Step 1: Write the failing tests:** `aCheckSendsFromAndNoRef`; `aCheckKeepsItsAnswer`; `aFailedCheckKeepsTheLastAnswerAndItsError`; `aSecondCheckOfAnItemThatRunsSendsNothing`; `aRefusedReadGivesItsReasonAsTheError`.
- [ ] **Step 2: Run them.** Run: `swift test --package-path apps/mac --filter LibraryChecksTests`. Expected: FAIL.
- [ ] **Step 3: Implement** it and pass it from `AppDelegate` to `MainView`.
- [ ] **Step 4: Run them.** Expected: PASS.
- [ ] **Step 5: Commit** `feat: look for a new version of each item and keep the answer while the app runs`.

### Task 11: The block of the contents, and Show Contents

**Files:**
- Create: `apps/mac/Sources/Magos/Library/ContentsBlock.swift`, `apps/mac/Sources/Magos/Library/ContentsSheet.swift`
- Modify: `WorkspaceStore.Sheet` (case `.contents(GrantOwner, UUID)`), `apps/mac/Sources/Magos/Window/MainView.swift:98-108`

**Interfaces:**
- Consumes: Tasks 7, 8 and 10.
- Produces: `struct ContentsBlock: View { let answer: Inspected; let source: String; let folder: String?; let connectors: [Connector] }`, which the sheets of an update and of an add also show.

- [ ] **Step 1: Build `ContentsBlock`** by *The block of the contents* of the spec: the head with the links of Task 7, "Runs on your Mac, in each session" on the orange tint from `runsSummary`, the groups with their counts and only when they have entries, "Show all N" / "Show fewer" past four skills, "Show the files" / "Hide" with the first 8 rows and "and N more", the note of `filesCut`, and the line of `other`.
- [ ] **Step 2: Build `ContentsSheet`** on `.contents`: `checks.read` with `ref` the pinned commit, "Reading craft…" with a spinner, then "craft in Work" with the block and Done; an error of the answer in red in place of the block.
- [ ] **Step 3: Check.** Run: `make check-mac`. Expected: PASS.
- [ ] **Step 4: Commit** `feat: show what is inside a skill or a plugin`.

### Task 12: The sheet of an update

**Files:**
- Create: `apps/mac/Sources/Magos/Library/UpdateView.swift`, `apps/mac/Sources/Magos/Library/DiffView.swift`
- Modify: `WorkspaceStore.Sheet` (case `.update(GrantOwner, UUID)`), `MainView.swift:98-108`

**Interfaces:**
- Consumes: `DiffSummary`, `runChanges`, `summaryText` (Task 8); `isNewer` (Task 7); `addExtension` (Task 9); `LibraryChecks.answers`, `.read` (Task 10); `ContentsBlock` (Task 11).
- Produces: `struct UpdateView: View { let item: Extension; let answer: Inspected; let owner: GrantOwner; let named: Bool }`, used by the sheet `.update`, with the answer of the check, and by the sheet of an add (Task 13); `named` is true when the person named a ref.

- [ ] **Step 1: Build `UpdateView`** by *Update* of the spec: the title, the line from and to with the links of Task 7, the segmented Changes and Contents, "Changes in what runs" from `runChanges` after `checks.read` of the pinned commit, with "Comparing what runs…" and its failure, `summaryText`, `DiffView`, the note of `diffCut`, and Cancel and Update. Update sends `addExtension` and the sheet closes when the store holds its id; a refusal shows in red over the buttons. When `isNewer` is false and `named` is false: "This is not newer than the version in Work.", or "Work has craft at this version." for the same commit, and Update disabled. A cut diff, a cut list of files or a failed comparison of what runs leaves Update on.
- [ ] **Step 2: Build `DiffView`** from `DiffSummary.lines`: a file in bold on grey, a hunk head, the added lines on green, the removed on red, monospaced, as text that can be selected.
- [ ] **Step 3: Check.** Run: `make check-mac`. Expected: PASS.
- [ ] **Step 4: Commit** `feat: show the diff of a new version before an update`.

### Task 13: The sheet of an add

**Files:**
- Create: `apps/mac/Sources/Magos/Library/AddSheet.swift`
- Modify: `WorkspaceStore.Sheet` (case `.add(GrantOwner)`), `MainView.swift:98-108`

**Interfaces:**
- Consumes: Tasks 7 to 12; `store.online` (`SessionStore.swift:21`).

- [ ] **Step 1: Build the first step** by *Add* of the spec: 460 wide, the three fields with their placeholders, the help text, Cancel and Read, Read the default and disabled while the link is empty, Return reads. Read calls `checks.read`, with `from` the commit of the item of the place with the same source and folder, when there is one; while it waits, the fields are disabled and "Reading the link on your Mac…" stands with a spinner in a reserved slot; the error stays under the link in red. With no Servo online, Read shows the text of the offline state in that place and sends nothing.
- [ ] **Step 2: Build the second step**, 620 wide: with `from`, `UpdateView` with `named` true when the ref field is not empty; else "Add superpowers to Work?", on a project's page the line of the workspace's `twin`, `ContentsBlock`, "‹ Change the Link", Cancel and "Add to Work". "Add to Work" calls `addExtension`; the sheet closes when the store holds the item, and a refusal shows in red over the buttons.
- [ ] **Step 3: Check.** Run: `make check-mac`. Expected: PASS.
- [ ] **Step 4: Commit** `feat: read a link and show what is inside before it is added`.

### Task 14: The group on the page of a main agent

**Files:**
- Create: `apps/mac/Sources/Magos/Library/LibrarySections.swift`
- Modify: `apps/mac/Sources/Magos/Window/AgentSettingsPage.swift` (the group after *Connected*; `Empty`, `:200`, no longer private), `MainView.swift:154-156` (pass `store.online`)

**Interfaces:**
- Consumes: Tasks 7 to 13; `twin` (Task 7) for the note.
- Produces: `struct LibrarySections: View` with the `Section`s of the page.

- [ ] **Step 1: Build the rows** by *The group* of the spec: the icon by `kind`, the name, `versionText` with the tag and the commit as links, the source line, the spinner of a check in a reserved slot, `updateLabel` when `offersUpdate`, and the ⋯ pull-down with no help tag (Show Contents…, Update to…, Open the Link for `isWeb`, a divider, Remove… in red). Remove… asks the question of the spec; the ⋯ slot shows a spinner while `removing` holds the item; a refusal shows in red under the row.
- [ ] **Step 2: Build the groups** of a workspace and of a project: the footers with Add…, "Change in Work ›", the note "· Shop has its own craft, above" when `twin` finds the row in the project's own items, the empty texts, the line of each failed check, and the line with no Servo online, which hides each update button.
- [ ] **Step 3: Start the checks:** at each appear of the page, `checks.check(workspaces.extensions(of: owner))` when a Servo is online.
- [ ] **Step 4: Check.** Run: `make check-mac`. Expected: PASS.
- [ ] **Step 5: Commit** `feat: list the skills and plugins of a workspace or a project on the page of its main agent`.

### Task 15: The documents

**Files:**
- Modify: `docs/adr/0017-how-a-session-gets-skills-and-plugins.md`, `docs/adr/0003-control-protocol-v1.md`, `docs/adr/0008-a-client-gets-the-overview-at-connect.md`, `docs/adr/0009-where-the-core-keeps-workspaces-projects-and-grants.md`, `docs/pdr/0005-extensions.md`, `docs/ARCHITECTURE.md`

- [ ] **Step 1: The ADRs,** as *A changed ADR* of `craft:architecture` says, each with its line in `## Updates`: 0017, the rule of the version, `ref`, `kind`, `ahead`, the check from the app, `name` is no longer only a label, and its rule of the dispatch (`:92-95`); 0003, the new optional fields, the new meaning of an `inspect` with no `ref`, and what an older Servo answers; 0008, the two addresses in `Welcome.connectors`; 0009, the two addresses of an entry and its rule of the dispatch (`:262-265`).
- [ ] **Step 2: PDR 0005.** Load `craft:product` first. The rule of the version of the owner, rewritten in place, with its line in *Updates*.
- [ ] **Step 3: `docs/ARCHITECTURE.md`:** the folder `Library/` and the two new files of `Workspaces/` in the codemap of the app.
- [ ] **Step 4: Commit** `docs: record the version of a link, the ref and kind of an item and the screens of the library`.

### Task 16: The whole check and the walk

- [ ] **Step 1: Run** `PATH=$HOME/go/bin:$PATH make check`. Expected: PASS, with what it skips named.
- [ ] **Step 2: Walk** with `make app`, a core and a Servo of this build, as *How we know it works* of the spec says, and show the owner each screen before the review.
