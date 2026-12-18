# The skills and plugins of Magos's library in a session (#94, part 1)

- Date: 2026-12-18
- Issue: #94 Give each session the skills and plugins of Magos's
  library, added from a link and pinned at a commit
- Status: draft

## The start of the feature

**Problem:** A Claude Code session that Magos starts gets no plugin, no
skill and no MCP server, so craft does not work in it, and #13 and #17
wait. The person wants Magos, not the computer, to decide what a session
gets.

**Touches:**

- `apps/magos/internal/servo/claude.go:15` `claudeArgs`: the flags that
  keep the person's own setup out of a session.
- `apps/magos/internal/servo/claude.go:28` `command` gives the command
  line of a Claude Code session.
- `apps/magos/internal/servo/codex.go:15` `codexArgs`: a Codex session
  loads the person's own Codex setup (#11).
- `apps/magos/internal/servo/files.go:76` `fetch` answers a request of
  the core with parts: the one request that the core forwards to a
  Servo today.
- `apps/magos/internal/core/fetch.go:23` `startFetch` forwards a fetch
  of a client to a Servo, and `part` passes the answer back.
- `apps/magos/internal/core/workspaces.go:22` `manage` runs the commands
  that keep workspaces, projects and grants.
- `apps/magos/internal/core/store_workspaces.go:153` `workspaces` gives
  the list of the welcome.
- `apps/magos/internal/core/commands.go:110` `check` makes the
  `dispatched` entry, and `commands.go:248` `forwardOf` makes `start`
  from it.
- `packages/protocol/schema.json:11-27` `Hello`, `Dispatch`, `Start`;
  `:54-55` `Workspace`, `Project`.

## The product report

The full depth: two readers, Fable and Codex, each with a web search.

**Verdict:** do it another way (Fable and Codex)

**Why:**

- The rule of M1 as the issue had it, "a session gets what is on in the
  person's own settings of that harness", gives the same set that Claude
  Code loads by itself without its isolation flags. The chain of a
  report, a catalogue, a pick and the flags changed nothing in M1, and
  no screen read the catalogue before M2 (#82 has no milestone; #38 and
  #41 were in M2) (Fable).
- The need of M1 is narrow: craft in a Claude Code session, for #13, and
  #17 waits for #13. In 45 sessions of the owner on this repository, a
  skill of craft ran in 39, a skill of another plugin in 20, a skill of
  `~/.claude/skills` in 3, and an MCP tool that is not built in in 8
  (Fable).
- A reader of `~/.claude` of our own drifts from the harness: the
  owner's settings turn on 11 plugins, and `claude plugin list --json`
  gives 19, as 8 are on by default. Claude Code had 16 releases in 14
  days (Fable).

**Options** (as the readers gave them):

1. The person's own setup of Claude Code as it is, as a Codex session
   has it in M1; the catalogue and the pick later (Fable).
2. The isolation stays, and the Servo gives the plugins that the
   person's settings turn on (Fable); or, in two stages, Magos picks the
   plugins and their MCP servers first (Codex).
3. The issue as written: a catalogue in the hello, a pick in the core,
   the names in `start`.

**Readers disagree:** Codex has Magos pick from the first stage; Fable
gives the session the person's setup as it is and moves the catalogue to
#38.

The owner took none of them (below).

## The owner's decisions

On 2026-12-18, at the take-in of #94:

- **Nothing installed on the computer reaches a session.** "What is
  installed locally must not reach the harnesses. Magos manages all the
  harnesses itself: it gives the prompts, the memory, the skills, the
  plugins, the MCP servers." So options 1 and 2 are out, and so is the
  report of what is on the computer.
- **The source is Magos's library, from a link.** The person adds a
  skill or a plugin from a link, and Magos pins it at a commit. #38
  joined #94 and moved to M1. The core keeps the list for each workspace
  and project; the Servo fetches the pinned commit into its own folder
  and gives it to the harness with its flags. An import of what is on
  the computer was offered and not taken.
- **Codex apart:** #133, in M1. Until then a Codex session loads the
  person's own Codex setup, as decided in #11.
- **Two pull requests.** This one: the core, the protocol and the
  Servo, with the look inside a link and the diff as commands of the
  protocol, proved by tests. The next one: the screens, on the settings
  page of #37, from mockups on the canvas.
- **The way of part 1** (approved on 2026-12-18): the Servo fetches and
  reads a link; the core keeps the library as it keeps grants; a
  dispatch puts the extensions of its place into `dispatched` and
  `start`; the Servo fetches each commit once, and gives a plugin with
  `--plugin-dir`, a lone skill through a folder of `--add-dir`, and the
  MCP servers of a plugin through `--mcp-config`.

PDR 0005, PDR 0027 and `PRODUCT.md` carry the decision in this branch.

## Checked

On 2026-12-18, Claude Code 2.1.352, Claude Haiku 5.5, a folder with no
git, the owner's plan login, under `--setting-sources project
--strict-mcp-config --settings {"autoMemoryEnabled":false}` unless
named:

- A plugin of `--plugin-dir` loads, with its skills, as `<plugin>:<skill>`,
  and its hooks: the `SessionStart` hooks of craft ran.
- `--strict-mcp-config` drops the MCP server of a plugin of
  `--plugin-dir`: `mcp_servers` of `init` was empty for a plugin whose
  `.mcp.json` names one.
- Without `--strict-mcp-config`, the MCP server of that plugin comes as
  `plugin:<plugin>:<server>`, and so do the MCP connectors of the
  person's claude.ai account (5 of them, `source: claudeai`). The
  person's own servers of `~/.claude.json` stay out under
  `--setting-sources project`. So `--strict-mcp-config` stays.
- `--mcp-config` refuses the shape of a plugin's `.mcp.json` with no
  `mcpServers` key: "mcpServers: Invalid input: expected record". The
  Servo wraps it.
- `--add-dir <dir>` loads the skills of `<dir>/.claude/skills` with no
  prefix, and also reads `<dir>/.claude/settings.json`: an added home
  folder turned on the plugins of the person's settings. So the folder
  of `--add-dir` must be one that the Servo makes, with skills only. A
  skill there that is a symbolic link to a folder elsewhere loads as
  `<name>`.
- The tools of the MCP server `plugin:<plugin>:<server>` of a plugin are
  named `mcp__plugin_<plugin>_<server>__<tool>`, the names that a server
  of `--mcp-config` named `plugin_<plugin>_<server>` gets.
- A `.claude/settings.json` of the folder of the session with
  `enabledPlugins` that turns on a plugin of the person's install loads
  that plugin, under the same flags. `--settings` with
  `"enabledPlugins":{}` does not stop it; `--settings` that sets the
  same plugin to `false` does.
- With `--setting-sources user,project`, the session got the person's 19
  plugins and 16 `SessionStart` hooks on the plan login
  (`apiKeySource: none`): the way that the owner did not take.

## Intent

The person decides, inside Magos, which skills and plugins each session
gets, and sees each one before it reaches a session. A session gets
nothing else: not the person's install of the harness, and not a newer
version that the person did not see. In M1 the first use is craft in the
Claude Code sessions of the development of Magos itself, so that #13 and
#17 can run.

## Goals

- The core keeps a library: each item is a link (a git URL, and a path
  inside it), a commit and a name, connected to one workspace or one
  project. A client adds an item, changes its commit, and removes it.
  The welcome lists the items of each workspace and project.
- A client asks a Servo, through the core, what a link holds at the head
  of its default branch, or at a branch, a tag or a commit that the
  person names: its commit, its kind, its name, its skills,
  commands and agents, its hooks with their commands, its MCP servers
  with their commands, and its files. With an older commit, the answer
  also holds the diff from that commit.
- A dispatch takes the items of its project and of its workspace, and
  the session gets exactly those, at their commits. The log keeps them
  in the `dispatched` entry, so the same `start` goes again after a
  reconnect.
- The Servo fetches each commit once, and checks it: a session runs only
  on the tree of the pinned commit.
- A Claude Code session gets a plugin with `--plugin-dir`, a lone skill
  with no prefix, and the MCP servers of its plugins, and still nothing
  of the person's own setup: also no plugin of the person's install that
  the settings of its checkout turn on.
- A Servo of an older build, which does not know the items, gets no
  dispatch that has items, and no inspection.

## Non-goals

- The screens: the sheet that adds from a link and shows what is
  inside, the list on the settings page, the update with its diff. They
  are the next pull request, after the page of #37.
- Codex: #133. A Codex session skips the items of its `start`, with a
  line in the log of the Servo.
- A check of the source for a newer version on its own, as on a timer:
  the app asks when it shows the list.
- An MCP server that is not inside a plugin, a prompt, the memory and
  the model of a session (#39, #34, #101).
- The items of one agent: an agent has no library of its own before
  #39.
- A source that is not git, as a zip of `--plugin-url`.

## Anti-goals

- A session that gets something that the person did not see: a newer
  commit, a moved tag, a branch head, or a file that an earlier session
  changed. The core stores a full commit id, and each session gets a new
  tree of that commit from the objects of git, which git checks by
  their hashes.
- Anything of the person's own install of the harness in a session: a
  plugin, a skill, a hook, an MCP server, a connector of the account.
- A link that runs a command on the Servo: an `ext::` transport, a
  local path, a URL that git reads as an option.
- A session that starts without an item that its place has, with no
  word: a failed fetch ends the session as failed, with the reason.
- A name of a service or a skill in the code (PDR 0027): a link is any
  git URL, and Magos reads only the standard files of a plugin and of
  an Agent Skill.

## Constraints

- Protocol v1: each new field is optional, each new message kind is
  skipped by an older peer, and a message that misses a required field
  is refused (ADR 0003, #127). The Swift types are generated from the
  same schema (ADR 0004), so `make check-mac` and the signoff run.
- The core and the Servo know each other only through the protocol
  (I-1, I-2). Magos never reads or passes a login (I-4): git uses the
  person's own credentials on the Servo, and Magos reads none of them.
- The Servo runs as the person, under launchd, with the login `PATH`
  from its first harness process (ADR 0012).
- #37 is in progress on the same files: `workspaces.go`,
  `store_workspaces.go` and `schema.json`. New code goes into files of
  its own, so the two branches meet in few lines.
- A message is at most 16 MiB (ADR 0003).

## Approaches

1. **The Servo fetches and reads a link; the core keeps the library**
   (chosen). The inspection is a request that the core forwards to a
   Servo, as a fetch is. The Servo that runs the sessions holds the
   person's git credentials, so a private link works; the same fetch
   fills the cache that a session uses. #37 decided the same for a
   repository: the Servo clones it.
2. **The core fetches and reads a link, and sends the files to the
   Servo.** Dropped: a core on a server (#21) has no git credentials of
   the person, and the files of each item would travel from the core to
   each Servo through the protocol.
3. **The core keeps only the links, and the Servo takes the head at each
   start.** Dropped: a session would get a version that the person did
   not see, against the pin.

For the MCP servers of a plugin:

1. **`--strict-mcp-config` stays, and the Servo passes the servers of
   its plugins in `--mcp-config`** (chosen).
2. **No `--strict-mcp-config`.** Dropped: the connectors of the person's
   claude.ai account come into the session (*Checked*).

For a lone skill:

1. **A folder of the Servo with `.claude/skills/<name>`, through
   `--add-dir`** (chosen): the skill keeps its own name, as the person
   calls it in a terminal.
2. **A plugin that the Servo makes around it.** Dropped: each skill
   would be called `<name>:<name>`.

## The design

### The protocol

New types and fields, all optional where they extend a type:

- `Extension`: `{id: uuid, source: string, path: string?, commit:
  string, name: string}`. `source` is a git URL; `path` a folder inside
  the repository, with no `.` or `..` part, `/` between parts, none at
  either end; `commit` a full commit id, 40 or 64 hex digits in lower
  case; `name` the label that the person saw, from the inspection. The
  Servo never makes a path or a flag from `name`: it takes the names of
  a plugin and of a skill from the tree.
- `Hello.extensions: bool?`: a Servo of this build sends `true`. It
  gives a session the items of its `start`, and answers `inspect`.
- `Workspace.extensions: [Extension]?` and `Project.extensions:
  [Extension]?`: the live items of each, in the order of the adds. A
  core of this build always sends the list, `[]` for none.
- `Dispatched.extensions: [Extension]?` and `Start.extensions:
  [Extension]?`: what the session gets, project's first. None for a
  session with no item.
- Client commands, each answered by one `result`:
  - `addExtension {id, workspace?, project?, source, path?, commit,
    name}`: exactly one of `workspace` and `project`. The id of the
    command is the id of the item, as for `addGrant`.
  - `pinExtension {id, extension, commit}`: the item gets that commit.
  - `removeExtension {id, extension}`.
- `inspect {id, source, path?, ref?, from?, servo?}`: from a client to
  the core, and, with a new id and no `servo`, from the core to a Servo.
  `ref` is a branch, a tag or a commit id, and with none the head of
  the default branch; `from` is the pinned commit of an update.
- `inspected {id, commit?, kind?, name?, description?, version?,
  skills: [Skill]?, commands: [string]?, agents: [string]?, hooks:
  [Hook]?, servers: [Server]?, files: [ExtensionFile]?, diff: string?,
  diffCut: bool?, error: string?}`: from the Servo to the core, and
  from the core to the client, before the `result` of the `inspect`.
  `kind` is `plugin` or `skill`.
  - `Skill {name, description, tools: [string]?}`: `tools` is the
    `allowed-tools` of its frontmatter.
  - `Hook {event, command}`: one entry for each command hook.
  - `Server {name, command}`: the command line of an MCP server, or its
    URL.
  - `ExtensionFile {path, size, executable}`.

`samples.jsonl` gets a line of each new message, and `refused.jsonl` a
line for each new required field.

### The core

- A migration adds the table `extensions`, beside `grants` and in its
  shape: an id, a workspace or a project (exactly one), the source, the
  path (`''` for none), the commit, the name, and `removed`. A unique
  index keeps one live item of a source and a path for each workspace
  and each project. A removed item stays as a row, so a late resend of
  its add does not bring it back, as for a grant.
- `manage` takes the three commands. The checks are at this edge:
  - `source`: at most 2,048 characters, no space and no control
    character, and `https://`, `ssh://` or the `user@host:path` form of
    scp; no other scheme.
  - `path`, `commit` and `name` as above; `name` through `cleanName`.
  - the workspace or the project exists (`missingOwner`).
  - an add with the id of an item: `alreadyDone`; a second live item of
    the same source and path in the same place: refused.
  - a pin or a remove of an item that does not exist, or that was
    removed: refused. A pin of the commit that the item has: done.
- `check` of a `dispatch` reads the live items of the project and of
  its workspace, the project's first; an item of the workspace with the
  source and the path of an item of the project is left out. They go
  into `Dispatched.extensions`, and `forwardOf` copies them into
  `Start.extensions`. A dispatch with items to a Servo whose hello had
  no `extensions` is refused: that Servo would start the session with
  none of them.
- `inspect`: the core picks the Servo as a dispatch does (`pick`),
  forwards the request with an id of its own, and passes the
  `inspected` of the Servo to the client with the client's id, then
  `result` `done`, or `unavailable` with the error of the Servo. It
  keeps no state of it but the waiting request, in the same map and on
  the same rules as a fetch: it ends at the answer, at the close of the
  Servo, and at the close of the client. A Servo that is not connected,
  or whose hello had no `extensions`: `unavailable`.
- No live update, as for grants (ADR 0009): a client sees a change of
  another client at its next welcome.

### The Servo: fetches

The Servo keeps, under `<data>/extensions`:

- `sources/<key>.git`: a bare mirror of each source, `<key>` the
  SHA-256 of the source in hex.
- `sessions/<session>`: the trees of the items of one session, and its
  folder of `--add-dir`. The Servo removes it when the session ends.
- `inspect/<id>`: the tree of one inspection, removed after its answer.

Git runs as the person's own `git`, on the login `PATH`, with:

- `GIT_ALLOW_PROTOCOL=https:ssh`, so `ext::`, `file` and a local path
  fail; a test seam lets `file` in for the tests.
- `GIT_TERMINAL_PROMPT=0`, so a link that wants a password fails at once
  instead of waiting.
- `--` before the source, so a source that starts with `-` is no
  option.
- a limit of 2 minutes for each run of git.
- one lock for each source: two sessions that need the same mirror do
  not run git on it at once.

The fetch of an item: when the mirror lacks the commit, `git fetch`
into the mirror (a `git clone --mirror` the first time). `git cat-file
-t <commit>` must say `commit`: a commit id that names a tree or a blob
is refused. Then `git archive <commit> <path>` writes the tree into the
folder of the session. Each session gets a new tree: a session runs
with full access, and a file of a tree that it changed must not reach
the next session. The tree holds no `.git`. A plugin that writes into
its own folder writes again in each session.

### The Servo: the inspection

An `inspect` runs in a goroutine of its own, as a fetch does, and ends
with the connection. The Servo fetches the mirror, takes the commit of
`HEAD` of the mirror (the default branch of the source), or
`<ref>^{commit}` for a `ref`, writes its tree, and reads it:

- `kind`: `plugin` when the tree has `.claude-plugin/plugin.json`;
  `skill` when it has `SKILL.md`; else an `inspected` with only `error`.
- a plugin: its name, description and version from `plugin.json`; its
  skills from `skills/*/SKILL.md`; its commands from `commands/*.md`;
  its agents from `agents/*.md`; its hooks from `hooks/hooks.json` and
  the `hooks` of `plugin.json`; its MCP servers from `.mcp.json` and the
  `mcpServers` of `plugin.json`, in either shape (with or without the
  `mcpServers` key, inline or as a path).
- a skill: its name, description and `allowed-tools` from the
  frontmatter of `SKILL.md`.
- the files: each regular file of the tree, with its size and its
  executable bit; a symbolic link is listed as a file of size 0 and
  never followed out of the tree.
- with `from`: the output of `git diff --no-color <from> <commit> --
  <path>`, cut at 4 MiB, with `diffCut` when cut. A `from` that the
  mirror does not have, or that is no commit, is an `error`.

### The Servo: the start of a session

Before the harness starts, `runProcess` asks the adapter for the
flags of the session's items, and the adapter of Claude Code gets the
trees first:

- each item is fetched as above; a fetch that fails ends the session as
  failed, with the name of the item and the error of git;
- a tree of kind `plugin` gives `--plugin-dir <tree>`;
- a tree of kind `skill` gets a link `.claude/skills/<name>` to it in
  the session's folder of `--add-dir`, and the session gets `--add-dir`
  once. `<name>` is the `name` of the frontmatter of its `SKILL.md`,
  which must be the name of an Agent Skill: lower-case letters, digits
  and hyphens, at most 64;
- the MCP servers of its plugins go into one `--mcp-config` JSON, each
  under the name `plugin_<plugin>_<server>`, so its tools keep the names
  that Claude Code gives the servers of a plugin, with
  `${CLAUDE_PLUGIN_ROOT}` replaced by the path of the tree; `<plugin>`
  is the `name` of its `plugin.json`, in the same form as a skill's;
- a tree with neither `plugin.json` nor `SKILL.md`, a name of the wrong
  form, or two plugins or two skills of the same name, end the session
  as failed, with the reason;
- each plugin that `enabledPlugins` of `.claude/settings.json` of the
  checkout turns on goes into `--settings` as `false`, beside
  `autoMemoryEnabled`: it would come from the person's install. The
  rest of the checkout's setup stays, as ADR 0012 has it.

The isolation flags stay as they are (ADR 0012). The adapter of Codex
logs that it skips the items, until #133.

### Tests

- Protocol: the samples and the refused lines of the new messages, the
  Go and the Swift decoders.
- The core: the three commands with their refusals and their resends;
  the welcome with the items; a dispatch in a project and in a
  workspace, with the project's item first and the workspace's twin
  left out; `Dispatched.extensions` read back from the store into the
  `start` of `forwardOf`; a dispatch with items and an `inspect` to a
  Servo with no `extensions` in its hello, refused; an `inspect`
  forwarded, answered, and ended by the close of the Servo and of the
  client.
- The Servo, on a git repository that the test makes in a temp folder,
  through the seam that lets `file` in: the inspection of a plugin and
  of a skill, at the head and at a tag; the diff, and the cut; a new
  tree for each session, and its folder gone at the end; a source with `ext::`, a local
  path and a leading `-`, refused; a commit that is not in the source,
  a fetch failure, and a tree of neither kind, each ending the session
  as failed; the command line of Claude Code with a plugin, a skill and
  an MCP server, and with a plugin that the checkout's settings turn
  on, through the mock of `starter`.
- The recordings of `TestClaudeCases` stay: a session with no item has
  the same command line.

## How we know it works

- `make check` passes, and `make signoff` on the Mac.
- By hand, once, on the owner's Mac: a test client adds craft from its
  public link to the workspace of the project of Magos, at the commit of
  its last release, and dispatches a Claude Code session in the checkout
  of Magos. The `init` line of that session lists `craft` and its
  skills, `craft:` skills run, and no plugin, skill or MCP server of the
  person's own install is in it. Then #13 runs the Codex step of a craft
  review from that session.

## Docs

- A new ADR, "The Servo fetches the skills and plugins of a session from
  their links, and the core keeps the library", for the approaches
  above, the cache, the checks of a source and the flags.
- ADR 0012: the Claude Code part gets the flags of the items, and the
  plugins of the checkout's settings turned off; its *Consequences*
  ("a plugin that its settings turn on from the person's install")
  and its *Context* ("Each Servo reports what is on its computer, and Magos
  picks what a session gets (#94)") and its *Consequences* ("Until #94
  a Claude Code session has no plugin") change; the Codex line "Which
  parts a session gets is #94's" names #133.
- ADR 0009: the table `extensions` beside the others, by a link to the
  new ADR.
- `docs/ARCHITECTURE.md`: the codemap of the new files, the
  `extensions` folder of the Servo's data, and the bird's-eye view of a
  Claude Code session with the items of its place.
- `packages/protocol`: the samples and the refused lines.

## Left to the builder

- The names of the files: the core's library beside `workspaces.go` in
  files of its own; the Servo's fetch, inspection and flags beside
  `claude.go`.
- The reader of a frontmatter: `go.yaml.in/yaml/v3` is already in the
  module graph, so a direct require of it adds no new module.
- How the waiting `inspect` shares the map of the fetches.
- The text of each refusal and each failure.
