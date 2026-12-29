# apps/magos

The Go program `magos`: `magos serve` is the core, `magos servo` is a
Servo, and `magos mcp` serves the tools of the agent of a task: Claude Code
starts it. The commands run from the root of the repository.

- `make check-magos`: the format and the lint of golangci-lint at zero
  issues, `go test -race -count=1`, a check that `go generate` changes
  no file, and a build with no cgo for linux/arm64 (ADR 0005, ADR 0010).
  A test fails when a generated file differs from the schema:
  `packages/protocol/AGENTS.md` says how to write them again.
- `make lint-install` installs the golangci-lint release that the check
  pins, into `$(go env GOPATH)/bin`: put that folder first on `PATH`.
- `go -C apps/magos run . serve --data ~/.magos-dev/core` runs the core, and
  `go -C apps/magos run . servo --data ~/.magos-dev/servo --core ~/.magos-dev/core/magos.sock`
  runs the Servo. Ctrl-C stops each one. A role refuses a data folder
  that another user can open or replace (ADR 0015), so the folders are
  not in `/tmp`, which other users can write and macOS cleans.
- `go -C apps/magos test -count=1 -timeout 20m -run TestClaudeCases ./internal/servo -record-claude`
  records the Claude Code sessions of `internal/servo/testdata/claude`
  again, with the person's own `claude` on Claude Haiku: 11 sessions on
  the person's plan, about 75 s. Record them when a release of Claude
  Code changes a line that the adapter reads. The recorder drops the
  `rate_limit_event` lines, which hold the usage of the person's plan.
  Read each new recording before its commit:
  `TestRecordingsHoldNoPrivateText` finds paths, e-mail addresses, the
  host name and the fields of an account, not what the model wrote.
- `go -C apps/magos test -count=1 -timeout 20m -run TestCodexCases ./internal/servo -record-codex`
  records the Codex sessions of `internal/servo/testdata/codex` again,
  with the person's own `codex` on `gpt-6-luna` at low effort: 9
  sessions on the person's plan, about 2 minutes. Record them when a
  release of Codex changes a line that the adapter reads. The recorder
  keeps only the lines that the adapter reads, and of `hooks/list` only
  the hooks that stop a session; read each new recording before its
  commit all the same. A hook of the person that is not trusted fails
  each case.
- `go -C apps/magos test -count=1 -run 'TestListHarnesses$' ./internal/servo -record-models`
  records the lists of the models in `internal/servo/testdata/models`
  again, with the person's own `claude` and `codex`: a few seconds and no
  turn. The recorder keeps only the models, and drops the field that says
  what the person signed up for. Read each new recording before its commit
  all the same.
- `go -C apps/magos test -count=1 -timeout 15m -v -run TestClaudeCallsCodex ./internal/servo -codex-review https://github.com/kalinichenko88/craft-skills.git`
  checks that a Claude Code session with craft from the library calls
  Codex as a craft review does, and gets its report (#13). It runs the
  person's own `claude`, on Claude Haiku, and `codex` on the person's
  plans, about 1 minute, with only the environment that launchd gives.
  Run it after a change of how the Servo starts a harness or gives it a
  plugin. The check skips it.
- `go generate` writes the mock of an interface with `go tool moq`, as
  `starter_moq_test.go` of `internal/servo`: after a change of the
  interface, run `go -C apps/magos generate ./...`.
- `cd apps/magos && golangci-lint fmt` formats the code, and
  `golangci-lint run` lints it, with `.golangci.yml` in this folder.

The tools are Go, at the version in `apps/magos/go.mod`, and
golangci-lint, at the release in the `Makefile`, with the config of
`craft:go-conventions`. A false finding of the linter
leaves through its narrowest exclusion in `.golangci.yml`, with its
reason in a comment, never through `//nolint`. When the block of
`if err = f(); err != nil` returns `err` as it is, and `err` is used
after it, the call goes on two lines: gocritic refuses that form, and
the `shadow` check of govet refuses `if err := f()`.
