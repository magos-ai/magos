# apps/magos

The Go program `magos`: `magos serve` is the core, and `magos servo` is
a Servo. The commands run from the root of the repository.

- `make check-magos`: `gofmt -l`, `go vet`, `go test -count=1`, and a
  build with no cgo for linux/arm64 (ADR 0005). A test fails when a
  generated file differs from the schema: `packages/protocol/AGENTS.md`
  says how to write them again.
- `go -C apps/magos run . serve --data /tmp/magos/core` runs the core, and
  `go -C apps/magos run . servo --data /tmp/magos/servo --core /tmp/magos/core/magos.sock`
  runs the Servo. Ctrl-C stops each one.
- `gofmt -w apps/magos` formats the code.

The tool is Go, at the version in `apps/magos/go.mod`. `gofmt` and
`go vet` come with it: install no other tool for the format and the
lint.
