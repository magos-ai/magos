# packages/protocol

The schema of the control protocol, `schema.json`, and the Swift
package `MagosProtocol`. The commands run from the root of the
repository.

- `go -C apps/magos generate ./...` writes the Go types and the Swift
  types of the protocol from `schema.json`. Run it after each change of
  the schema, and commit the files that it writes. A test of
  `apps/magos` fails when a generated file differs from the schema.
- `make check-mac`, on macOS only, checks this package too:
  `swift format lint --strict`, and `swift test` on the toolchain of
  Xcode. When `xcode-select -p` names the Command Line Tools, it runs
  `swift test` with the toolchain of `/Applications/Xcode.app`.
- `swift format --in-place --recursive packages/protocol/Package.swift packages/protocol/Sources packages/protocol/Tests`
  formats the code.

The tools are the Swift toolchain of the Xcode Command Line Tools,
Swift 6.4 or later, and Xcode for `swift test`. `swift format` comes
with the toolchain: install no other tool for the format and the lint.
