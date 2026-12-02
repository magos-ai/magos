# CLAUDE.md

Before a spec, a plan or the first edit of a new feature, read
`docs/ARCHITECTURE.md`. At the start of a new feature, and for a
decision, load `craft:architecture`.

## Commands

- `make check`: the check of the whole repository, the same as CI, and
  the built-in theme where the Rive CLI is installed.
  - `apps/magos`: `gofmt -l`, `go vet`, `go test -count=1`, and a
    build with no cgo for linux/arm64 (ADR 0005). A test fails when a
    generated file differs from the schema.
  - `apps/mac` and `packages/protocol`: `swift format lint --strict`,
    `plutil -lint` of `Info.plist` and of the two LaunchAgents,
    `swift build` of the app, and
    `swift test` of `packages/protocol` and of the app on the toolchain
    of Xcode. On
    Linux, `make check` skips this part and says so.
  - `themes/flame`: `themes/flame-test.sh` drives the Rive CLI headless.
    Without the CLI, `make check` skips this part and says so; CI does
    not install it.
- `make check-magos`, `make check-mac` or `make check-themes`: one part
  of the check.
- `make app`: builds `apps/mac/.build/Magos.app`, with `magos` inside
  it, and signs it with the Apple Development certificate, or with the
  one that `make app IDENTITY=<name>` names. Open it with
  `open apps/mac/.build/Magos.app`. At each start, the app registers
  the core and the Servo as LaunchAgents, and registers them again
  when the helper changed, so the copy that opened last runs them
  (#12). They keep running after the app quits. They run with `--log`,
  so each one writes its log to the file `log` in its data folder,
  `~/Library/Application Support/Magos/core` or `…/servo`. A start of a
  copy other than the one registered last also registers that copy as
  a login item; at login the app opens no window, only the tray. Then it connects to the core
  (#16). System Settings, General, Login Items turns the app and the
  agents off.
- `go -C apps/magos run . serve --data /tmp/magos/core` runs the core, and
  `go -C apps/magos run . servo --data /tmp/magos/servo --core /tmp/magos/core/magos.sock`
  runs the Servo. Ctrl-C stops each one.
- `go -C apps/magos generate ./...` writes the Go types and the Swift
  types of the protocol from `packages/protocol/schema.json`. Run it
  after each change of the schema, and commit the files that it writes.
- `gofmt -w apps/magos` and
  `swift format --in-place --recursive apps/mac/Package.swift apps/mac/Sources apps/mac/Tests packages/protocol/Package.swift packages/protocol/Sources packages/protocol/Tests`
  format the code.

The tools are Go, at the version in `apps/magos/go.mod`, and on macOS
the Swift toolchain of the Xcode Command Line Tools, Swift 6.4 or
later, and Xcode for `swift test` and to make the certificate of
`make app`. The certificate needs the intermediate "Apple Worldwide
Developer Relations Certification Authority" G3 from
https://www.apple.com/certificateauthority/: without it,
`security find-identity -v -p codesigning` finds no valid identity
(#3). When `xcode-select -p` names the
Command Line Tools, `make check-mac` runs `swift test` with the
toolchain of `/Applications/Xcode.app`. The format and the lint come
with the toolchains and with macOS: `gofmt`, `go vet`, `swift format`
and `plutil`. Install no other tool for them. The built-in theme needs
the Rive CLI: `brew install --cask rive-app/tap/rive-cli`. Its test was
tuned on version 1.11.0 and says so when another version runs it; its
pixel checks can fail on another version. It reads the manifest with
`python3`, which the Command Line Tools install. A `.riv` is built only
with `rive login` on the owner's personal paid workspace (ADR 0007).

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
