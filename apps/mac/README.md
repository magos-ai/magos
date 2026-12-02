# Magos for Mac

The Mac app `Magos.app`, a Swift package. [`AGENTS.md`](AGENTS.md)
holds its commands, its tools and its traps.

## Agent skills

Six agent skills, for Claude Code and Codex, help with the work on this
app. The table in [`AGENTS.md`](AGENTS.md#agent-skills) tells what
each one is for.

On a Mac with Xcode, at the start of each new session of Claude Code at
the root of a checkout, the hook in `.claude/settings.json` runs
`apps/mac/skills-hook.sh`. That runs `apps/mac/skills.sh --if-changed`
as the local `origin/main` has it after the last `git fetch`, not as
the branch has it, so the pins of a branch install nothing before their
merge. It installs the skills when one of them is missing, after a
change of that script, and after an update or a change of the selected
Xcode; else it does nothing. To try the pins of a branch, run the
script of that branch by hand; the next new session installs the pins
of `origin/main` again. Codex does not run this hook. With Codex only,
run the script from the root of a checkout of `main` at these times:

```sh
apps/mac/skills.sh
```

The script copies three skills from Xcode: from the one that
`xcode-select -p` names, or from `/Applications/Xcode.app` when the
Command Line Tools are selected. It takes the other three from GitHub,
each at the commit that was read before it was pinned. It puts each
skill into `~/.agents/skills`, where Codex reads it, and links it into
`~/.claude/skills` for Claude Code. A skill of the same name in either
folder is replaced.

Install these skills only with the script. A copy from `npx skills`
with no pinned commit moves to the newest commit on
`npx skills update`, which nobody read. If you installed one of them
that way, remove it, and then run the script or start a new session of
Claude Code. This command removes a global install; for a project
install, run it in the project without `-g`:

```sh
npx skills remove swiftui-expert-skill swift-concurrency apple-design -g
```
