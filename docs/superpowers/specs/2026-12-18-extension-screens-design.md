# Skills and plugins on the page of a main agent (#94, part 2)

Part 1 (#138) gave the core, the protocol and the Servo the library of
skills and plugins: `addExtension`, `removeExtension`, `inspect` and
`inspected`, and the field `extensions` of a workspace and of a
project. No client sends them. This part gives the Mac app the
screens, and the small changes of the protocol, the core and the Servo
that the owner's rule of a version needs.

## The start of the feature

**Problem:** in the app, a person cannot connect a skill or a plugin to
a workspace or a project. The core and the Servo take `addExtension`
and `inspect` since #138, but no client sends them, so a skill reaches
a session of Magos only through JSON typed into the socket by hand.

**Touches:** `apps/mac/Sources/Magos/Window/AgentSettingsPage.swift`
the page of a main agent, with the group of grants and its rows;
`apps/mac/Sources/Magos/Workspaces/ConnectSheet.swift` the sheet that
waits for the core and shows its refusal;
`apps/mac/Sources/Magos/Workspaces/WorkspaceStore.swift:169` and `:197`
`addGrant` and `removeGrant`, the optimistic add and remove;
`apps/mac/Sources/Magos/Helper/CoreLink.swift:55` `fetch`, which keeps
the parts of a request until its result, and `:153` `take`, which
dispatches each message of the core;
`packages/protocol/Sources/MagosProtocol/Protocol.swift:714-790`
`Extension`, `AddExtension`, `Inspect` and `Inspected`;
`apps/magos/internal/servo/inspect.go:46` `inspection`, which takes
`HEAD` with no ref; `apps/magos/internal/core/store_extensions.go`
the table `extensions`.

The product report of #94 is in the spec of part 1
(`2026-12-18-session-extensions-design.md`, *The product report*). The
owner split the work in two pull requests there, and said not to
revisit its decisions.

## The owner's decisions

- **The version of a link** (2026-12-18, in #94): the last release, and
  with no release the last commit of its default branch. In git a
  release is a tag: the newest tag that is a version, as `v2.14.0` or
  `2.14.0`, by the order of its numbers. A pre-release, as `-rc1`, and
  a tag that is no version, as `nightly`, do not count. The Servo takes
  that version when an inspection names no ref, and the check for a
  newer version asks the same. An item keeps the tag that it was taken
  from, so its row shows its version. An update only goes forward: a
  commit pinned by hand past the last release gets no offer of an
  older tag. A branch, a tag or a commit that the person names still
  wins. A monorepo whose tags are not versions falls back to its
  default branch.
- **The look** is the approved canvas,
  https://claude.ai/artifact/8gdZMsRXL4xNgzigRdd7xT, every artboard
  above the row *Direction for later*. The owner agreed to it with the
  plan of work on 2026-12-18.
- **Links** (2026-12-18): each release number and each commit id that
  the app shows is a link to the page of that tag or that commit on the
  host of the source, as GitHub.
- **A check of the safety** of each skill and plugin from outside, by
  Magos's own agents, comes later, in #144 (2026-12-18).
- **The page keeps its two groups and no tabs.** The sections of the
  page as tabs, the field that finds a setting or asks the agent, and a
  card of the agent in its chat are #115, by the owner's decision of
  2026-12-18, written into #115.

## Intent

The person connects a skill or a plugin to a workspace or to a project
from a link, sees what is inside before the yes, sees the diff of a new
release before an update, and removes an item, all on the page of the
main agent of that place. Each session of the place then gets the item,
as part 1 does.

## Goals

- A group *Skills and plugins* on the page of a workspace's main agent,
  and two groups on the page of a project's main agent: its own, and
  those that it gets from its workspace, read only.
- Add from a link: the link, an optional folder and an optional ref;
  the contents before the yes; the add.
- The check for a newer version of each own item at each open of the
  page, and the update after the diff and a yes.
- Show the contents of a pinned item.
- Remove, after a question.
- The rule of the version in the Servo, and the tag and the kind of an
  item kept in the core.

## Non-goals

- The tabs of the settings page, the field that finds a setting or asks
  the agent, and the cards in the chat: #115.
- A tool with which an agent changes its own settings: #115 and #39.
- A check of the safety of an item by Magos's agents: #144.
- Skills and plugins in a Codex session: #133.
- The time limit of the read of a tree on the Servo: #139.
- An item that follows a branch that the person named: in a repository
  with releases, such an item is checked against the last release, as
  any item (my call; see *Left open*). In a repository with no release,
  the check takes the last commit of the default branch, by the owner's
  rule, so each new commit there is an offer.
- A live update of another client: a client sees a change of another
  client at its next welcome (ADR 0009).
- A check on a schedule, a trusted item that updates by itself, and a
  recommendation for the rest in the pulse of the main agent: #145, by
  the owner's decision of 2026-12-18. Here the check runs when the page
  opens.
- A guard against another client that changes the same item while the
  sheet of an update is open: one person runs the clients, and the next
  welcome shows the pin (my call).

## Anti-goals

- An item that reaches a session before the person saw what is inside.
- An update that the person did not see as a diff.
- An update that goes back to an older commit, unless the person named
  that ref.
- A name of a service in Go or Swift code (I-10).

## Approaches

**The check for a newer version.**

1. **One `inspect` with `from`, and a new field `ahead`** (taken). The
   app sends, for each own item, an `inspect` with no ref and with
   `from` set to the pinned commit. The Servo takes the last release,
   reads its tree, makes the diff from the pinned commit, and says
   whether that commit comes before the new one. The answer holds the
   diff and the new contents, so the sheet of the update opens at once;
   the sheet sends one more `inspect`, of the pinned commit, to compare
   what runs. The cost: each open of the page fetches the source of each
   item and writes its tree on the Servo, at most 4 at once
   (`maxInspections`), so N skills of one repository fetch it N times;
   an inspection runs on after the page closes; the Read of the sheet
   of an add can wait behind the checks; and each open of the sheet of
   an update writes one more tree, with no fetch. Accepted for a
   library of a few items.
2. A new light command that gives only the commit and the tag of the
   last release, and a full `inspect` at the click. One more command in
   the protocol, its handler in the core and in the Servo, and a wait
   at the click. Rejected: part 1 already has every piece of approach
   1, and a library holds a few items.
3. The core asks on a timer and keeps the answer. Rejected: a state in
   the core and a timer, for a check that the person needs only when
   the page is open.

**Where the tag and the kind live.** In the core, beside the commit
(taken): the row shows the version and the icon with no request. The
other way, an `inspect` of each item at each open, also for the items
from the workspace, costs a fetch for each, and a row with no version
until the answer.

## The design

### The protocol

New optional fields, so an older peer still reads each message
(ADR 0003):

- `Extension.ref: string?` and `AddExtension.ref: string?`: the full
  name of the ref that the commit was taken from, as
  `refs/tags/v2.14.0` or `refs/heads/main`; none for a commit that the
  person named by its id.
- `Extension.kind: string?` and `AddExtension.kind: string?`: the kind
  of the inspection, `plugin` or `skill`, a string so that a later kind
  does not break an older decoder.
- `Inspected.ref: string?`: the full name of the ref that the
  inspection took: the tag of the last release, the default branch when
  there is no release, or the ref that the request named, when it is a
  branch or a tag.
- `Inspected.ahead: bool?`: with `from` only; true when `from` is an
  ancestor of `commit` and differs from it.

- `Connector.webCommit: string?` and `Connector.webTag: string?`: the
  addresses of the page of a commit and of a tag, with `{path}`, and
  `{commit}` or `{tag}`, as `web` has `{path}`. The entry `github` of
  `connectors.json` gets
  `https://github.com/{path}/commit/{commit}` and
  `https://github.com/{path}/releases/tag/{tag}`. The welcome already
  holds the connectors (ADR 0008).

`samples.jsonl` gets an `inspected` with `ref` and `ahead`, an
`addExtension` and a welcome with `ref` and `kind`, and a connector
with the two addresses. No field is required, so `refused.jsonl` gets
no line.

### The Servo

- An `inspect` with no `ref`: the Servo lists the tags of the mirror,
  keeps each whose name is a version, `v` or none, then numbers joined
  by dots, and nothing after them, and takes the greatest by the order
  of its numbers. The order is own code: git's `version:refname` puts
  `v1.9.0-rc1` and `v1.9.0` above `1.10.0`, and `golang.org/x/mod` needs
  the `v`. It compares the numbers as text by their length first, as a
  tag of an untrusted source may hold a number past `int`. It resolves
  the tag as `<tag>^{commit}`, so an annotated tag works. It takes the
  greatest tag whose tree holds a plugin or a skill in the folder of
  the request (one `git cat-file --batch-check` of
  `<tag>^{commit}:<path>/.claude-plugin/plugin.json` and `…/SKILL.md`
  for all tags), so a skill that came into a monorepo, or a plugin into
  a repository, after its last release takes the default branch, not
  an error (my call). With no such tag, it takes `HEAD` of the mirror.
- `ref` of the answer: `rev-parse --verify --symbolic-full-name` of what
  the Servo took, kept only when it starts with `refs/heads/` or
  `refs/tags/`. So a commit id, a detached `HEAD` and a ref as
  `refs/pull/12/head`, which `clone --mirror` brings, give none, and the
  core never refuses at the add a ref that the person saw.
- An `inspect` whose `ref` is a full commit id that the mirror holds
  takes the mirror with no fetch, as `commitIn` does for a start
  (`apps/magos/internal/servo/extensions.go:227-247`): Show Contents
  and the second `inspect` of the sheet of an update need no network.
- With `from`: the diff as in part 1, and `ahead` true when `git
  rev-list --count <commit>..<from>` gives `0` and the two differ.
  `merge-base --is-ancestor` answers by its exit code, which `gitError`
  does not hold (`apps/magos/internal/servo/git.go:29-36`).

### The core

- A migration, `0007`, adds the columns `ref` and `kind` to
  `extensions`, `''` for none, as `path`.
- `addExtension` checks them at the edge: `ref` through `checkRef`
  (`apps/magos/internal/core/inspect.go:14-24`), and `refs/tags/` or
  `refs/heads/` first; `kind` through `cleanLook(m.Kind, "kind")`
  (`apps/magos/internal/core/workspaces.go:92-101`), as it is optional.
  The welcome gives both with each item.
- `connectorEntry` and its `validate()` take `webCommit` and `webTag`:
  `https`, `{path}`, and `{commit}` or `{tag}`
  (`apps/magos/internal/core/connectors.go:32-43`, `:95-109`). The
  decoder refuses an unknown member, so the file cannot hold them
  before this.
- `inspect` with no `servo` picks the Servo as a fetch does, the lowest
  id (`apps/magos/internal/core/fetch.go:76-78`), not by the rule of a
  dispatch, which refuses when two are connected. The app sends no
  `servo` (my call: the cheapest of the ways; #21 owns the choice of a
  Servo).
- `Dispatched.extensions` and `Start.extensions` carry them too, as the
  same type; the Servo does not read them.
- **Two items of one name.** The Servo refuses each session that gets
  two plugins or two skills of one name (`sessionTrees`,
  `apps/magos/internal/servo/extensions.go`), and the screens make that
  easy: one repository through two forms of its link, or a fork in a
  project of a plugin of its workspace. So (my call):
  - `addExtension` is refused when a live item of the same place has
    the same kind and name and another source or folder: "Work has a
    plugin named craft from github.com/acme/craft: remove it first." An
    add of the same source and folder still replaces the item.
  - The dispatch leaves out an item of the workspace when the project
    has an item with the same source and folder, as now, or with the
    same kind and name: the project's own wins. The note "· Shop has its
    own craft, above" on the page follows the same rule.
  - An item with no kind, from before this part, takes no part in the
    rule (my call: no client added one but by hand, and its kind is not
    known).
  - ADR 0017 says that `name` is only a label; the core now acts on it,
    and the Servo stays the real check.

### The app

The look is the canvas above. The texts below are those of the canvas.

- **`CoreLink.inspect`**, beside `fetch`: it sends an `Inspect` and
  gives back the `CommandResult` and the `Inspected` that came before
  it. `take` keeps an `inspected` by its id until the `result` of the
  same id, as `FetchParts` keeps parts, and drops it at a reconnect.
- **The links of a version.** The app takes the host and the path of
  the source: from `https://` and `ssh://` links, and from the scp form
  `user@host:path`, with `.git` dropped. It finds the connector whose
  page of that path (`Connector.page(of:)`,
  `apps/mac/Sources/Magos/Workspaces/ResourceList.swift:55-65`) has that
  host, and fills its `webTag` and `webCommit` by the same code, which
  escapes each part and takes only `https`: a tag may hold `/`, `#` or
  `%`. Each tag
  and each commit id that a screen shows is then a link: in the row, in
  the head of the block of the contents, and in the line of an update.
  With no such connector, or no address, the text is plain, with no
  link (my call: no address is made up for an unknown host).
- **Which Servo.** The core picks it (*The core*). With no Servo
  online, the app sends no `inspect` and shows the text of the offline
  state. A Servo older than this part takes the head of the default
  branch and answers with no `ref`; the sheet then shows the commit
  with no release, which is what it read, and the app does not try to
  tell that Servo apart (my call: a source with a detached `HEAD` and
  no release answers the same).
- **The group** (*Main*, *Shop*, *Empty*). On the page of a workspace's
  main agent, under *Connected*: *Skills and plugins*. Each row:
  - the icon of a plugin or of a skill, by `kind`, and the icon of a
    plugin when there is none;
  - the name;
  - "Plugin · v2.14.0", the short name of the tag; with no tag, "Skill ·
    commit 3f9c2e1", " of main" when `ref` names a branch, and ", no
    release" when the answer of the check names a branch too;
  - the source with no scheme and no `.git`, and " › " and the folder
    when there is one;
  - a spinner in a reserved slot while the check runs;
  - "Update to v2.15.0…" when the answer is newer and the diff of the
    folder is not empty (my call: in a repository of many skills, a
    release that does not touch this folder is no update of it); with
    no release, "Update to 9e1f3b2…". Newer: when the item and the
    answer both have a version tag, the greater version (my call: a
    project that tags releases on release branches has no tag that is
    an ancestor of the next); else `ahead`;
  - the ⋯ pull-down: Show Contents…, Update to v2.15.0… (when there is
    one), Open the Link (only for an `https` source), a divider, and
    Remove… in red. No help tag on the ⋯ button.
  The rows go in the order of their names (my call: the core lists
  them in the order of the adds, and an update is a new add, so an
  updated row would jump to the end). Under the group: "Each session in
  Work gets these, and nothing that is installed on this Mac." and
  Add….
- **The empty state:** "No skill or plugin in Work yet." and "Add one
  from a git link. You see what is inside before it reaches a session."
- **The page of a project's main agent:** *Connected to Shop*, *From
  Work*, then *Skills and plugins of Shop*, with Add… and "A session in
  Shop gets these, and what Work has.", then *Skills and plugins from
  Work*, read only, with no update and no Remove, "Each session in Work
  gets these." and "Change in Work ›". A row of the workspace that the
  dispatch leaves out, by the rule of *Two items of one name*, gets "·
  Shop has its own craft, above". The empty texts: "No
  skill or plugin of Shop itself." with "Shop still gets what Work has,
  below.", and "Work has no skill or plugin."
- **The check** (*Main*, *Offline*). Each open of the page sends one
  `inspect` with `from` for each own item. One model of the app, as
  `WorkspaceStore`, keeps the last answer of each item while the app
  runs, so a page opened again shows its offers at once, and the sheet
  of an update opens on that answer (my call). A failed check leaves the
  row as it is, and a line under the group names the item and the
  error: "Could not look for a new version of craft: <the error>." (my
  call). With no Servo online: "Could not look for new versions: no
  Servo is connected.", and no update button.
- **Add** (*Add*, *Reading*, *Refused*, *InsideSheet*). A sheet, 460
  wide, "Add to Work":
  - "Git link of a skill or a plugin", with the placeholder
    "https://host/owner/repo.git, or git@host:owner/repo.git";
  - side by side, "Folder in the repository" ("Empty for the root") and
    "Branch, tag or commit" ("The last release");
  - "With no version, Magos takes the last release, or the last commit
    of the default branch. You see what is inside before anything is
    added.";
  - Cancel and Read, Read the default and disabled while the link is
    empty. Return reads.
  Read sends an `inspect` with the ref when there is one, and while it
  waits the fields are disabled and "Reading the link on your Mac…"
  stands with a spinner in a reserved slot. The error of the answer, or
  the refusal of the core, stays under the link in red.
  The answer turns the sheet into the contents, 620 wide: "Add
  superpowers to Work?", the block of the contents, then "‹ Change the
  Link", Cancel and "Add to Work". "Add to Work" sends `addExtension`
  with the commit, the ref, the kind and the name of the answer, and the
  sheet closes when the store holds the item. On a project's page, when
  the workspace has an item of the same source and folder, or of the
  same kind and name, a line under the title says "Work has craft at
  v2.14.0. Shop uses this one in its place." (my call: it is a new item
  of the project, so the person sees its whole contents, not a diff).
  When the place already has an item with the source and the folder,
  Read sends `from` with its commit, and the answer opens the sheet of
  an update in place of the contents (my call: PDR 0005 lets no other
  version in before its diff). When the answer is not newer, by the rule
  of the row, and the person named no ref, a line under the title says
  "This is not newer than the version in Work.", or "Work has craft at
  this version." for the same commit, and Update stays disabled. A ref
  that the person named may go back: the person named it.
- **The block of the contents** (*Inside*), shared by the three sheets:
  - the head: the icon, the name, "Plugin · 7.0.2 · the release v7.0.2,
    commit 4b1d8f2", the description, the source;
  - "Runs on your Mac, in each session", on an orange tint, when there
    is a hook, a server or a file that can run: "6 hooks: SessionStart,
    SubagentStart, PreToolUse, UserPromptSubmit.", each event once, as
    the harness names it, and "81 files can run as programs." (my call:
    the canvas wrote the events in words, but a table of words for each
    event of a harness would put its names in the app, and a word made
    up for an event misleads where it matters most);
  - the groups, each with its count, only when it has entries: Hooks,
    each with its event and its `run` in a monospaced font; MCP servers;
    language servers; Skills, four and "Show all 15" / "Show fewer";
    commands; agents; Files, closed, "Show the files" / "Hide", the
    first rows and "and N more" past them, and the note of `filesCut`;
  - "plugin.json also has author, homepage, repository and license:
    Magos does not read them." from `other`.
- **Update** (*Update*). "Update to v2.15.0…" opens a sheet, 680 wide:
  "Update craft in Work?", "From the release v2.14.0, commit a63cac4,
  to the release v2.15.0, commit 9e1f3b2" (with no release, "From
  commit a63cac4 of main to commit 9e1f3b2 of main"), and a segmented
  control, Changes and Contents. Changes:
  - "Changes in what runs" on the orange tint, when there is one: each
    hook, MCP server and language server that is new, gone, or has a
    new `run`, and each changed file that the new tree marks
    executable. The sheet sends one more `inspect`, of the pinned
    commit, when it opens, and compares the two answers (my call: a
    changed hook in `hooks/hooks.json` is no executable file, and it
    runs in each session). Until that answer, "Comparing what runs…"
    with a spinner; after a failure, "Could not compare what runs: <the
    error>.";
  - "4 files · 7 lines added · 2 removed", counted from the diff;
  - the diff: the head of each file in bold on grey, each hunk head, the
    added lines on green and the removed on red; a note when `diffCut`.
  Contents is the block of the new version. Cancel and Update. Update
  stays on when the diff or the list of files is cut, or the comparison
  of what runs failed: each note says what the sheet does not show, and
  the person decides (my call). Update
  sends `addExtension` with a new id, the same source and folder, and
  the new commit, ref, kind and name; the store replaces the item at
  its result.
- **Show Contents…** (*Show*): an `inspect` of the pinned commit, with
  "Reading craft…" and a spinner until the answer, then "craft in Work"
  with the block and Done.
- **Remove** (*Remove*, *Menu*): Remove… asks "Remove craft from
  Work?", "The next sessions in Work no longer get it. A session that
  runs now keeps it until it ends.", Cancel and Remove in red. Remove
  sends `removeExtension`; the ⋯ slot shows a spinner until the result,
  and the row goes at `done` or `alreadyDone`. A refusal shows under the
  row in red.
- **The store** adds and removes an item as it adds and removes a grant:
  at the result, with the waiting commands sent again after a welcome,
  and a refusal kept by the id. It reuses `GrantOwner`, `removing`,
  `refusals`, `waiting` and `finish`
  (`apps/mac/Sources/Magos/Workspaces/WorkspaceStore.swift:21-36`,
  `:147`, `:423-426`).
- **The sheets** go through the one `sheet` of the store, as the other
  sheets of the window (`WorkspaceStore.swift:412-419`,
  `apps/mac/Sources/Magos/Window/MainView.swift:98-108`): an add, the
  contents of an item, and an update. The model of the checks is in the
  environment of the window, so the sheet of an update reads its
  answer.

### Where the code goes

- `CoreLink.inspect` in `Helper/CoreLink.swift`, the same job as
  `fetch`.
- `addExtension` and `removeExtension` of the store in
  `WorkspaceStore.swift`, the same job as `addGrant` and `removeGrant`:
  their state is private there. The file does more than one job, so a
  commit that only moves code comes first: its look-ups of sessions
  (`:283-341`) and its extensions of `Workspace` and `Project`
  (`:344-406`) go to files of their own.
- A new folder `apps/mac/Sources/Magos/Library/`, the repository's word
  for Magos's library (`docs/ARCHITECTURE.md:64-68`), not `Extensions/`,
  which reads as Swift extensions: the group and its rows, the sheet of
  an add, the sheet of an update with its diff, the block of the
  contents, and the model of the checks (an `@Observable` of the app,
  as `WorkspaceStore`, that keeps the last answer of each item while
  the app runs). The pure functions, the parse of a source, the links,
  the order of versions, the counts of a diff and the comparison of
  what runs, go in files with no import of SwiftUI, so a later app on
  another platform moves them as files.
- The page (`AgentSettingsPage.swift`) gets the group, as it has the
  grants, and its `Empty` view (`:200`) stops being private, so the
  group uses it.

## Tests

- Servo: the last release among `v1.2.0`, `1.10.0`, `v1.9.0` and
  `v1.9.0-rc1`; a tag that is no version skipped; a number past `int`;
  an annotated tag; no version tag, then `HEAD` and the default branch
  in `ref`; the greatest tag that holds an item in the folder, and the
  default branch when none does; a named tag, a named branch and a commit id in
  `ref`, and
  none for `refs/pull/1/head` and a detached `HEAD`; a commit id that
  the mirror holds read with no fetch; `ahead` true, false for an older
  commit, false for the same commit.
- Core: the migration; an add with `ref` and `kind` and their refusals;
  both in the welcome; an update that replaces an item keeps the new
  `ref` and `kind`; an add refused for a kind and a name that another
  source of the place has; a dispatch that leaves out the workspace's
  item of the project's kind and name, and keeps one of no kind;
  `inspect` with two Servos goes to the lowest id; the connectors' file
  with the two addresses, and each refusal of `validate()`. A Go test
  that names the service goes in `connectors_test.go`, which the
  `Check:` of I-10 leaves out.
- App: `CoreLink` keeps an `inspected` until its result and drops it at
  a reconnect; the store's add, update and remove of an item, with their
  refusals; the label of a version from `ref`; the source line of an
  `https` link, of an `ssh://` link and of the scp form; the links of a
  tag and of a commit from each of the three forms, and none for a host
  that no connector has; the counts of a diff and its changed
  executable files; the comparison of the hooks and servers of two
  answers; the update offer hidden for an empty diff; the newer of two
  version tags; ", no release" from the answer of a check.

## How we know it works

On this Mac, with the core and a Servo of this build: add craft from
its link, see its hooks and its skills, add it; open the page again and
see "Update to …" only when a newer release exists; update; remove it.
Each screen is shown to the owner before the review.

## Docs

- ADR 0017: the rule of the version, `ref` and `kind`, `ahead`, and the
  check from the app, as *A changed ADR* says.
- ADR 0017 also: `name` is no longer only a label, and its rule of the
  dispatch (`:92-95`).
- ADR 0003: the new optional fields, and an `inspect` with no `ref`
  now takes the last release inside v1; an older Servo takes `HEAD` and
  answers with no `ref` and no `ahead`, so the app offers nothing.
- ADR 0008: the two new addresses in `Welcome.connectors`.
- ADR 0009: the two new addresses of an entry of the connectors' file,
  and its rule of the dispatch (`:262-265`).
- PDR 0005: the rule of the version, rewritten in place, with its line
  in *Updates*.
- `docs/ARCHITECTURE.md`: the folder `Library/` in the codemap of the
  app, and the files that the move out of `WorkspaceStore.swift` makes.
- `packages/protocol/samples.jsonl`: the samples above.

## Left open

- An item taken from a branch that the person named, in a repository
  with releases, gets an offer only when a release comes after its
  commit. When the owner wants a named branch to be followed, the item
  needs the branch as its rule; that is a later issue.

## Left to the builder

- The names of the new Swift types and files, by
  `docs/ARCHITECTURE.md` and *The layout of Swift code* in
  `apps/mac/AGENTS.md`.
- The number of file rows that the closed group of files shows first.
