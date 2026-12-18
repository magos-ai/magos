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
  `start`; the Servo fetches each commit, and gives a plugin with
  `--plugin-dir` and a lone skill through a folder of `--add-dir`. The
  review of this design changed how the MCP servers of a plugin come
  (*The calls made in the review of this design*).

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
  `--setting-sources project`.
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
- With `"disableClaudeAiConnectors":true` in `--settings` and no
  `--strict-mcp-config`, the MCP server of a plugin of `--plugin-dir`
  comes as `plugin:<plugin>:<server>`, and no connector of the claude.ai
  account comes. A server of the local scope of `~/.claude.json` for the
  folder of the session, added for the check and removed after it,
  stayed out under `--setting-sources project`.
- The `init` line names the source of each MCP server (`claudeai` for a
  connector of the account) and of each plugin, so the Servo can see
  what the session loaded.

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
  project. A client adds an item, adds it again at another commit to
  update it, and removes it. The welcome lists the items of each
  workspace and project.
- A client asks a Servo, through the core, what a link holds at the head
  of its default branch, or at a branch, a tag or a commit that the
  person names: its commit, its kind, its name, each part that Claude
  Code loads from it, each command that it runs, and its files. With an
  older commit, the answer also holds the diff from that commit.
- A dispatch takes the items of its project and of its workspace, and
  the session gets exactly those, at their commits. The `dispatched`
  entry keeps them, as `forwardOf` makes `start` from that entry alone,
  and the resume of #14 will read them there.
- A session runs only on a tree of the pinned commit, new for each
  session.
- A Claude Code session gets a plugin with `--plugin-dir`, with its
  skills, hooks and MCP servers, and a lone skill with no prefix, and
  still nothing of the person's own setup: no connector of the account,
  and no plugin of the person's install that the settings of its
  checkout turn on.
- A Servo of an older build, which does not know the items, gets no
  dispatch that has items, and no inspection.

## Non-goals

- The screens: the sheet that adds from a link and shows what is
  inside, the list on the settings page, the update with its diff. They
  are the next pull request, after the page of #37.
- Codex: #133. A Codex session of this build gets no items, as its
  Servo says in its hello.
- A check of the source for a newer version on its own, as on a timer:
  the app asks when it shows the list.
- An MCP server that is not inside a plugin, a prompt, the memory and
  the model of a session (#39, #34, #101).
- The items of one agent: an agent has no library of its own before
  #39.
- A source that is not git, as a zip of `--plugin-url`.
- A second send of a `start`: a start goes once (ADR 0003), and the
  resume is #14.

## Anti-goals

- A session that gets something that the person did not see: a newer
  commit, a moved tag, a branch head, or a file that an earlier session
  changed. The core stores a full commit id, and each session gets a new
  tree of that commit from the objects of git, which git checks by
  their hashes.
- Anything of the person's own install of the harness in a session: a
  plugin, a skill, a hook, an MCP server, a connector of the account.
- A link that runs a command on the Servo: an `ext::` transport, a
  local path, a URL, a ref or a commit that git reads as an option.
- A login in the library: a link with a user and a password, or a
  token, would go into `core.db`, each welcome and the log.
- A session that starts without an item that its place has, with no
  word: a failed fetch ends the session as failed, with the reason.
- A name of a service or a skill in the code (PDR 0027): a link is any
  git URL, and Magos reads only the standard files of a plugin and of
  an Agent Skill.

## Constraints

- Protocol v1: each new field is optional, each new message kind is
  skipped by an older peer, and a message that misses a required field
  is refused (ADR 0003, #127). ADR 0003 raises the version for a change
  that an older side reads wrong: the core sends the items only to a
  Servo that names the harness in its hello, so no older Servo reads
  them. The Swift types are generated from the same schema (ADR 0004),
  so `make check-mac` and the signoff run.
- The core and the Servo know each other only through the protocol
  (I-1, I-2). Magos never reads or passes a login (I-4): git uses the
  person's own credentials on the Servo, and Magos reads none of them.
- The Servo runs as the person, under launchd (ADR 0012).
- #37 is in progress on the same files: `workspaces.go`,
  `store_workspaces.go`, `schema.json`, `forwardOf`, the map of the
  fetches, and git on the Servo with the login `PATH`. New code goes
  into files of its own, and the git runner of the Servo knows no
  caller: the protocols that it lets in are a field of it. The branch
  that merges second rebases on the runner of the first, and keeps
  one.
- A message is at most 16 MiB (ADR 0003).
- The files of a data folder have the mode 0600 (ADR 0015). A tree
  keeps the executable bit of a script, and git writes its own objects:
  the rule gets that exception, inside the folder that only the person
  can open.

## Approaches

1. **The Servo fetches and reads a link; the core keeps the library**
   (chosen). The inspection is a request that the core forwards to a
   Servo, as a fetch is. The Servo that runs the sessions holds the
   person's git credentials, so a private link works; the same fetch
   fills the mirror that a session uses. #37 decided the same for a
   repository: the Servo clones it.
2. **The core fetches and reads a link, and sends the files to the
   Servo.** Dropped: a core on a server (#21) has no git credentials of
   the person, and the files of each item would travel from the core to
   each Servo through the protocol.
3. **The core keeps only the links, and the Servo takes the head at each
   start.** Dropped: a session would get a version that the person did
   not see, against the pin.

For the MCP servers of a plugin:

1. **No `--strict-mcp-config`, and `"disableClaudeAiConnectors":true`
   in `--settings`** (chosen). Claude Code loads the servers of a plugin
   itself, with each variable and form that it knows
   (`${CLAUDE_PLUGIN_DATA}`, `${user_config.*}`, a bundle). Under
   `--setting-sources project`, the servers of the user and the local
   scope stay out (*Checked*). The checkout's own `.mcp.json` can load:
   it is what the repository gives any agent in it (PDR 0005).
2. **`--strict-mcp-config` stays, and the Servo passes the servers of its
   plugins in `--mcp-config`.** Dropped: the Servo would copy the loader
   of Claude Code, which resolves more than `${CLAUDE_PLUGIN_ROOT}`, and
   that copy drifts with each release.
3. **No `--strict-mcp-config`, and nothing else.** Dropped: the
   connectors of the person's claude.ai account come into the session.

For a lone skill:

1. **A folder of the Servo with `.claude/skills/<name>`, through
   `--add-dir`** (chosen): the skill keeps its own name, as the person
   calls it in a terminal.
2. **A plugin that the Servo makes around it.** Dropped: each skill
   would be called `<name>:<name>`.

For an update:

1. **An add at the new commit takes the place of the live item of the
   same source and path** (chosen). A row never changes, and a late
   resend of an older add gets `alreadyDone` by its id, so it cannot
   take back a newer commit.
2. **A command that changes the commit of an item.** Dropped: a late
   resend of an older change would set an older commit again, unless
   the core kept the ids of those commands too.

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
- `Hello.extensions: [string]?`: the harnesses to which this Servo gives
  the items of a `start`. A Servo of this build sends `["claude"]`; #133
  adds `codex`. A Servo that sends the field, even `[]`, answers
  `inspect`.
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
  - `removeExtension {id, extension}`.
- `inspect {id, source, path?, ref?, from?, servo?}`: from a client to
  the core, and, with a new id and no `servo`, from the core to a Servo.
  `ref` is a branch, a tag or a commit id, and with none the head of
  the default branch; `from` is the pinned commit of an update.
- `inspected {id, commit?, kind?, name?, description?, version?, skills:
  [Skill]?, commands: [string]?, agents: [string]?, hooks: [Hook]?,
  servers: [Server]?, lsp: [Server]?, other: [string]?, files:
  [ExtensionFile]?, filesCut: bool?, diff: string?, diffCut: bool?,
  error: string?}`: from the Servo to the core, and from the core to
  the client, before the `result` of the `inspect`. `kind` is a string,
  `plugin` or `skill`, not an enum, so a later kind does not break an
  older decoder (ADR 0003).
  - `Skill {name, description, tools: [string]?}`: `tools` is the
    `allowed-tools` of its frontmatter.
  - `Hook {event, type, run}`: one entry for each hook of any type;
    `run` is its command, its URL or its prompt.
  - `Server {name, run}`: the command line of a server, or its URL.
  - `other`: each key of `plugin.json` that the inspection does not
    read, so that the person sees that there is more.
  - `ExtensionFile {path, size, executable, link: string?}`: `link` is
    the target of a symbolic link.

`samples.jsonl` gets a line of each new message, and `refused.jsonl` a
line for each new required field.

### The core

- A migration adds the table `extensions`, beside `grants` and in its
  shape: an id, a workspace or a project (exactly one), the source, the
  path (`''` for none), the commit, the name, and `removed`. A unique
  index keeps one live item of a source and a path for each workspace
  and each project. A removed item stays as a row, so a late resend of
  its add does not bring it back, as for a grant.
- `manage` takes the two commands. The checks are at this edge:
  - `source`: at most 2,048 characters, no space and no control
    character; `https://` with no user or password, `ssh://` with no
    password, or the `user@host:path` form of scp; no other scheme, and
    no `-` first.
  - `path`, `commit` and `name` as above; `name` through `cleanName`.
  - the workspace or the project exists (`missingOwner`).
  - an add with the id of an item: `alreadyDone`. An add of the source
    and the path of a live item of the same place removes that item and
    adds the new one, in one transaction.
  - a remove of an item that was removed: `alreadyDone`, as for a
    grant; of an item that does not exist: refused.
- `check` of a `dispatch` reads the live items of the project and of
  its workspace, the project's first; an item of the workspace with the
  source and the path of an item of the project is left out. Then, by
  the hello of the picked Servo:
  - it names the harness: the items go into `Dispatched.extensions`,
    and `forwardOf` copies them into `Start.extensions`;
  - it has the field, but not the harness: no items, as that Servo runs
    the harness with its own setup until it can take them (#133);
  - it has no field, an older build: a dispatch with items is refused,
    as that Servo would start the session with none of them and no
    word.
- `inspect`: the core picks the Servo as a dispatch does (`pick`),
  forwards the request with an id of its own, and passes the
  `inspected` of the Servo to the client with the client's id, then
  `result` `done`, or `unavailable` with the error of the Servo. It
  keeps no state of it but the waiting request, in the same map and on
  the same rules as a fetch, with its kind, so that a `part` for an
  inspection is dropped: it ends at the answer, at the close of the
  Servo, and at the close of the client. A Servo that is not connected,
  or whose hello had no `extensions`: `unavailable`.
- No live update, as for grants (ADR 0009): a client sees a change of
  another client at its next welcome.

### The Servo: fetches

The Servo keeps, under `<data>/extensions`:

- `sources/<key>.git`: a bare mirror of each source, `<key>` the
  SHA-256 of the source in hex, with `gc.auto=0`, so a pinned commit
  that a force push left with no ref stays.
- `sessions/<session>/<item id>`: the tree of an item of one session,
  and `sessions/<session>/skills`, its folder of `--add-dir`. The paths
  are the same at each start of the session, for the resume of #14. The
  Servo removes the folder of a session when the session ends.
- `inspect/<id>`: the tree of one inspection, removed after its answer.

At its start the Servo removes what `sessions/` and `inspect/` hold: a
Servo that was killed left them.

Git runs as the person's own `git` on the login `PATH`. The Servo takes
that `PATH` once, before its first harness or its first git, whichever
comes first: an inspection can come before any session. Each run of
git gets:

- `GIT_ALLOW_PROTOCOL=https:ssh`, so `ext::`, `file` and a local path
  fail; a test seam lets `file` in for the tests.
- `GIT_TERMINAL_PROMPT=0`, so a link that wants a password fails at once
  instead of waiting.
- `--` before the source, and `--end-of-options` before a ref or a
  commit; a ref that starts with `-` or holds a space or a control
  character is refused before git.
- a limit of 2 minutes.
- one lock for each source: two sessions that need the same mirror do
  not run git on it at once.

The fetch of an item: when the mirror lacks the commit, `git fetch`
into the mirror (a `git clone --mirror` the first time). `git cat-file
-t <commit>` must say `commit`: a commit id that names a tree or a blob
is refused. Then `git archive <commit>:<path>` streams the folder as the
root of the tree, and the
Servo writes it with `archive/tar` of the standard library: a folder
0700, a file 0600, or 0700 when git marks it executable; a symbolic link
whose target leaves the tree is refused. Each session gets a new tree:
a session runs with full access, and a file of a tree that it changed
must not reach the next session. The tree holds no `.git`. A plugin that
writes into its own folder writes again in each session.

Change of the build: the Servo writes the tree from `git ls-tree -r -t
-z --long` and `git cat-file --batch`, not from `git archive`: `git
archive` applies `.gitattributes`, as `export-subst`, `export-ignore`,
`eol` and filters, and git 2.39 cannot turn that off. It reads the list
of `ls-tree` as it comes, and checks all of it before it writes a file.
It refuses a tree with a path part that is `.git` in any case, also
after the code points that HFS+ drops are removed (`the tree holds .git
at <path>`), a tree of more than 100,000 entries (`the tree has more
than 100000 entries`), a tree of more than 1 GiB of files (`the tree
has more than 1 GiB of files`), a path of more than 64 parts (`the tree
has a path deeper than 64 folders`) or 1,024 bytes (`the tree has a
path longer than 1024 bytes`), a tree of more than 16 MiB of paths
(`the tree has more than 16 MiB of names`), and a folder that git takes
for a bare repository, the root too: a `HEAD` that is not a folder, with
`objects` and `refs` or with `commondir`, in any case (`the tree holds a
git repository at <path>`). It ends git as soon as a limit is passed.
The core refuses the path of an item with a `.git` part, in any case and
with the code points that HFS+ drops (`the path is not a folder inside the
repository`), and the Servo does too (`the tree holds .git at <path>`). It reads a `SKILL.md` frontmatter from its first
64 KiB (`SKILL.md has no frontmatter in its first 64 KiB`), as YAML nodes,
with no alias expanded past one level, refuses a repeated key in it
(`SKILL.md repeats the key <key>`), and refuses a manifest of more than
1 MiB (`<path> is larger than 1 MiB`) and a read of a tree past 32 MiB in
all, with at least 256 bytes for each operation of the file system (`the
tree has more than 32 MiB to read`). An error
text that goes to the core is at most 4,096 bytes, cut with `…`, and
quotes at most 64 characters of a name of the tree.

### The Servo: the inspection

An `inspect` runs in a goroutine of its own, as a fetch does, and ends
with the connection. The Servo fetches the mirror, takes the commit of
`HEAD` of the mirror (the default branch of the source), or
`<ref>^{commit}` for a `ref`, writes its tree, and reads it:

- the checks of a start, with the same writer of the tree: a link out
  of the tree, a name of the wrong form, or a tree of neither kind is
  an `inspected` with only `error`, so the person never adds an item
  that each session would refuse.
- `kind`: `plugin` when the tree has `.claude-plugin/plugin.json`;
  `skill` when it has `SKILL.md`.
- a plugin: its name, description and version from `plugin.json`; its
  skills, commands, agents, hooks, MCP servers and language servers from
  their default places and from each path or inline value that
  `plugin.json` gives for them (`skills`, `commands`, `agents`, `hooks`,
  `mcpServers`, `lspServers`, and `hooks/hooks.json`, `.mcp.json` and
  `.lsp.json`); each other key of `plugin.json` goes into `other`.
- a skill: its name, description and `allowed-tools` from the
  frontmatter of `SKILL.md`.
- the files: each file of the tree, with its size and its executable
  bit, and each symbolic link with its target; at most 10,000, with
  `filesCut` past them.
- with `from`: the output of `git diff --no-color <from> <commit> --
  <path>`, cut at 4 MiB, with `diffCut` when cut. A `from` that the
  mirror does not have, or that is no commit, is an `error`.

### The Servo: the start of a session

`runProcess` gets the trees of the session's items before the harness
starts, for any harness that the hello names, and gives them to the
adapter with the `start`; the command of the adapter can then fail. A
fetch that fails ends the session as failed, with the name of the item
and the error of git. The adapter of Claude Code:

- gives `--plugin-dir <tree>` for a tree of kind `plugin`;
- links a tree of kind `skill` as `.claude/skills/<name>` in the
  session's folder of `--add-dir`, and gives `--add-dir` once. `<name>`
  is the `name` of the frontmatter of its `SKILL.md`, which must be the
  name of an Agent Skill: lower-case letters, digits and hyphens, at
  most 64;
- ends the session as failed, with the reason, for a tree with neither
  `plugin.json` nor `SKILL.md`, a name of the wrong form, or two plugins
  or two skills of the same name;
- drops `--strict-mcp-config`, and gives `--settings` with
  `"autoMemoryEnabled":false`, `"disableClaudeAiConnectors":true`, and
  `false` for each plugin that `enabledPlugins` of `.claude/settings.json`
  of the checkout turns on: it would come from the person's install.
  The rest of the checkout's setup stays, as ADR 0012 has it: its
  `CLAUDE.md`, its skills, its hooks and its `.mcp.json`.

A session with no item has these flags too: the isolation does not
depend on the items.

The `init` line of the session is the proof. When a plugin that the
Servo passed is not in its `plugins`, or one of its `mcp_servers` has
the source `claudeai`, the Servo stops the session as failed, with the
reason: a plugin that Claude Code did not load, or a Claude Code that
does not know `disableClaudeAiConnectors`.

Change of the build: the check has three cases, in this order. A plugin
that the Servo passed is missing (`Claude Code did not load the plugin
<name>`). A plugin whose source ends in neither `@inline` nor
`@builtin`, so it comes from the computer (`Claude Code gave the session
the plugin <name> of this computer: update Claude Code`). A server with
the source `claudeai`. A probe of Claude Code 2.1.352 with the flags of
Magos in an empty folder listed only the plugins of Claude Code itself,
each `<name>@builtin`, no claude.ai server, and no plugin of the account
or of the person's install.

### Tests

- Protocol: the samples and the refused lines of the new messages, the
  Go and the Swift decoders.
- The core: the two commands with their refusals and their resends, an
  add that takes the place of an item, a remove of a removed item, and
  a source with a user, a password or a scheme that is not allowed; the
  welcome with the items; a dispatch in a project and in a workspace,
  with the project's item first and the workspace's twin left out;
  `Dispatched.extensions` read back from the store into the `start` of
  `forwardOf`; the three cases of the hello at a dispatch; an `inspect`
  to a Servo with no field, `unavailable`; an `inspect` forwarded,
  answered, and ended by the close of the Servo and of the client.
- The Servo, on a git repository that the test makes in a temp folder,
  through the seam that lets `file` in: the inspection of a plugin, with
  parts at its default places and at the paths of its `plugin.json`, and
  of a skill, at the head and at a tag; the diff, and the cut; a new
  tree for each session, its modes, a link out of the tree refused, and
  its folder gone at the end and at the start of the Servo; a source
  with `ext::`, a local path and a leading `-`, and a ref with a leading
  `-`, refused; a commit that is not in the source, a fetch failure, and
  a tree of neither kind, each ending the session as failed; an
  inspection of a tree that a start would refuse, an `error`; an `init`
  line with no plugin that the Servo passed, and one with a server of
  the source `claudeai`, each stopping the session as failed; the command
  line of Claude Code with a plugin and a skill, and with a plugin that
  the checkout's settings turn on, through the mock of `starter`.
- `TestTwoProcesses` (I-3) lists the files of the Servo's folder: it
  gets `extensions`.
- The recordings of `TestClaudeCases`: the command line changes for
  every session (`--strict-mcp-config` goes, the settings grow), so the
  replay and its check of the command line change with it; the lines of
  Claude Code do not, so no new recording.

## How we know it works

- `make check` passes, and `make signoff` on the Mac.
- By hand, once, on the owner's Mac, with JSON lines into the socket of
  the core (`magos.sock`), as a client: a `hello`, an `inspect` of craft
  from its public link at the tag of its last release, an
  `addExtension` at that commit to the workspace of the project of
  Magos, and a `dispatch` of a Claude Code session in the checkout of
  Magos. The `init` line of that session lists `craft` and its skills,
  `craft:` skills run, and no plugin, skill, MCP server or connector of
  the person's own setup is in
  it. Then #13 runs the Codex step of a craft review from that session.

## Docs

- A new ADR, "How a session gets the skills and plugins of Magos's
  library": the part that is the same for each harness. The library in
  the core and its commands, the update by a new add, the Servo that
  fetches and inspects, the mirror and a new tree for each session, the
  checks of a source, a ref and a tree, and the hello field.
- ADR 0012: the Claude Code part: the flags of the items,
  `--strict-mcp-config` dropped for `disableClaudeAiConnectors` (its old
  choice into *Options considered*), the plugins of the checkout's
  settings turned off, and the login `PATH` taken before the first git
  too. Its *Context* ("Each Servo reports what is on its computer, and
  Magos picks what a session gets (#94)") and its *Consequences* ("a
  plugin that its settings turn on from the person's install", "Until
  #94 a Claude Code session has no plugin") change; the Codex line
  "Which parts a session gets is #94's" names #133.
- ADR 0009: an update. The table `extensions` joins the tables beside
  the log, and the `dispatched` entry records the items.
- ADR 0003: the new commands and `inspect` with its outcomes, and why
  v1 holds.
- ADR 0011: `go.yaml.in/yaml/v3` for the frontmatter becomes a direct
  dependency.
- ADR 0015 and the data folders of `docs/ARCHITECTURE.md`: the modes of
  `extensions`.
- `docs/ARCHITECTURE.md`: the codemap of the new files, the
  `extensions` folder of the Servo's data, and the bird's-eye view of a
  Claude Code session with the items of its place.
- `packages/protocol`: the samples and the refused lines.

## Left to the builder

- The names of the files: the core's library beside `workspaces.go` in
  files of its own; the Servo's fetch and inspection in files of their
  own, the flags in `claude.go`.
- The reader of a frontmatter: `go.yaml.in/yaml/v3` is already in the
  module graph, so a direct require of it adds no new module.
- The text of each refusal and each failure.

## The calls made in the review of this design

Made by the author from the readers' questions (the builder check,
Fable, Codex and the second reader of the architecture), each within
the owner's decisions above:

- `name` is a label only; the Servo takes names from the tree.
- A new tree for each session, at a path that is the same at each
  start of it.
- `Hello.extensions` names harnesses, so a Servo of #94 without #133
  says that it gives Codex nothing.
- `inspect` takes a `ref`, so the person sees the release that is
  pinned.
- A plugin that the checkout's settings turn on is turned off: it comes
  from the person's install.
- An update is a new add; no command changes a commit.
- `--strict-mcp-config` goes, for `disableClaudeAiConnectors`.
- The inspection shows each part of a plugin that Claude Code loads,
  from its default place and from its manifest, and names the keys of
  the manifest that it does not read; it refuses nothing that it can
  show.
- A link with a login is refused.
- The Servo checks the `init` line of each session: a plugin of the
  items that did not load, or a connector of the account, stops it.
- The inspection makes the checks of a start, so an item that each
  session would refuse cannot be added.
- The git runner of the Servo knows no caller, for #37.
- The hand check needs no client of its own: JSON lines into the socket
  of the core.
