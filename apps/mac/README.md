# Magos for Mac

The Mac app `Magos.app`, a Swift package. [`AGENTS.md`](AGENTS.md)
holds its commands, its tools and its traps.

## Agent skills

Six agent skills, for Claude Code and Codex, help with Swift work in
this repository. The table in [`AGENTS.md`](AGENTS.md#agent-skills)
tells what each one is for.

They are not global: other projects on the computer do not see them.
`apps/mac/skills.sh` puts them into `~/.agents/magos-skills`, a folder
that no harness reads, once for each computer. The checkout gets links
to them, which git ignores:

- in `.claude/skills/` of each Swift folder, as one with a
  `Package.swift` or an `.xcodeproj` (now `apps/mac` and
  `packages/protocol`). Claude Code does not load them at the start of
  a session at the root, only when it first reads or edits a file in
  that folder.
- in `.agents/skills/` at the root, where Codex reads them in each of
  its sessions in this repository.

On a Mac with Xcode, at the start of each new session of Claude Code at
the root of a checkout, the hook in `.claude/settings.json` runs
`apps/mac/skills-hook.sh`, so a new computer, clone or worktree needs
no step. The hook runs `apps/mac/skills.sh --if-changed` as the local
`origin/main` has it after the last `git fetch`, not as the branch has
it, so the pins of a branch install nothing before their merge. It
installs the skills when one of them is missing, after a change of that
script, and after an update or a change of the selected Xcode, and
makes the links that are missing; else it does nothing. To try the
pins of a branch, run the script of that branch by hand; the next new
session installs the pins of `origin/main` again.

Codex does not run this hook. With Codex only, run the script from the
root of each checkout at these times:

```sh
apps/mac/skills.sh
```

The script copies three skills from Xcode: from the one that
`xcode-select -p` names, or from `/Applications/Xcode.app` when the
Command Line Tools are selected. It takes the other three from GitHub,
each at the commit that was read before it was pinned. A file or a
folder in place of one of its links is replaced.

Install these skills only with the script. A copy from `npx skills`
with no pinned commit moves to the newest commit on
`npx skills update`, which nobody read, and a global copy shows in each
project. If you installed one of them that way, remove it. This command
removes a global install; for a project install, run it in the project
without `-g`:

```sh
npx skills remove swiftui-expert-skill swift-concurrency apple-design -g
```
