# Magos for Mac

The Mac app `Magos.app`, a Swift package. [`AGENTS.md`](AGENTS.md)
holds its commands, its tools and its traps.

## Agent skills

The work on this app uses six agent skills, for Claude Code and Codex.
The table in [`AGENTS.md`](AGENTS.md#agent-skills) tells what each one
is for. Install them from the root of the repository, and again after
each Xcode update:

```sh
apps/mac/skills.sh
```

The script puts each skill into `~/.agents/skills`, where Codex reads
it, and links it into `~/.claude/skills` for Claude Code. It replaces
an older copy of each skill.

- Three skills come from Apple, in Xcode: the script copies them from
  the Xcode that `xcode-select -p` names. They are Apple's text: never
  commit them.
- Three skills come from GitHub, each at one commit. Each commit was
  read before it was pinned in the script. To move a skill to a newer
  commit, read the diff from the pinned commit first, then change the
  commit in the script. Do not install these skills with
  `npx skills`: `npx skills update` takes the newest commit, which
  nobody read.
