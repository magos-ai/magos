# apps/mac

The Mac app `Magos.app`, a Swift package. The commands run from the
root of the repository.

- `make check-mac`, on macOS only: `swift format lint --strict`,
  `plutil -lint` of `Info.plist` and of the two LaunchAgents,
  `swift build` of the app, and `swift test` of the app on the
  toolchain of Xcode. It checks `packages/protocol` too. On
  Linux, it skips this part and says so.
- `make app`: builds `apps/mac/.build/Magos.app`, with `magos` inside
  it, and signs it with the Apple Development certificate, or with the
  one that `make app IDENTITY=<name>` names. Open it with
  `open apps/mac/.build/Magos.app`. At each start, the app registers
  the core and the Servo as LaunchAgents, and registers them again
  when the helper changed, so the copy that opened last runs them
  (#12). When macOS wants the person to approve an agent, it does not
  run, and the window says so: its button Open Login Items opens the
  place to approve it. They keep running after the app quits. They run with `--log`,
  so each one writes its log to the file `log` in its data folder,
  `~/Library/Application Support/Magos/core` or `…/servo`. A start of a
  copy other than the one registered last also registers that copy as
  a login item; at login the app opens no window, only the tray. Then
  it connects to the core (#16). System Settings, General, Login Items
  turns the app and the agents off.
- `swift format --in-place --recursive apps/mac/Package.swift apps/mac/Sources apps/mac/Tests`
  formats the code.

The tools are Go, at the version in `apps/magos/go.mod`, for the
helper of `make app`; the Swift toolchain of the Xcode Command Line
Tools, Swift 6.4 or later; and Xcode, for `swift test` of the app and
of `packages/protocol` in `make check-mac` and to make the certificate
of `make app`.
The certificate needs the intermediate "Apple Worldwide Developer
Relations Certification Authority" G3 from
https://www.apple.com/certificateauthority/: without it,
`security find-identity -v -p codesigning` finds no valid identity
(#3). `swift format` and `plutil` come with the toolchain and with
macOS: install no other tool for the format and the lint.
