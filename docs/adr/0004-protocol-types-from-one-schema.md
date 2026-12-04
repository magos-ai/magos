# 0004 The protocol types come from one schema of our own, through a generator in Go

- Status: accepted
- Date: 2026-11-28

## Updates

- 2026-12-04 #85: Consequences. Was: "No tool outside the toolchains of Go and Swift: no `protoc` and no Node, on each machine and in CI."
- 2026-12-04 #86: Decision. Was: "The generator is `apps/magos/internal/protocol/gen`, a Go program".
- 2026-12-04 #86: Confirmation. Was: "`TestGeneratedFilesMatchSchema` in `apps/magos/internal/protocol/gen`".

## Context

The core and the Servo are in Go, and the apps are in Swift. They talk
through the control protocol (#9), so the message types must be the
same in the two languages. ADR 0001 says that the types are generated
from one schema, and that the check proves that the generated code
matches it.

The messages of v1 are flat objects and unions. A union is an object
with a tag field that names its kind: a message has the tag `t`, and
the body of an event, the form of a question and an attachment have
the tag `kind`. A union can be inside a union: the form of a question
is inside the body of an event, which is inside a message. A side
skips a kind that it does not know.

All clients are the project's own and ship with the core. The apps are
for Apple devices only (PDR 0015), so a generator for many languages
gives nothing now. The owner chose the technologies on 2026-11-28, from
options with their costs.

## Options considered

- A small JSON schema of our own, and a generator in Go with the
  standard library only: chosen.
- Protobuf: `protoc` and its plugins on each machine and in CI, two
  libraries, and int64 as strings in its JSON.
- JSON Schema with quicktype: Node on each machine and in CI. Its open
  pull request 3012 says that the object variants of a `oneOf` merge
  into one type, while our messages are such a union.
- JSON Type Definition (RFC 8927): it has the shape of our own format,
  but it has no 64-bit integer, and its generator, jtd-codegen, has no
  target for Swift.

## Decision

We will describe the messages in one schema of our own,
`packages/protocol/schema.json`, and generate the Go types and the
Swift types from it with a generator in Go.

- The schema has five parts: `version`, `constants`, `enums`, `types`
  and `unions`. A field type is `string`, `bool`, `int` (64 bits),
  `uuid`, `bytes` (base64 on the wire), the name of an enum, a type or
  a union, `[T]` for a list, or `T?` for an optional field. A union
  names its tag field, and gives the type of each tag. A type can be a
  case of more than one union only with the same tag field and the
  same tag.
- The generator is `apps/magos/cmd/protocolgen`, a Go program
  with the standard library only. `go -C apps/magos generate ./...`
  runs it. It writes `apps/magos/internal/protocol/protocol.go` and
  `packages/protocol/Sources/MagosProtocol/Protocol.swift`, in the
  order of the schema. Both files are committed.
- In Go, the JSON is `encoding/json/v2`. A union is an interface. A
  case writes its tag first, and the decoder of a union reads the tag
  first. In Swift, a type is a `Codable` struct, and a union is an enum
  with a case for each tag.
- In both languages, a tag that the side does not know decodes into
  the unknown case of its union. A value with an unknown case is not
  encoded.
- `packages/protocol/samples.jsonl` holds sample messages, one a line.
  The tests of both languages decode each line and encode it again.
- The Swift types are the package `MagosProtocol` in
  `packages/protocol`. Its tests use Swift Testing on the toolchain of
  Xcode.

## Consequences

Good:

- The generator needs no tool outside the toolchains of Go and Swift:
  no `protoc` and no Node, on each machine and in CI. The lint of the
  Go code needs golangci-lint (ADR 0010).
- One change of the schema changes the types of both languages, in one
  pull request.
- The generated code needs no library outside the standard libraries.
  An `int` is 64 bits in both languages, and a number on the wire.

Bad:

- The generator is code of our own, to keep. A field type that it does
  not know, as a float, a map or raw JSON, needs a change of the
  generator. A tool call carries its input as JSON text in a string,
  so v1 needs no raw JSON.
- The Go test cache does not see a change of a file outside the Go
  module, as the schema, the Swift file and the samples. So
  `make check-magos` runs `go test -count=1`, with no cache.
- The Swift tests need Xcode. On the owner's Mac, Swift Testing on the
  Command Line Tools failed in 5 of 10 clean runs, and the Command Line
  Tools have no XCTest. Through Xcode, the tests passed 10 runs of 10,
  each from a clean build (#9). A check program of our own on the
  Command Line Tools was weighed: it is a runner to keep, with no
  report for each test, and the iPhone app needs Xcode anyway, as the
  Command Line Tools have no SDK for iOS.

## Invariants

I-8, added.

## Confirmation

`TestGeneratedFilesMatchSchema` in `apps/magos/cmd/protocolgen`
runs the generator in memory on the schema, and fails when a committed
file differs from its output. `make check-magos` runs it, on Linux and
on macOS, for the Go file and for the Swift file. I-8 has a `Check:`
line in `docs/ARCHITECTURE.md`.
