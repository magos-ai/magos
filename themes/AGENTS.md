# themes

The themes that this repository ships, as data (ADR 0007).
`themes/flame/` is the built-in theme. The commands run from the root
of the repository.

- `make check-themes`: `themes/flame-test.sh` drives the Rive CLI
  headless. Without the CLI, `make check` skips this part and says so;
  CI does not install it.

The built-in theme needs the Rive CLI:
`brew install --cask rive-app/tap/rive-cli`. Its test was tuned on
version 1.11.0 and says so when another version runs it; its pixel
checks can fail on another version. It reads the manifest with
`python3`, which the Command Line Tools install. A `.riv` is built only
with `rive login` on the owner's personal paid workspace (ADR 0007).
