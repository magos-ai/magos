# Connect repositories and organizations on the page of a main agent, and the Servo clones them (#37)

**Problem:** the person cannot give a workspace or a project access to
a repository in the app. The core has the commands `addGrant` and
`removeGrant` since #8, but no client sends them. A session with a
repository runs only in a checkout that the person writes by hand into
a file of the Servo. The grant check, the dispatch and the Servo know
only the names of GitHub, against PDR 0027.

**Touches:** `apps/magos/internal/core/workspaces.go:16` `githubPattern`,
`:102` `githubResource`, `:115` `scope`, the check of a dispatch, and
`:240` `addGrant`, which refuses each connector but `github` at `:258`;
`apps/magos/internal/core/store_workspaces.go:138` `covers`, whose SQL
names `github`; `apps/magos/internal/core/commands.go:132` and `:252`,
which make `Start` from a dispatch and from a `Dispatched` entry;
`apps/magos/internal/core/fetch.go:23` `startFetch`, the fetch that the
core forwards to a Servo, and `:62` `part`;
`apps/magos/internal/servo/folder.go:16` `sessionDir` and `:30`
`checkout`, the file `<servo data>/checkouts`;
`apps/magos/internal/servo/process.go:55` the login `PATH` of the
Servo; `apps/magos/internal/servo/harness.go:67`, where a session gets
its folder; `packages/protocol/schema.json:12` `Welcome`, `:17`
`Dispatch`, `:21` `Fetch`, `:27` `Start`, `:58` `Grant`;
`apps/mac/Sources/Magos/Workspaces/WorkspaceStore.swift` the
optimistic adds and their refusals;
`apps/mac/Sources/Magos/Workspaces/NewProjectSheet.swift` the sheet
that waits for the core; `apps/mac/Sources/Magos/Window/AgentInspector.swift`
the rows of the inspector; `apps/mac/Sources/Magos/Window/WindowPlaces.swift`
the pages of an agent; `apps/mac/Sources/Magos/Helper/CoreLink.swift:21`
the data folder of the core, beside which the Servo keeps its own.

**Verdict:** do it. Codex said "do it"; Opus said "do it another way",
with the checkouts file kept in M1. The owner chose on 2026-12-18 that
Magos clones the repository, and the person names only the repository
or the organization (below).

**Touches decisions:** PDR 0027 (Magos's code names no service): the
connectors are data of the core, and no Go or Swift code names GitHub.
PDR 0009 (access): a grant of a path covers each path below it. PDR
0026 (the main window): the page of an agent opens from Settings in the
inspector and from its name in the title, with ‹ back. ADR 0009 and
ADR 0012 change (*Documents*, below).

## Intent

In M1 the person gives a workspace or a project the repositories that
its agents work in, in the app, with no file to write by hand. The
person names an organization, a user or a repository, as `acme` or
`acme/shop`. Where the clone lives is not the person's concern: the
Servo clones it into its own data folder, also on a VPS with no person
beside it. The development agent of #41 needs this to run a task in a
repository.

## Goals

- The page of a main agent, from Settings in the inspector: the
  workspace's main agent shows the grants of the workspace, the
  project's main agent the grants of the project, then those of its
  workspace, read only, with "Change in Work ›".
- Connect… opens a sheet: the connector, the resource with suggestions
  from the person's `gh`, and a hint for the agents. The sheet waits for
  the core and shows its refusal. Disconnect removes a grant.
- The core checks a grant of each connector of its file by one general
  path rule. A grant of `a` covers `a/b` and each path below it.
- A dispatch names the connector beside the repository. The Servo
  clones the repository on its first session, and each later session
  runs in that clone.
- No Go or Swift code names GitHub: its entry is a data file of the
  core, and a new invariant checks it.

## Non-goals

- No other part of the page of an agent: its prompt, its skills, its
  model and its narrowing rules are #115.
- No page for an agent that is not a main agent (#115).
- No click on the agent's name in the title (my call; PDR 0026 names
  it): the title is the native `.navigationTitle`
  (`apps/mac/Sources/Magos/Window/MainView.swift:48`), which takes no
  click, and a toolbar item of the outer view makes macOS 27 draw the
  toolbar as a bar over the rail (`MainView.swift:78-82`). It gets an
  issue of its own.
- No folder that the person already has: a local checkout is another
  kind of resource, with a grant of its own, decided on 2026-12-18 and
  not part of this issue.
- No pick of a Servo for the suggestions, and no fall-through to the
  next Servo (my call): in M1 the core listens only on its Unix socket
  (`apps/magos/internal/core/core.go:107`), with one user, so each
  Servo is on the app's Mac, and the owner's rule "this computer first"
  holds with no code. Both come with a second computer (M3 · Second
  computer and harnesses, #21), as optional fields (ADR 0003).
- No `git fetch` before a session, and no worktree per session: the
  process of the task does that, as craft fetches before its worktree
  (#41).
- No removal of a clone at Disconnect: a clone is data of the Servo.
- No connector that the person adds at runtime (PDR 0005, #38): M1
  offers the entries of the core's file.
- No edit of a grant's hint: Disconnect, then Connect. Changed in the walk: Ivan asked for Edit…, which `changeGrant` gives.
- No account in a grant (my call): each Servo clones and lists with the
  login of its own `git` and `gh`. Two accounts of one service in a
  workspace (PDR 0009) need an account in the grant and a way to pick it
  on the Servo, in a later issue.

## Anti-goals

- A field that asks for a folder or a clone address.
- A prompt for a password or a token in a session: a clone that needs
  one fails with git's reason.
- Magos reading, storing or passing the token of `gh` or `git` (I-4).

## Approaches

The checkout:

1. The person keeps the checkouts file of the Servo, and #37 is the
   page only. Opus's recommendation. Dropped by the owner.
2. The person picks a folder in the app on first use. Codex's
   recommendation. Dropped by the owner.
3. **The Servo clones into its data folder.** The owner's choice on
   2026-12-18: "как будто я просто указываю репозиторий а куда servo или
   Магос его клонирует не мое дело … А у Магос должна быть директория
   для данных, куда будут клонироваться репозитории и складываться
   технические файлы-данные" (I only name the repository; where the
   Servo or Magos clones it is not my concern; Magos needs a data
   folder for the clones and its technical files).

The suggestions in the sheet, after the owner asked for them and chose
"look for `gh` with a login, on this computer first, then on a Servo":

1. **Through a Servo.** The core holds the connectors as data and gives
   them to the app. The app asks the core for the resources of a
   connector, and the core forwards the ask to a Servo, as it forwards a
   fetch. The Servo runs the command of the entry with its login `PATH`
   (`apps/magos/internal/servo/process.go:55`). One implementation in
   Go, and the list is what that Servo can clone. **The owner's choice**,
   on 2026-12-18.
2. The app runs `gh` itself, and asks a Servo only when it has no `gh`.
   Needs a process and a copy of the login `PATH` lookup in Swift, and
   its list can differ from what the Servo clones. Dropped.
3. The entries in `packages/protocol`, generated into Go and Swift; the
   Servo finds the clone address by the connector. The generator learns
   a new file, and the Servo knows connectors. Dropped.

The look: variant A of the canvas (a grouped form, as System
Settings), **the owner's choice** on 2026-12-18; variant B (chips, as
the sketch of #104) dropped.

The suggestions: the native `textInputSuggestions` of SwiftUI (macOS 15
and later), a popup under the field as the address field of Safari has,
**the owner's choice** on 2026-12-18. A list inside the sheet, which
grows the sheet, and a floating window as the canvas first drew it,
were dropped: an overlay of SwiftUI cannot draw past the window of the
sheet, and a window of its own needs its own focus and keys.

## The design

### The connectors, data of the core

`apps/magos/internal/core/connectors.json`, embedded with `go:embed` as
the migrations are (`apps/magos/internal/core/store.go:23`), holds one
entry in M1:

```json
[{
  "id": "github",
  "title": "GitHub",
  "resource": "Organization, user or repository",
  "example": "acme, or acme/shop",
  "help": "An organization or a user covers all of its repositories.",
  "many": "all repositories",
  "one": "one repository",
  "clone": "https://github.com/{path}.git",
  "list": ["gh", "api", "--paginate", "user/repos?per_page=100", "--jq", ".[].full_name"]
}]
```

- `many` names a resource that holds others, and `one` a resource that
  holds none. The app takes the kind of a resource from the list of
  suggestions: a parent of a listed path is `many`, a listed path is
  `one`, and a resource that the list does not know shows no kind. So
  the data holds no form of GitHub's names, and a GitLab subgroup gets
  `many` with no change (my call, from the architecture reader).
- `clone` makes the address of a clone: `{path}` gets the parts of the
  repository, each escaped with `url.PathEscape`. An entry with no
  `clone` cannot be the connector of a dispatch with a repository.
- `list` is the command line whose output gives one resource a line.
  An entry with no `list` gives no suggestions.
- The core reads the file at start and refuses to start on a bad entry;
  a test reads it too.
- The welcome gets `connectors: [Connector]?`, with `Connector` =
  `{id: string, title: string, resource: string?, example: string?,
  help: string?, many: string?, one: string?, list: bool?}`. Only `id`
  and `title` are required, so a later entry with fewer texts does not
  stop an older app at its welcome (`docs/ARCHITECTURE.md:181-185`).
  The core does not send the clone address or the command line to a
  client. A client that gets no `connectors` offers no Connect…, and
  shows the grants with the connector's id.

### The grant check

- `addGrant` takes a connector of the file, and refuses another with
  "the core does not know the connector", as today. A local folder, a
  later connector, then gets a rule of its own there (my call, from the
  architecture reader; the issue's "any connector, not only `github`"
  is kept: no code names one).
- A resource is a path: parts joined by `/`. The core cuts the white
  space at both ends and changes it to lower case. It refuses an empty
  part (so a `/` at either end, and `//`), a part `.` or `..`, a `\`, a
  character that `unicode.IsPrint` refuses or a space (one test covers
  white space, control and format characters, as a zero-width space or
  a bidi override), and a path longer than 400 characters. One function
  holds this rule, and the dispatch uses it too. The guard against the
  Kelvin sign (`apps/magos/internal/core/workspaces.go:99-101`) goes: a
  path has no form of GitHub's names.
- `covers(workspace, project, connector, path)` finds a live grant of
  the same connector whose resource is the path or one of its parents:
  the store gets the list of prefixes (`a`, `a/b`, `a/b/c`) and keeps
  its `resource IN (…)` form. `LIKE` is not used: `_` and `%` are legal
  in a path.
- The refusals of ADR 0009 change: "the resource is not a GitHub owner
  or owner/name" goes, and "the resource is not a path: <why>" comes,
  where <why> is a fixed text of the rule. No refusal echoes the text
  of a client (`apps/magos/internal/core/workspaces.go:259-261`).

### The dispatch and the start

- `Dispatch` gets `connector: string?`. A dispatch with a repository and
  no connector is refused: "a repository needs its connector". `scope`
  checks the connector against the file, the repository with the path
  rule, then `covers`. A connector with no `clone` refuses the
  dispatch: "the connector has no clone address".
- `Dispatched` gets `connector: string?`: each older entry of the log
  has none. `Start` gets `connector: string?` and `clone: string?`:
  `forwardOf` (`apps/magos/internal/core/commands.go:252`) makes the
  address from the connector and the repository of the `Dispatched`
  entry, with the entry of the file. `Start` still goes once (ADR 0003).
  `Start.repository` stays, so an older Servo still finds its checkouts
  line.

### The clone on the Servo

- The folder of a session with a repository is
  `<servo data>/repos/<connector>/<repository>`. The Servo parses no
  address for it, so a changed template leaves no clone behind. It
  refuses a connector that is not 1 to 40 of `a-z`, `0-9` and `-`, and
  a part of the repository that is empty, `.`, `..` or `.git`. It works
  in `repos` through `os.OpenRoot`, so a link inside cannot lead out.
- The login `PATH` comes before the clone and the list, not only before
  the first harness: the `once` of `execStarter.start`
  (`apps/magos/internal/servo/process.go:61-72`) moves out, and the
  clone and the list call it. Under launchd the `PATH` is
  `/usr/bin:/bin:/usr/sbin:/sbin`, and `gh` is in `/opt/homebrew/bin`.
- A folder that holds `.git` is the clone: the session runs in it as it
  is. A folder there with no `.git` ends the session as failed: "the
  folder <path> is no clone: delete it" (my call). Else the Servo clones: `git clone --quiet -- <address> <temp>`,
  into a new folder `repos/.clone-*`, then renames it into place. When
  the rename fails because another session put the clone there first,
  it removes its temp folder and runs in that clone. No lock (my call,
  from the architecture reader): two first sessions of one repository
  at once clone twice, and one clone stays.
- `git` runs with the login `PATH`, so the person's `git` and its
  credential helper (as `gh auth setup-git` writes) do the login, with
  `GIT_TERMINAL_PROMPT=0`, so nothing waits for a password, and with
  `GIT_ALLOW_PROTOCOL=https`, so an `ext::` address runs no command
  (the tests add `file`). A failed clone ends the session as failed,
  with the last line of git's stderr that is not empty.
- One helper runs a command with a limit in a process group of its
  own, and ends the whole group: the body of `loginPath` and
  `signalGroup` (`process.go:104-152`), for the login shell, the clone
  and the list. git starts children, as its transport and the
  credential helper. `sessionDir` gets the context of the session, so
  a stop during the clone ends git's group, and the session ends as
  cancelled.
- `newServo` makes `repos`, and removes each `repos/.clone-*` that a
  killed Servo left. `repos` joins the folders of the test of I-3
  (`apps/magos/main_test.go:604`).
- A clone is disposable: to repair one, the person deletes its folder,
  and the next session clones again (ADR 0012).
- The default data folder of the Servo is
  `~/Library/Application Support/Magos/servo`
  (`apps/magos/main.go:188-193`), a path with a space. On 2026-12-18
  `make check` of this repository passed in a clone whose path has a
  space.
- The clone has no time limit (my call): a large repository takes
  minutes, and a stop of the session ends a clone that hangs. Until it
  ends, the session stays `starting`.
- No client of M1 dispatches with a repository: the Mac app sends no
  `Dispatch` (#41 will). The clone is proved by the Go tests, and the
  walk sends one dispatch over the socket by hand.
- A `Start` with a repository and no `clone`, from an older core, ends
  the session as failed: "the core sent no clone address: update the
  core".
- The file `checkouts` goes: the Servo no longer reads it.

### The list for the suggestions

- `Fetch` gets `connector: string?` from a client, and
  `command: [string]?` from the core to a Servo. A fetch names one file,
  one session or one connector. The core refuses a fetch of a client
  that holds `command`, and builds each forward field by field, as
  `apps/magos/internal/core/fetch.go:57` does.
- The core refuses a connector that the file does not hold, and one
  with no `list`: "the connector gives no list". It forwards the fetch
  to the first connected Servo, in the order of their ids
  (`apps/magos/internal/core/clients.go:71`), or answers `unavailable`
  with "no Servo is online". The end of either connection ends the
  fetch, as in `fetch.go`.
- The Servo runs the command through the helper above, with the login
  `PATH`, in its data folder, for at most 60 s, and ends it when its
  connection to the core closes, so a fetch does not hold the next dial
  (`apps/magos/internal/servo/link.go:112-113`). It sends the whole
  stdout in one part, the last one. An output longer than a part, 1 MiB
  (ADR 0003), is a failure (my call: the list of the owner's `gh` is 132
  lines, about 4 KB). A command that fails, or is not on the `PATH`,
  ends with the first line of its stderr that is not empty, or "<bin>
  is not on the PATH of the login shell", as the error of that part.
  (My call: with no login, `gh` prints "To get started with GitHub CLI,
  please run:  gh auth login" first, and a line on `GH_TOKEN` last.)
- The app has no code for a fetch yet: `CoreLink` drops each `part`
  (`apps/mac/Sources/Magos/Helper/CoreLink.swift:184-185`). It now
  passes the part of a list to the store, and a reconnect drops a list
  that was on its way; the next open of the page asks again.

### The app

The look is the approved canvas,
https://claude.ai/artifact/F3dUwvEShKJRHh3wDXnLLe, variant A, with
the sheet, its refusal, the empty page and the states of the
suggestions.

- **The page.** A new page of an agent, `.settings`, in the stack of
  the agent beside `.task`
  (`apps/mac/Sources/Magos/Window/WindowPlaces.swift`), for a main agent
  only. The inspector gets a Settings row under Chat, only for a main
  agent (hidden, not dimmed, for another). ‹ goes back to the chat.
- The head: the agent's face, its name, and "The main agent of the
  workspace Work" or "The main agent of the project Shop, in Work".
- A group of rows, headed "Connected", or "Connected to Shop" on a
  project's page: each grant with the connector's icon, the resource,
  the connector's title and the kind when the list knows it ("GitHub ·
  all repositories"), the hint when there is one, and Disconnect. Under
  the group: "Each project of Work gets these." or "The agents of Shop
  use these first.", and Connect…. On a project's page a second group,
  "From Work", read only, with "Change in Work ›", which opens the page
  of the workspace's main agent.
- The empty state: "Nothing is connected to Work yet." and "Each agent
  of Work can work in what you connect here."
- Each text of the app is general; only the data of the entry, and
  the reasons of `gh` and `git`, name GitHub (my call).
- Each open of a settings page asks for the list of each connector
  with `list` (my call). The store shows the last list that came until
  the new one comes, so a repository made later, a `gh auth login` or a
  Servo that came online after a failure shows at the next open, with
  no state of its own.
- **Disconnect** sends `removeGrant`. The row shows a spinner in a
  reserved slot and a dimmed button until the result; the button keeps
  its width. At `done` or `alreadyDone` the store takes the grant out of
  its list, and the row goes. A refusal shows under the row in red.
- **The sheet**, built as `NewProjectSheet`: 440 wide, "Connect to
  Work". The connector: its title, fixed while the file holds one
  entry. The field of the resource, with the entry's `resource` as its
  label and `example` as its placeholder, and `help` under it. The
  field of the hint, optional. Cancel and Connect, the spinner in a
  reserved slot beside Cancel. Connect sends `addGrant` and waits. At
  `done` or `alreadyDone` the store adds the grant to the list of the
  workspace or the project, as `addProject` of `WorkspaceStore` adds a
  project, and the sheet closes when the list holds it. A refusal stays
  in the sheet in red. The core sends no new welcome after a change
  (ADR 0009). The app does not check the form of a resource: the core's
  path rule refuses, and the sheet shows its reason (my call).
- **The suggestions.** The field of the resource gets
  `textInputSuggestions`: a section headed by the entry's `many`, with
  the parents of the listed paths, then a section headed by `one`, with
  the paths, each in lower case, with the first letter of a header in
  upper case. Each row has `textInputCompletion` of its own text. The
  rows are filtered by what the field holds, at most 8 (my call). The
  system gives the popup, the keys and Return. A name not in the list
  goes as typed. Under the field, outside the list: "Loading
  suggestions…" with a spinner while the list comes, and "No
  suggestions: <the reason>" after a failed fetch; the field then works
  as a plain field. An entry with no `many` or `one` gives a section
  with no header. When the popup of macOS draws no header of a
  `Section`, the list is flat, the parents first (my call): the first
  step of the plan's task of the page checks it.

## Documents

- ADR 0009, as *A changed ADR* says: its refusals; *GitHub names*
  becomes the path rule; "A new connector needs new rules in the logic"
  becomes "a new connector is an entry of the file"; the lines on #37
  and #10 keeping the folder go. In *Bad*: a grant of an owner covers
  each repository of it, also a later one, and the Servo clones it, so
  its `CLAUDE.md`, skills and hooks load in a session with full access.
- ADR 0012: the folder of a session with a repository is the clone in
  `repos`, disposable, and the lines on `checkouts` go. At `:181-183`,
  the reason that Codex may mark the folder trusted becomes "the Servo
  clones only a repository that a grant covers". In *Bad*: a clone needs
  the credential helper of git for a private repository, else it fails
  with "terminal prompts disabled"; and the point of the grant of an
  owner, as in ADR 0009.
- ADR 0003: a fetch may name a connector, and the list comes in one
  part.
- ADR 0008: the welcome holds the connectors.
- `docs/ARCHITECTURE.md`: at `:59`, the data folder of the Servo holds
  `repos`, not `checkouts`, and the core holds `connectors.json`; I-4
  says "the login of a harness or of a tool, as `gh` or `git`"; a new
  invariant I-10, "No Go or Swift code names a service; a service is
  data", with a `Check:` that greps `apps/magos` and `apps/mac/Sources`
  for `github` and skips the `github.com/…` import paths.
- `docs/PRODUCT.md:93`: "Until #37, the core and the Servo still know
  the names of GitHub" goes.
- `packages/protocol/samples.jsonl`: the samples of `Dispatch`,
  `Dispatched` and `Start` get the connector and the clone address; a
  sample of a welcome with connectors, and of a `Fetch` of a connector.

## Tests

- Core: the path rule (each refusal, the lower case, a format
  character, the 400 limit); `covers` of a parent, of the path itself,
  of a sibling (`a/bc` is not below `a/b`), of another connector; a
  connector that the file does not hold; a dispatch with a repository
  and no connector; a connector with no clone address; `Start` with the
  connector and the clone address, made from the `Dispatched` entry; the
  fetch of a connector to the first connected Servo, with none online,
  and a client's fetch that holds `command`; the file's entries.
- Servo: a clone into `repos` from a local bare repository (a `file://`
  address, with `file` in `GIT_ALLOW_PROTOCOL`), the second session in
  the same clone, two first sessions at once that end in one clone, a
  failed clone with git's reason, a stop during the clone, a part `..`
  or `.git`, a link in `repos` that leads out, a `Start` with no clone
  address, the login `PATH` before the first clone, the removal of an
  old `.clone-*`; the list command's one part, its first stderr line at
  a failure, an output over 1 MiB, and its end when the connection
  closes.
- App: the store's add and removal of a grant, with their refusals; the
  kinds from the list; the filter of the suggestions; the part of a list
  into the store, and a reconnect during a fetch.

## Left to the builder

- The names of the new Swift types and files, by `docs/ARCHITECTURE.md`.
- The icon of a connector: one generic icon in M1, as the canvas draws.
- The `Check:` pattern of I-10.
