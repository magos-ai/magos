# themes

The themes that this repository ships, as data (ADR 0007).
`themes/flame/` is the built-in theme. The commands run from the root
of the repository.

- `make check-themes` fails on a script or a shader in a theme (I-9): a
  `.luau`, `.as` or `.wgsl` file, or a script or code element in an
  `.rml`. This part runs also in CI. Then `themes/flame-test.sh` drives
  the Rive CLI headless. Without the CLI, `make check` skips this test
  and says so; CI does not install it.

The built-in theme needs the Rive CLI:
`brew install --cask rive-app/tap/rive-cli`. Its test was tuned on
version 1.12.0 and says so when another version runs it; its pixel
checks can fail on another version. It reads the manifest with
`python3`, which the Command Line Tools install. To build a `.riv`,
`rive login` needs a paid Rive workspace (ADR 0007). On the owner's Mac
it is the owner's personal workspace, never a team one: before each
publish, `rive whoami` must name it. A commit that changes `scene.rml`
changes `characters.riv` and `characters.rev` too. No check compares
them with `scene.rml`: only the review does.

The Mac app links `flame/manifest.json` and `flame/characters.riv`
into its resources (ADR 0013): a rename or a move of either one breaks
the build of `apps/mac`.
