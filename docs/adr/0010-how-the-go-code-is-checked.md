# 0010 The Go code passes golangci-lint, the race detector and a check of go generate

- Status: accepted
- Date: 2026-12-04

## Updates

- 2027-01-02 the run of golangci-lint v2.16.0, with 0 issues: Decision.
  Was: "We will check the Go module with golangci-lint v2.15.0 and".

## Context

Until #85, `make check-magos` ran `gofmt -l`, `go vet`, `go test` and a
build. #7 chose the toolchains' own format and lint, so that the module
needed no other tool. The Go conventions of craft (`craft:go-conventions`)
now set a gate for each Go module: their config of golangci-lint v2, zero
issues, `go test -race`, and a check that `go generate` changes no file,
with one pinned release of golangci-lint in the Makefile and in CI.

On `main` at 68fea3e, golangci-lint v2.15.0 with that config gave 262
issues: wrapcheck 80, errcheck 60, govet `shadow` 29, noctx 28, and 65
more. On 2026-12-04 the owner chose to bring the module to the
conventions before the harness adapters (#10, #11) add more Go code: the
gate in #85, and the libraries of the conventions in #86.

## Options considered

- The gate of the conventions, at zero issues: chosen. It finds what the
  toolchain does not, and the config is the skill's, not one of our own.
- `gofmt` and `go vet` only, as #7 chose: dropped. They find no unwrapped
  or unchecked error, no shadowed variable and no query with no context,
  and the code had 262 of them.
- The gate on new code only, through `--new-from-rev`: dropped. Two
  standards in one module, and the old code stays as it is.

## Decision

We will check the Go module with the release of golangci-lint v2 that
the Makefile pins and `apps/magos/.golangci.yml`, the config of the
conventions with the path of the module. `make check-magos` checks that
the release on `PATH` is the pinned one, runs `golangci-lint fmt --diff`
and `golangci-lint run`, and gives zero issues. It runs the tests with
`-race`, and fails when `go generate ./...` changes a Go file. `make
lint-install` installs the pinned release, and CI runs it before `make
check`. `go vet` and `gofmt -l` are no steps of their own: golangci-lint
runs both.

A finding that is false leaves through its narrowest exclusion in
`.golangci.yml`, by linter and path or text, with its reason in a
comment. No `//nolint` in the code.

## Consequences

Good: each error that leaves the module's code names what failed, and
each error is checked; the race detector runs on each test; a generated
file that is not committed fails the check.

Bad: a developer installs golangci-lint, with `make lint-install` and
`$(go env GOPATH)/bin` on `PATH`; a new release is a change of the pin
in the Makefile; the tests run slower with `-race`; the linters can
disagree: gocritic `sloppyReassign` refuses `if err = f(); err != nil`
when the block returns `err` as it is, and govet `shadow` refuses
`if err := f()` when `err` is used after it, so such a call goes on two
lines.

## Invariants

None.

## Confirmation

`make check-magos`, in CI on each pull request.
