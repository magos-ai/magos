# packages/protocol

The schema of the control protocol, `schema.json`, and the Swift
package `MagosProtocol`. The commands run from the root of the
repository.

- `go -C apps/magos generate ./...` writes the Go types and the Swift
  types of the protocol from `schema.json`. Run it after each change of
  the schema, and commit the files that it writes. A test of
  `apps/magos` fails when a generated file differs from the schema.
- `make check-magos` tests `schema.json`, `samples.jsonl`,
  `refused.jsonl` and `cases/` against the Go code, also on Linux.
  `refused.jsonl` holds messages that both sides refuse: each line
  names the field that its message misses or gives as null, and the Go
  and the Swift tests check that the decoder names it.
- `make check-mac`, on macOS only, checks the Swift package:
  `swift format lint --strict`, and `swift test` on the toolchain of
  Xcode. When `xcode-select -p` names the Command Line Tools, it runs
  `swift test` with the toolchain of `/Applications/Xcode.app`.
- `go -C apps/magos test -count=1 -run TestTwoProcesses . -record-cases`
  writes `cases/two-processes.json` again from a run of the core and
  the Servo: the entries of the log that a client reads, and their
  overview. No test compares that file with a new run: write it again
  after a change of the entries or of the fold.
- `swift format --in-place --recursive packages/protocol/Package.swift packages/protocol/Sources packages/protocol/Tests`
  formats the code.

The agent skills for Swift work load here too: *Agent skills* in
`apps/mac/AGENTS.md` tells which one fits, as `swift-concurrency` for an
error of strict concurrency. The files of the package keep *The layout
of Swift code* in `apps/mac/AGENTS.md`.

The tools are Go, at the version in `apps/magos/go.mod`; the Swift
toolchain of the Xcode Command Line Tools, Swift 6.4 or later; and
Xcode for `swift test`. `swift format` comes with the toolchain:
install no other tool for the format and the lint.
