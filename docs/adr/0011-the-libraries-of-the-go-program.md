# 0011 The Go program reads its flags with go-flags, logs through lgr, runs SQL through sqlx, reads YAML with yaml/v3, serves MCP through its Go SDK, and tests with testify and moq

- Status: accepted
- Date: 2026-12-04

## Updates

- 2026-12-04 #10: Title. Was: "The Go program reads its flags with go-flags, logs through lgr, and tests with testify".
- 2026-12-04 #10: Decision. Was: "`github.com/stretchr/testify` in the tests: `require` where a failure ends the test, `assert` for values.", as the last line of the list.
- 2026-12-04 #10: Consequences. Was: "Bad: three more dependencies in `go.mod`, testify only for the tests;".
- 2026-12-18 #94: Title. Was: "The Go program reads its flags with go-flags, logs through lgr, and tests with testify and moq".
- 2026-12-18 #94: Decision. Was: the list ended with the moq line, with no YAML reader.
- 2026-12-18 #94: Consequences. Was: "Bad: four more dependencies in `go.mod`, testify only for the tests and moq as a tool;".
- 2026-12-26 #126: Title. Was: "The Go program reads its flags with go-flags, logs through lgr, reads YAML with yaml/v3, and tests with testify and moq".
- 2026-12-26 #126: Options considered and Decision. Was: no library for SQL.
- 2026-12-26 #126: Consequences. Was: "Bad: five more dependencies in `go.mod`,".
- 2026-12-26 #167: Decision. Was: "The store of the Servo stays on `database/sql` until #167 moves it: #126 was about the core only, and new store code uses sqlx."
- 2026-12-29 #41: Title. Was: "reads YAML with yaml/v3, and tests with testify and moq".
- 2026-12-29 #41: Options considered and Decision. Was: no library for MCP.
- 2026-12-29 #41: Consequences. Was: "Bad: six more dependencies in `go.mod`,".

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
- A hand parser of the frontmatter, for its few keys: dropped in #94, as
  `allowed-tools` and `description` take YAML lists and folded scalars.
- `database/sql` alone for the store of the core, as before: dropped in
  #126, as each read scanned its columns by hand, and the owner of a
  grant and of an agent was read by the same block twice.
- The MCP server by hand, on the JSON-RPC of the Servo: dropped in #41, as
  it would be about 150 lines for four tools, and more tools come.
- A fake written by hand for each interface that a test needs: dropped on 2026-12-04, as the owner chose moq on #10, and a fake by hand must follow each change of its interface by hand.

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
- `go.yaml.in/yaml/v3` reads the frontmatter of a `SKILL.md`, in the
  inspection and at the start of a session (ADR 0017, #94). It was in the
  module graph already, so a direct require adds no new module.
- `github.com/jmoiron/sqlx` runs the plain SQL of the stores of the
  core and of the Servo, and reads their rows into structs (ADR 0005).
- `github.com/modelcontextprotocol/go-sdk`, the official one, serves the
  tools of an agent (ADR 0022, #41). It takes the schema of a tool from a
  Go struct, and agrees on the version of MCP with the client.
- `github.com/stretchr/testify` in the tests: `require` where a failure
  ends the test, `assert` for values.
- `github.com/matryer/moq`, a tool of the module, added with
  `go get -tool github.com/matryer/moq@latest`, writes the mock of an
  interface that a test needs: a `//go:generate go tool moq` line beside
  the interface, and the mock in a `*_moq_test.go` file.

## Consequences

Good: each log line has its time and its level; a check in a test is
one line, and testify prints what it got and what it wanted;
testifylint, in the lint config of ADR 0010, checks the form of each
assertion; a mock follows its interface at each `go generate`.

Bad: seven more dependencies in `go.mod`, testify only for the tests,
yaml/v3 only for the frontmatter, the Go SDK of MCP with six modules of its
own, and moq as a tool;
the log is one for the process, so a test that captures it can run in
parallel with no other test of its package that starts a role; go-flags
takes a long flag only with two dashes, `--data`, and a bool flag with
no value, `--log`, where `flag` took `-data` and `--log=false` too; the
check of `go generate` in each `make check` builds and runs moq, which
type-checks the package, and a new Go can need a new moq.

## Invariants

None.

## Confirmation

Review only, and the lint config of ADR 0010: testifylint checks the
assertions.
