# 0012 The Mac part of a pull request is checked on a Mac and signed off

- Status: accepted
- Date: 2026-12-04

## Context

Until #98, CI ran `make check` on each pull request on two hosted
runners: `ubuntu-latest` and `xcode-27`. On `xcode-27`, `make check`
took 2 to 5 and a half minutes in 21 runs of 2026-12-03 and 04. The job
waited for a runner too: up to 10 minutes on 2026-12-04, and on #96 two
attempts in a row were cancelled after about 15 minutes each, with no
runner. Xcode 27, which the Swift packages need
(`swift-tools-version: 6.4`, `.macOS(.v27)`), is only on the image of
`xcode-27`.

The Mac part is `make check-mac`: off a Mac, `make check` skips it. The
developer of a pull request works on a Mac, where `make check` runs it.

## Options considered

- `make check` on the developer's Mac, signed off with `gh signoff`
  of [basecamp/gh-signoff](https://github.com/basecamp/gh-signoff), and
  the macOS job of CI only on `main` and by hand: chosen by the owner
  on 2026-12-04.
- The macOS job on `xcode-27` on each pull request, as before: dropped.
  A pull request waited up to 10 minutes for a runner before its
  check, or its job was cancelled with none after 15.
- `macos-26` or `macos-latest`: dropped. Their images have Xcode 26
  only.
- `xcode-27-xlarge`: dropped. It is a paid larger runner.
- A self-hosted runner on the owner's Mac: dropped. In a public
  repository, it runs the code of a pull request from a fork on that
  Mac, once a maintainer approves the run.
- The ruleset `signoff` of `gh signoff install`: dropped by the owner.
  It has an admin bypass by default, and the `main` ruleset has none.

## Decision

We will require two statuses in the `main` ruleset for a merge, with no
bypass:

- `check`, pinned to GitHub Actions: `make check` on `ubuntu-latest`,
  on each pull request and on each push to `main`. A Mac cannot check
  the Linux part.
- `signoff/mac`, not pinned to an app: `make signoff` on macOS runs
  `make check`, then `gh signoff mac`, which posts the status on
  `HEAD`. `make signoff` refuses a tree with changes, a `HEAD` that
  moved during the check, and a branch that is not pushed.

The job `check-mac` of CI runs `make check` on `xcode-27` on each push
to `main` and by hand (`workflow_dispatch`).

## Consequences

Good: a pull request waits for no Mac runner: its CI is the Linux job
alone. The Mac part runs on a Mac of a developer.
A red run of `check-mac` on `main` shows a break that a signoff
missed, as two pull requests that are each green alone.

Bad: `signoff/mac` says that someone ran the check, not that CI saw it
pass: an account with write access posts it with no check, through
`gh signoff mac` by hand, `gh signoff -f mac`, or a workflow with
`statuses: write`. Each Mac that signs off needs the extension, pinned
(`gh extension install basecamp/gh-signoff --pin v0.4.1`). A new push
needs a new signoff, and `make check` takes some minutes on the Mac.
A pull request from a fork has no signoff path yet: the Mac that signs
it off runs its code, and `gh signoff` cannot always find its branch on
a remote. #44 sets the rule for it. A break of the Mac part shows in CI
only after the merge.

## Invariants

None.

## Confirmation

The `main` ruleset requires `check` and `signoff/mac`. Review only for
the rest.
