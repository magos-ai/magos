# Magos for Mac

The Mac app `Magos.app`, a Swift package. [`AGENTS.md`](AGENTS.md)
holds its commands, its tools and its traps.

## Agent skills

Six agent skills, for Claude Code and Codex, help with the work on this
app. The table in [`AGENTS.md`](AGENTS.md#agent-skills) tells what
each one is for. Install them from the root of the repository, and
again after each Xcode update:

```sh
apps/mac/skills.sh
```

The script copies three skills from Xcode: from the one that
`xcode-select -p` names, or from `/Applications/Xcode.app` when the
Command Line Tools are selected. It takes the other three from GitHub,
each at a pinned commit. It puts each skill into `~/.agents/skills`,
where Codex reads it, and links it into `~/.claude/skills` for Claude
Code. A skill of the same name in either folder is replaced.

Do not install these skills with `npx skills`: `npx skills update`
takes the newest commit, which nobody read. If you installed one of
them that way, remove it before you run the script:

```sh
npx skills remove swiftui-expert-skill swift-concurrency apple-design -g
```
