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

- `make check`: the check of the whole repository. It runs the check of
  each project, and `signoff-test.sh`, the test of `make signoff`. On Linux, it skips `make check-mac`,
  the Swift check and the test of `apps/mac/skills.sh`, and without
  the Rive CLI it skips the test of the built-in theme; it says so each
  time.
- `make check-magos`, `make check-mac` or `make check-themes`: one part
  of the check. `make check-mac` checks `apps/mac` and
  `packages/protocol`.
- `make signoff`, on macOS only: `make check`, then `gh signoff mac`,
  which posts the status `signoff/mac` on `HEAD`. Install the extension
  first: `gh extension install basecamp/gh-signoff --pin v0.4.1`.
  `make signoff` needs a tree with no changes on a pushed branch, and it
  stops when `HEAD` moves during the check. Run it after the last push
  of a pull request: a merge into `main` needs it. Off a Mac, the pull
  request waits for a signoff from a Mac. A pull request from a fork has
  no signoff path yet (#44).

## The hooks of Claude Code

`.claude/settings.json` has hooks for one job. On a Mac with Xcode, at
the start of a session or a subagent, after a change of the session's
folder and after `EnterWorktree`, they install the agent skills for
Swift work and link them into each Swift folder of that checkout, as
*Agent skills* in `apps/mac/AGENTS.md` tells. Claude Code loads them
only when it reads or edits a file in such a folder. The hooks need the
ref `origin/main`.

## CI

The `main` ruleset requires two statuses for a merge:

- `check`: the job of `.github/workflows/check.yml` that runs
  `make check` on Linux (`ubuntu-latest`), on every pull request and on
  each push to `main`. It is pinned to GitHub Actions.
- `signoff/mac`: `make signoff` on a Mac, for the Mac part. A job on
  the runner `xcode-27` waited up to 10 minutes for a runner, or was
  cancelled with none after 15, so a pull request does not run it
  (ADR 0014). A new push needs a new signoff.

The job `check-mac` runs `make check` on the runner `xcode-27`, on each
push to `main` and by hand (`workflow_dispatch`). A red run on `main`
shows a break that the signoff missed. The workflow has no `paths:`
filter, because the required check of a workflow that does not run
stays pending, and then the pull request cannot merge.

## The tracker

- The labels are GitHub's default labels, and the labels that craft
  makes when it first needs them, as `in progress` and `debt`. There
  are no area labels.
- A research issue starts its title with "Research:".
- The board is the organization's project "magos roadmap".
