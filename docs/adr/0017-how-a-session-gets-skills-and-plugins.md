# 0017 How a session gets the skills and plugins of Magos's library

- Status: accepted
- Date: 2026-12-18

## Updates

- 2026-12-18 #94: Decision, *The library is in the core*. Was: "An item is a source (a git URL), a path in it, a full commit id and a name." and "`name` is only the label that the person saw: the Servo never makes a path or a flag from it, and reads the names from the tree."
- 2026-12-18 #94: Decision, *The Servo fetches and inspects*. Was: "The Servo answers `inspected`: the commit, the kind (`plugin` or `skill`), the name and each part that Claude Code loads, the files, and with `from` the diff from the pinned commit."; an inspection with no ref read the head of the default branch, and a client that named no Servo got the one of the dispatch rule.
- 2026-12-18 #94: Decision, *A dispatch records the items*. Was: "and leaves out an item of the workspace that has the source and the path of an item of the project."
- 2026-12-18 #94: Decision, *The app looks for new versions*, and Options considered. Was: no part on the checks of the app.
- 2026-12-18 #94: Confirmation. Was: "Tests in `apps/magos/internal/servo`: `git_test.go`, `tree_test.go`, `extensions_test.go` and `inspect_test.go` on a repository that a test makes", with no test of the app.
- 2026-12-24 #139: Decision, *The checks*. Was: "A stop ends the read.", with no time limit on the read of a tree and on the check of its links.
- 2026-12-24 #146: Decision, *The Servo fetches and inspects*, *A mirror and a new tree* and *The checks*, Options considered and Consequences. Was: "read by one `git cat-file --batch-check`" and "A full commit id that the mirror holds needs no fetch."; a mirror was a full clone, so it held each blob; each run of git had `GIT_ALLOW_PROTOCOL=https:ssh`, and a fetch could start the maintenance of git; the list of `ls-tree --long` gave the sizes with the names; and "With a path, the Servo also checks with `cat-file -t` that the path is a folder before the write, so a timeout never reads as a wrong pin."

## Context

Until #94 a Claude Code session of Magos got no plugin, no skill and no
MCP server, so craft did not work in it, and #13 and #17 waited. On
2026-12-18 the owner decided in the take-in of #94: nothing that the
person installed in a harness on the computer reaches a session of
Magos. Magos manages each harness, and its skills and plugins come from
a link that the person adds, pinned at a commit (PDR 0005, #38).

This part is the same for each harness. The flags of Claude Code are in
ADR 0012. Codex is #133. A Servo that runs the sessions holds the
person's git credentials, and a core on a server (#21) has none.

## Options considered

- The Servo fetches and reads a link, and the core keeps the library:
  chosen. The inspection is a request that the core forwards to a Servo,
  as a fetch is. The same fetch fills the mirror that a session uses.
- The core fetches and reads a link, and sends the files to the Servo:
  dropped. A core on a server has no git credentials of the person, and
  the files of each item would travel to each Servo through the
  protocol.
- The core keeps only the links, and the Servo takes the head at each
  start: dropped. A session would get a version that the person did not
  see, against the pin.
- A command that changes the commit of an item, to update it: dropped. A
  late resend of an older change would set the older commit again,
  unless the core kept the ids of those commands too.
- One tree of an item for all its sessions: dropped. A session runs with
  full access, and a file that it changed must reach no later session.
- A mirror that git cleans up by itself: dropped. A commit that a force
  push left with no ref would go, and the pin with it.
- The Servo copies the loader of MCP servers of Claude Code, for
  `--strict-mcp-config`: dropped. It resolves more than
  `${CLAUDE_PLUGIN_ROOT}`, and that copy would drift with each release
  (ADR 0012).
- A lone skill as a plugin that the Servo makes around it: dropped. Each
  skill would be called `<name>:<name>` (ADR 0012).
- An import of what is on the computer: dropped by the owner.
- An inspection with no ref reads the head of the default branch:
  dropped on 2026-12-18 (#94). A repository that marks its versions by
  tags keeps work between releases on that branch, and the person would
  get it (PDR 0005).
- An inspection that names no Servo takes the Servo of the dispatch
  rule: dropped on 2026-12-18 (#94). That rule refuses when two Servos
  are connected, and a read of a link needs only a Servo that can
  inspect, as the list of a connector needs only one.
- A dispatch leaves out an item of the workspace only by its source and
  path: dropped on 2026-12-18 (#94). The Servo refuses a session with
  two items of one kind and one name, so a fork of a plugin in a project
  with the original in its workspace would stop each session: a kind and
  a name count too, and the core refuses an add that would bring two.
- The app shares one file of cases of the order of versions with the
  Servo, as the fold does: dropped on 2026-12-18 (#94). The app only
  offers or does not offer an update by the order; each side tests the
  same cases in its own tests.
- Only the budget of 32 MiB and a stop bound the read of a tree: dropped
  on 2026-12-24 (#139). A chain of links in a tree of anybody makes that
  budget allow 15 to 20 minutes, with the lock of the source held.
- A new mirror is a full clone: dropped on 2026-12-24 (#146). For craft,
  with 1,356 files, it takes 15 to 36 s, and a clone with no blobs 5 to 8 s.
- Only the flag `--filter=blob:none` at the clone: dropped on 2026-12-24
  (#146). Git then fetches each blob by its own request: `ls-tree --long`
  of craft ran for more than 50 s, and one fetch of its blobs takes 8 s.
- A mirror with no `refs/pull`: dropped on 2026-12-24 (#146). With all its
  refs and no blobs, the clone of craft takes only the 5 to 8 s.
- One mirror for the two spellings of a source, with `.git` and with none:
  dropped on 2026-12-24 (#146). It saves one clone, of 5 to 8 s for craft.

## Decision

We will keep a library in the core and let the Servo fetch it.

- **The library is in the core.** A table `extensions` (ADR 0009) holds
  the items of each workspace and each project. An item is a source (a
  git URL), a path in it, a full commit id, a name, and the ref and the
  kind that its inspection gave: the full name of the branch or the tag
  that the Servo read, none for a commit, and `plugin` or `skill`: the
  core refuses another kind. A
  client sends `addExtension` and `removeExtension`, and the welcome
  lists the live items. The Servo never makes a path or a flag from
  `name`, and reads the names from the tree. With the kind, the name is
  a rule of a place: the core refuses an add when the workspace or the
  project has a live item of the same kind and name from another source
  or path, as two of them would meet in one session: "Work has a plugin
  named craft from github.com/a/craft: remove it first." An item of no
  kind, from before #94, takes no part in the rule.
- **An update is a new add.** An add of the source and the path of a
  live item of the same place removes that item and adds the new one, in
  one transaction. A row never changes, and a late resend of an older
  add gets `alreadyDone` by its id, so it cannot take back a newer
  commit.
- **The Servo fetches and inspects.** A client sends `inspect` to the
  core, which forwards it to a Servo, as a fetch goes; a client that
  names no Servo gets the connected one of the lowest id that answers
  `inspect` (until #21). The
  Servo answers `inspected`: the commit and the full name of the ref
  that it read, the kind (`plugin` or `skill`), the name and each part
  that Claude Code loads, the files, and with `from` the diff from the
  pinned commit and `ahead`, true when the new commit comes after it.
  With no ref, the Servo reads the last release: of the tags whose names
  are versions, `v` or none and then numbers joined by dots, the
  greatest by its numbers that names a commit whose tree holds a plugin
  or a skill at the path; with none, the head of the default branch. The
  Servo finds the folders of all these tags by one `git cat-file
  --batch-check`, and the file in them by one `git diff-tree --stdin`
  against the empty tree, once for a plugin and once for a skill: both read
  no blob. A full commit id whose blobs the mirror holds needs no fetch.
  An inspection makes the checks of a start, so the person never adds an
  item that each session would refuse. The core keeps only the waiting
  request.
- **A mirror and a new tree.** The Servo keeps under `extensions/` a
  bare mirror of each source, `sources/<key>.git` with `<key>` the
  SHA-256 of the source, with `gc.auto=0`, so a pinned commit stays. Each
  run of git has `maintenance.auto=false` too: git 2.54 starts its geometric
  strategy after a fetch also with `gc.auto=0`, and that drops a commit with
  no ref after 2 weeks. The clone has `--mirror --filter=blob:none`: it
  brings each ref, commit and tree, and no blob. Before the Servo reads the
  sizes and the blobs of a tree, it fetches the blobs that the mirror lacks,
  in one fetch: `rev-list --objects --missing=print` lists them, and `git
  fetch --stdin` gets their ids, with the flags that git itself uses for a
  missing object. With none missing it runs no fetch, so a tree that was
  read once needs no source. A mirror from before #146 holds each blob, and
  so does one of a source that knows no filter: both work as they are. Git
  clones a new mirror into `sources/.clone-<id>`, and the clone moves to
  its place only when git ends, so a mirror is always a whole clone; the
  start of the Servo removes a `.clone-` folder that a killed Servo left.
  A fetch runs `git fetch --prune`, so a ref that the source deleted
  leaves the mirror, and its commit stays for a pin by `gc.auto=0`, with its
  trees and the blobs that the Servo read. Its other blobs are not kept: a
  first read of another folder of it needs a source that still gives them.
  A fetch keeps the filter of the clone. Then
  `HEAD` of the mirror points at the branch that `git ls-remote --symref
  origin HEAD` gave before the fetch: a fetch of git before 2.48, or with
  `fetch.followRemoteHEAD=never`, leaves `HEAD` where the clone set it,
  and an inspection with no ref would give the old default branch. A
  session gets a new tree of each item, `sessions/<session>/<item id>`,
  at the same path at each start of the session. The Servo writes the
  tree from `git ls-tree` and `git cat-file --batch`: the blobs of the
  commit byte for byte. `git archive` applies the attributes of the tree
  and of the person, as `export-subst`, `export-ignore`, `eol` and
  filters, and git 2.39 cannot turn them off. The Servo removes the
  folder of the session when it ends, and at its own start removes what
  `extensions/sessions/` and `extensions/inspect/` hold. Trees are
  removed with a function that gives the user write access to each
  folder first, as a session can leave a folder with the mode 0555. A
  removal that fails at the start of the Servo logs a `[WARN]`, and the
  Servo goes on.
- **A dispatch records the items.** `check` reads the live items of the
  project and of its workspace, the project's first, and leaves out an
  item of the workspace that has the source and the path, or the kind
  and the name, of an item of the project: the project's item takes its
  place. They go into `Dispatched.extensions` and `Start.extensions`
  (ADR 0009). A fetch that fails ends the session as failed, with the
  name of the item and the error of git.
- **The checks.**
  - A source is at most 2,048 characters, with no space and no control
    character: `https://` with no user or password, `ssh://` with no
    password, or the scp form `user@host:path`. No other scheme, no `-`
    first, and no host that starts with `-`. Magos reads no login (I-4):
    git uses the credentials of the person.
  - Git runs with `GIT_ALLOW_PROTOCOL=https:ssh`, so `ext::`, `file` and
    a local path fail. Only `clone`, `ls-remote`, `fetch` and `diff` get
    these two; each other command gets no transport. Git fetches an object
    that a mirror lacks by itself, one at a time, and so could take a commit
    that no ref of the source reaches; with no transport this fails at once,
    with each git (`GIT_NO_LAZY_FETCH` needs git 2.45). `diff` brings all
    the blobs that it lacks at once. Git runs with
    `GIT_TERMINAL_PROMPT=0`, in a session of its own, with `--` before a
    source and `--end-of-options` before a ref or a commit, for at most 2
    minutes. A stop or the limit sends SIGTERM to the group of git, and
    SIGKILL 1 s later. After each run that can fetch into a mirror, the
    Servo removes the `objects/pack/tmp_*` that a stopped fetch leaves, as no
    maintenance of git does it. `GIT_NO_REPLACE_OBJECTS=1`
    keeps a `refs/replace` of the source off a pinned commit, and
    `attr.tree` set to the empty tree keeps the attributes of a tree of
    the source out of each run: git 2.43 to 2.45.2 read them from `HEAD`
    in a bare repository. The diff of an inspection runs with
    `--no-ext-diff --no-textconv`, so a diff tool of the person never
    takes the place of the patch. One lock for each source keeps two
    runs of git off one mirror, and the wait for it ends with the stop of
    its session. At most 4 inspections run at once; the next one waits.
    Git runs in a mirror with `--git-dir=<mirror>`, so the
    `safe.bareRepository=explicit` of a person or a `GIT_DIR` in the
    environment neither breaks it nor redirects it.
  - A ref is not empty, does not start with `-`, has no space or control
    character. A commit and a `from` are 40 or 64 lower-case hex digits.
  - A commit must be a commit: `cat-file -t` says `commit`. The Servo finds
    the tree of the path with `cat-file --batch-check` before the write, and
    takes only an object of the type `tree`: the entry of a folder can name a
    commit, whose whole history the fetch of the blobs would bring. Only an
    answer of git says that a commit or a folder is missing: a timeout or a
    source out of reach gives its own error.
  - The Servo refuses a tree with a path part that is `.git` in any
    case, also after the code points that HFS+ drops are removed, as
    git's `is_hfs_dotgit` lists them: a `.git/config` can name a
    command that each git in that folder runs. The core and the Servo
    refuse the path of an item with such a `.git` part too. The
    Servo also refuses a tree with a folder that git takes for a bare
    repository, the root too: a `HEAD` that is not a folder, with
    `objects` and `refs` of any kind or with `commondir`, names in any
    case. A git that runs in that folder or below it runs the commands
    of its `config`, as `core.fsmonitor`. It refuses a tree of more
    than 100,000 entries, more than 1 GiB of files or more than 16 MiB
    of paths, and a path of more than 64 parts or 1,024 bytes (`PATH_MAX`
    of macOS), by the list of `ls-tree` as it comes, and ends git
    at once. The list comes twice: with no sizes before the fetch of the
    blobs, which `ls-tree --long` would read, and with them after it. So
    each limit but the 1 GiB holds before a blob is fetched, and all of them
    before a file is written. Of the download itself, the Servo bounds the
    count of blobs, 100,000, and the time, 2 minutes for each run of git. It
    does not bound the bytes: git has no such limit for a fetch, and a
    source knows the sizes before the Servo does. Neither does it bound the
    count of blobs that a `diff` from the pinned commit brings, only its
    time. A pack of a few KB can hold trees that share subtrees, with
    10^10 paths, and each write and each removal of an entry walks each
    folder above it. Each check runs on the whole list before a file is
    written, an entry of the list is at most 4,224 bytes, and the list
    keeps only copies of the parts of each entry. The writes after the
    list end with the stop of their session. A symbolic link is refused
    when its target is not relative, leaves the tree, or holds `..` after
    a part that is not `..`, or is longer than 4,096 bytes. After the
    write each link is resolved inside the tree. A tree of neither
    `.claude-plugin/plugin.json` nor `SKILL.md`, a name that is not
    `^[a-z0-9-]{1,64}$`, and two plugins or two skills of one name are
    refused. The Servo reads the frontmatter of a `SKILL.md` from its
    first 64 KiB, as YAML nodes: the YAML library decodes no key, as its
    error for a repeated key grows with the square of their count and its
    decode expands each alias. A repeated key is refused, and an alias at
    a field gives the value that it names, one level only. The Servo
    refuses a `plugin.json`, a hooks file, an `.mcp.json` or an
    `.lsp.json` of more than 1 MiB before it reads it. The read of a
    tree takes at most 32 MiB in all, across its files, its paths and the
    names of its folders, and each step of the reader, as a file that it
    reads, an entry of a folder that it walks, or a folder that it checks
    for a skill, takes at least 256 bytes of it: links in a tree can make
    it read one file or list one folder many
    times, each within its own cap. The read of a tree and the check of
    its links each take at most 2 minutes, as a run of git: a chain of 8
    links, each through 62 folders, makes one step cost about 8 ms, so
    the 32 MiB alone allow 15 to 20 minutes. A stop ends each of the two.
    An inspection lists at most 10,000 files and 4 MiB of diff, and
    marks the cut.
  - An error text that goes to the core, the `error` of `inspected` and
    the reason of an `ended` of a start that failed, is valid UTF-8 of
    at most 4,096 bytes, cut at a character with `…`, and quotes at most
    64 characters of a name of the tree: a name can be megabytes long,
    and a message of more than 16 MiB ends the connection of the Servo
    with all its sessions.
- **The app looks for new versions.** At each open of the page of a main
  agent, the app sends an inspection with no ref and with `from` for each
  item of the page's own workspace or project, and keeps the last answer
  while it runs. It offers an update when the answer is newer, by the
  numbers when the item and the answer are both on a release, else by
  `ahead`, and the diff of the folder is not empty. An update shows its
  diff and what runs differently before the "yes" (PDR 0005).
- **`Hello.extensions` is a list of harnesses.** It names the harnesses
  whose items this Servo takes. A Servo of this build sends `["claude"]`.
  A Servo that sends the field, even `[]`, answers `inspect`. The core
  sends items only to a Servo that names the harness: a Servo that has
  the field but not the harness gets no items, and runs the harness with
  its own setup until #133; a Servo of an older build gets no dispatch
  that has items, and no inspection.
- **Git is a requirement of a Servo that gets items.** The Servo runs the
  person's own `git` on the login `PATH`, taken before its first git or
  its first harness (ADR 0012). A Servo with no `git` fails each fetch
  and each inspection with the error of the run.

## Consequences

Good: a session gets exactly the items of its place at the commits that
the person saw, from objects that git checks by their hashes, and a
file that one session changed never reaches the next. A private link
works, as the Servo holds the person's credentials. A late resend never
brings back an old commit or a removed item. The same fetch serves the
inspection and the start.

Bad: the Servo keeps a mirror of each source and never removes it, and
each fetch of blobs adds a pack to it, which nothing joins. A commit whose
tree the Servo never read needs its source for the first read. A source
that knows the filter but gives no object by its id, as a server of git
protocol v0 with no `uploadpack.allowAnySHA1InWant`, fails each read. Each
session writes its trees again, so a plugin that writes in its own folder
writes again in each session. A removal of the trees can fail on a
folder that a session made unreadable, and then the sweep only logs it.
Git is needed on each Servo that runs sessions with items. The core
does not push a change of the library to a session that runs: the next
session gets it. Codex gets no item until #133. The files of
`extensions` break the rule of 0600 of ADR 0015.

## Invariants

None.

## Confirmation

Tests in `apps/magos/internal/core`: `extensions_test.go` for the
commands, the update and the dispatch, and `inspect_test.go` for the
forward. Tests in `apps/magos/internal/servo`: `git_test.go`,
`tree_test.go`, `extensions_test.go`, `release_test.go` and
`inspect_test.go` on a
repository that a test makes, `claude_extensions_test.go` for the
command line and the `init` line, and `TestTwoProcesses` for the
folders. The lines of each new message in `packages/protocol/samples.jsonl`
and `refused.jsonl`. Tests in `apps/mac/Tests/MagosTests`:
`VersionsTests.swift` for the order of versions and the offer of an
update, and `LibraryChecksTests.swift` for the checks.
