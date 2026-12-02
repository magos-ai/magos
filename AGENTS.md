# AGENTS.md

Before a spec, a plan or the first edit of a new feature, read
`docs/ARCHITECTURE.md`. At the start of a new feature, and for a
decision, load `craft:architecture`.

## The instruction files

`AGENTS.md` holds the instructions, and the `CLAUDE.md` beside it only
imports it with `@AGENTS.md`: Codex reads `AGENTS.md`, and Claude Code
reads `CLAUDE.md`.

- This file holds what is true in the whole repository, and what has no
  project of its own, as CI.
- The `AGENTS.md` of a project holds what an edit of its files needs:
  its commands, its tools and its traps.

Before you work in a project, read its `AGENTS.md`. Codex reads only
the files from the root to its working directory. Claude Code reads
those too, and the file of a folder below its working directory only
once it reads, writes or edits a file in that folder.

- `apps/magos`: the Go program, the core and the Servo.
- `apps/mac`: the Mac app, `make app`, the LaunchAgents that run
  the core and the Servo, and the agent skills for Swift work.
- `packages/protocol`: the schema of the control protocol, and the
  types that it generates in Go and in Swift.
- `themes`: the built-in theme, and the Rive CLI.

## Commands

- `make check`: the check of the whole repository, the same as CI. It
  runs the check of each project. On Linux, it skips `make check-mac`,
  the Swift check and the test of `apps/mac/skills.sh`, and without
  the Rive CLI it skips the test of the built-in theme; it says so each
  time.
- `make check-magos`, `make check-mac` or `make check-themes`: one part
  of the check. `make check-mac` checks `apps/mac` and
  `packages/protocol`.

## The hooks of Claude Code

`.claude/settings.json` has hooks for one job. On a Mac with Xcode, at
the start of a session or a subagent, after a change of the session's
folder and after `EnterWorktree`, they install the agent skills for
Swift work and link them into each Swift folder of that checkout, as
*Agent skills* in `apps/mac/AGENTS.md` tells. Claude Code loads them
only when it reads or edits a file in such a folder. The hooks need the
ref `origin/main`.

## CI

`.github/workflows/check.yml` runs `make check` on every pull request
and on each push to `main`, on Linux (`ubuntu-latest`) and on macOS
(`xcode-27`). Its job `check` is the required check of the `main`
ruleset. That job runs always, and it fails unless both runs of
`make check` succeeded: a job that is skipped after a failed job in
its `needs` reports success, also as a required check. The workflow
has no `paths:` filter, because the required check of a workflow that
does not run stays pending, and then the pull request cannot merge.

## The tracker

- The labels are GitHub's default labels, and the labels that craft
  makes when it first needs them, as `in progress` and `debt`. There
  are no area labels.
- A research issue starts its title with "Research:".
- The board is the organization's project "magos roadmap".
