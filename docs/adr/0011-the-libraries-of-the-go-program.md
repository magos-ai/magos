# 0011 The Go program reads its flags with go-flags, logs through lgr, and tests with testify

- Status: accepted
- Date: 2026-12-04

## Context

Until #86, `magos` used only the standard library where the Go
conventions of craft (`craft:go-conventions`) name a library: `flag`
for the flags of `serve` and `servo`; a `*log.Logger` in the core and in
the Servo, made from `Config.Log`, with no time and no level; `testing`
alone in 5,262 lines of tests, with 463 calls of `t.Fatal` and
`t.Error`; and the generator of the protocol, a second program, in
`internal/protocol/gen`. ADR 0010 brought the gate of the same
conventions. The harness adapters (#10, #11) add the next Go code, and
the first interface for a test: the start of a harness process.

## Options considered

- The libraries and the layout of the conventions: chosen. One way for
  each kind of work, the same as in the other Go code that craft
  reviews.
- The standard library only, as before: dropped. A review by the
  conventions flags each file, and a check of a value takes three lines
  where an assertion takes one.
- A logger in `Config` of each role, as an interface with the one method
  `Logf`: dropped. The conventions give that form to a library; the core
  and the Servo are roles of one daemon, and the standard logger needs
  no field and no setting in them.

## Decision

We will use these libraries in the module `apps/magos`, each added with
`go get <module>@latest`:

- `github.com/jessevdk/go-flags` reads the flags of each role, one
  struct a role. The parser prints nothing: only the texts of `magos`
  reach the person.
- `github.com/go-pkgz/lgr` writes the log. `main.go` sets it up with
  `lgr.SetupStdLogger`, to stderr or, with `--log`, to the file `log` of
  the data folder, with the time in milliseconds and the level in
  braces. The core and the Servo call `log.Printf` with the level first
  in the text: `[INFO]` for the normal flow, `[WARN]` for a message that
  is skipped, refused or dropped and for a connection that closes on an
  error, `[ERROR]` for a write to the store that failed. A test that
  reads the log captures the standard log while its role runs.
- `github.com/stretchr/testify` in the tests: `require` where a failure
  ends the test, `assert` for values.
- `github.com/matryer/moq` makes each mock, as a tool of the module,
  through a `//go:generate` line above the interface. It comes with the
  first interface that a test needs, the start of a harness process in
  #10; until then the tests run the real SQLite and real sockets.

Each program past `magos` is in `cmd/<name>/main.go`: the generator is
`cmd/protocolgen`. It is a CLI tool, so it has no logger: it writes an
error to stderr and exits with 1.

## Consequences

Good: each log line has its time and its level; a check in a test is
one line, and testify prints what it got and what it wanted;
testifylint, in the lint config of ADR 0010, checks the form of each
assertion.

Bad: three more dependencies in `go.mod`, testify only for the tests;
the log is one for the process, so a test that captures it can run in
parallel with no other test of its package that starts a role; go-flags
takes a long flag only with two dashes, `--data`, where `flag` took
`-data` too.

## Invariants

None.

## Confirmation

Review only, and the lint config of ADR 0010: testifylint checks the
assertions.
