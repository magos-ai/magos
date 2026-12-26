# Magos for Mac

The Mac app `Magos.app`, a Swift package. [`AGENTS.md`](AGENTS.md)
holds its commands, its tools and its traps.

## Agent skills

Six agent skills, for Claude Code and Codex, help with Swift work in
this repository. The table in [`AGENTS.md`](AGENTS.md#agent-skills)
tells what each one is for.

They are not global: other projects on the computer do not see them.
`apps/mac/skills.sh` puts them into `~/.agents/magos-skills`, a folder
that no harness reads, once for each computer. Each checkout and
worktree gets links to them:

- in `.claude/skills/` of each Swift folder, as one with a
  `Package.swift` or an `.xcodeproj` (now `apps/mac` and
  `packages/protocol`). Claude Code does not load them at the start of
  a session at the root, only when it first reads or edits a file in
  that folder, or after `/add-dir` with that folder. With the skills of
  two folders loaded, it names each one with the path of its folder, as
  `apps/mac:xctrace`; `apps/mac/AGENTS.md` tells the names in a worktree.
- in `.agents/skills/` at the root, where Codex reads them in each of
  its sessions in this repository.

Git does not show the links: the script adds rules for each skill to
`.git/info/exclude`, which each branch and worktree of the clone uses.

On a Mac with Xcode, the hooks in `.claude/settings.json` run
`apps/mac/skills-hook.sh`, so a new computer, clone or worktree needs
no step. They run it:

- at the start of each new session of Claude Code, for its folder;
- after each change of the folder of the session, as a `cd`, and after
  `EnterWorktree`, for the new folder;
- at the start of each subagent, for its folder, as the worktree of a
  subagent with `isolation: worktree`.

For a folder outside a checkout of this repository, the hook does
nothing. Else it runs `apps/mac/skills.sh --if-changed` as the local
`origin/main` has it after the last `git fetch`, not as the branch has
it, so the pins of a branch install nothing before their merge. It
installs the skills when one of them is missing, after a change of that
script, and after an update or a change of the selected Xcode, and
makes the links that are missing; else it does nothing. A new Swift
folder gets its links at the next run of the hook. To try the pins of a
branch, run the script of that branch by hand; the next run of the hook
installs the pins of `origin/main` again.

Codex does not run these hooks. With Codex only, run the hook by hand
in each checkout after a `git fetch`, after an update of Xcode and
after a new Swift folder:

```sh
apps/mac/skills-hook.sh
```

A worktree of a branch from before the hook has no
`apps/mac/skills-hook.sh`: run the hook of another checkout with the
folder of the worktree as its argument.

The script copies three skills from Xcode: from the one that
`xcode-select -p` names, or from `/Applications/Xcode.app` when the
Command Line Tools are selected. It takes the other three from GitHub,
each at the commit that was read before it was pinned. A file or a
folder in place of one of its links is replaced. A `.claude/skills` or
`.agents/skills` folder gets no skills when a link or a file holds the
place of one of its folders below the checkout: such a link, as one
that a branch commits, could lead out of the checkout or into a folder
that git tracks.

Install these skills only with the script. A copy from `npx skills`
with no pinned commit moves to the newest commit on
`npx skills update`, which nobody read, and a global copy shows in each
project. If you installed one of them that way, remove it. This command
removes a global install; for a project install, run it in the project
without `-g`:

```sh
npx skills remove swiftui-expert-skill swift-concurrency apple-design -g
```
