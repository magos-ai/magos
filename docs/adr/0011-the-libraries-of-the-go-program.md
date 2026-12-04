# 0011 The Go program reads its flags with go-flags, logs through lgr, and tests with testify

- Status: accepted
- Date: 2026-12-04

## Context

Until #86, `magos` used only the standard library where the Go
conventions of craft (`craft:go-conventions`) name a library: `flag`
for the flags of `serve` and `servo`; a `*log.Logger` in the core and in
the Servo, made from `Config.Log`, with no time and no level; and
`testing` alone in 5,262 lines of tests, with 463 calls of `t.Fatal`
and `t.Error`. ADR 0010 brought the gate of the same conventions. The
harness adapters (#10, #11) add the next Go code: #10 brings the first
interface that a test needs, the start of a harness process, and its
mock from moq.

## Options considered

- The libraries of the conventions: chosen, one way for each kind of work, as in the other Go code that craft reviews.
- The standard library only, as before: dropped, as a review by the conventions flags each file.
- A logger in `Config` of each role, an interface with the one method `Logf`: dropped, as the conventions give that form to a library, not to the roles of one daemon.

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
  error, `[ERROR]` for an entry that the core cannot store and that no
  peer sends again. A test that reads the log captures the standard log
  while its role runs.
- `github.com/stretchr/testify` in the tests: `require` where a failure
  ends the test, `assert` for values.

## Consequences

Good: each log line has its time and its level; a check in a test is
one line, and testify prints what it got and what it wanted;
testifylint, in the lint config of ADR 0010, checks the form of each
assertion.

Bad: three more dependencies in `go.mod`, testify only for the tests;
the log is one for the process, so a test that captures it can run in
parallel with no other test of its package that starts a role; go-flags
takes a long flag only with two dashes, `--data`, and a bool flag with
no value, `--log`, where `flag` took `-data` and `--log=false` too.

## Invariants

None.

## Confirmation

Review only, and the lint config of ADR 0010: testifylint checks the
assertions.
