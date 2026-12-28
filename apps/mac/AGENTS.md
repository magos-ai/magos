# apps/mac

The Mac app `Magos.app`, a Swift package. The commands run from the
root of the repository.

- `make check-mac`, on macOS only: `swift format lint --strict`,
  `plutil -lint` of `Info.plist` and of the two LaunchAgents,
  `skills-test.sh`, the test of `skills.sh` and `skills-hook.sh`,
  `swift build` of the app at the versions of `Package.resolved`, a
  check of the two rpaths of its executable (ADR 0013),
  and `swift test` of the app on the toolchain of Xcode. It checks
  `packages/protocol` too. On Linux, it skips this part and says so.
- `make app`: builds `apps/mac/.build/Magos.app`, with `magos` inside
  it, and signs it with the Apple Development certificate, or with the
  one that `make app IDENTITY=<name>` names. It also puts
  `RiveRuntime.framework` into `Contents/Frameworks`, and
  `Magos_Magos.bundle`, with the files of the built-in theme, and
  a `LICENSE-<name>` of each library into `Contents/Resources`. Open it with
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
- A debug build, as `swift run --package-path apps/mac`, connects to the
  core whose data folder `MAGOS_CORE_DATA` names, when it is set: a
  scratch core, as `magos serve --data <folder>`, with made-up data for
  a walk. A release build ignores it.
- `/usr/bin/log show --last 1d --predicate 'subsystem == "dev.kalinichenko.magos"'`
  shows the log of the app: its link to the core (category `core-link`),
  its notifications (`notifications`) and its characters (`characters`).
  Keep the path: `log` alone is a builtin of zsh in a script.
- `swift format --in-place --recursive apps/mac/Package.swift apps/mac/Sources apps/mac/Tests`
  formats the code.

The app plays the agents' characters with RiveRuntime of rive-ios, at
the exact version in `Package.swift` (ADR 0013). The first build
fetches it from GitHub, so it needs the network. The clone is large: in
a new worktree, copy the `artifacts`, `checkouts`, `repositories` and
`workspace-state.json` of another checkout's `apps/mac/.build` first,
and put the path of the worktree into the last one and into
`checkouts/rive-ios/.git/objects/info/alternates`. To move the pin, read
the release notes of rive-ios from the pinned version, walk the
rail, the tabs, the centre of the window and the sheet of a new
project again, and commit `Package.resolved`. The four tests of the
runtime in
`CharacterThemeTests` run only where there is a Metal device, as on
the macOS runner of CI.

The page of a task draws the Markdown of an agent with MarkdownView, at
the exact version in `Package.swift` (ADR 0021). To move the pin, read how
the new version draws HTML, pictures and links, count the requests of the
hostile texts of `MarkdownCleanerTests` on a local server again, look at a
long talk, and commit `Package.resolved`.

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

## The layout of Swift code

The rules hold for each Swift package of this repository, also
`packages/protocol`. They follow the Google Swift Style Guide and
Apple's sample app Backyard Birds. The count of files that gives a
target folders, and what stays at its root, are our own.

- A package keeps the layout of SwiftPM: the code of a target in
  `Sources/<target>/`, its tests in `Tests/<target>Tests/`.
- A target gets folders when it holds more than 10 Swift files. They go
  by area, as `Sessions/` or `Tray/`, never by kind, as `Views/` or
  `Models/`: what changes together stays together. Then each file goes
  into the folder of its area, and only the entry of the app, the
  `@main` type and its delegate, stays at the root of the target. A
  file that several areas use goes into the area that it is about, as
  `SessionDisplay.swift` in `Sessions/`: there is no shared folder.
- A file holds one main type, first, and has its name, as
  `SessionStore.swift`. The subviews of a view and the small types that
  serve the main type stay in its file, as `RailTile` in
  `WorkspaceRail.swift`.
- An extension that adds a conformance goes into
  `<Type>+<Protocol>.swift`.
- A file of free functions only has the name of what they do, as
  `Fold.swift`.
- A test file has the name of what it tests and `Tests`, as
  `NoticesTests.swift`.

## The text size of the content

The text of the content scales by the app's own text size (#137), as
in Messages and Mail: the centre of the window, the pages of a tab, and
the chat. Each such text goes through `contentFont(_:weight:)` of
`Settings/TextSize.swift`, on the text or on a container that holds
only text. No text of the content is smaller than the body (#149): a
line under the title of a row, a hint, a count or a note is
`contentFont()` in `.foregroundStyle(.contentSecondary)`, our grey,
darker than `.secondary`, and never `.caption1`, `.subheadline` or
`.callout`. The title of a row is `contentFont(weight: .semibold)`,
and its lines are 3 pt apart; a file in the contents of a skill or a
plugin, a path, keeps the regular weight. The header of a `Section` in
a grouped `Form` is `contentFont(.title3)`, 15 pt in the regular weight. A title
of a page keeps its larger style, as `.title2`. A symbol inside a line
of text, as the icon of a `Label`, scales with it. One font at the
root of a page would scale its controls too, so the modifier goes on
the text. A chrome view (the rail, the
tabs, the toolbar, the inspector, the bars, the sheets, the tray and
the Settings window), a control and a picture do not use it: they keep
the size of macOS. The text that a sheet shows to read is content:
the block of the contents of a skill or a plugin, and the changes of an
update with its diff (#94). The title of the sheet, its fields and its
buttons stay chrome. Code is `contentFont(.subheadline, monospaced: true)`:
the one text of the content smaller than the body. A text of an agent is
the exception: MarkdownView takes a group of fonts, so `MarkdownBody.swift`
gives it the same sizes through `TextSize.font(_:at:)`.

## Agent skills

These skills are for Swift work in this repository.
`apps/mac/skills.sh` installs them once for each computer and links
them into each checkout and worktree, as `apps/mac/README.md` tells.
Claude Code loads them when it first reads or edits a file in a Swift
folder (a folder with a `Package.swift` or an `.xcodeproj`), and Codex
in each session. With the skills of one folder loaded, the name of a
skill is plain, as `xctrace`. With those of two folders, Claude Code
names each one with the path of its folder from the start folder of the
session: `apps/mac:xctrace`, and for a worktree in a session that
started at the root of the clone,
`.claude/worktrees/<name>/apps/mac:xctrace`. Take the name from the list
of the skills in the session. The hooks in
`.claude/settings.json` run the script of the local `origin/main`, as
the last `git fetch` left it, not the one of the branch. The script
takes each of the three skills from GitHub at one commit, which was
read before it was pinned: to move a pin, read the diff from the pinned
commit first. To try a moved pin before the merge, run
`apps/mac/skills.sh` of the branch by hand; the next run of a hook
installs the pins of `origin/main` again. Never commit a copy of these
skills: the skills from Xcode and the HIG pages of `apple-design` are
Apple's text. Load each skill whose row fits the work:

| Skill | From | Load it for |
| --- | --- | --- |
| `swiftui-specialist` | Apple, in Xcode | Each edit of SwiftUI code: data flow, `@Observable`, `Environment`, the identity of `ForEach` and `List` rows, the structure of views, localization in a package, soft-deprecated APIs. On the facts of an API, it wins over the other skills. |
| `swiftui-whats-new-27` | Apple, in Xcode | The new APIs and changes of SwiftUI 27, as `@State` as a macro, ambiguous `@ViewBuilder` overloads after the SDK update, toolbar overflow, `reorderable()`, swipe actions outside `List`, `AsyncImage` with its own `URLSession`, and an `alert` from an optional item. |
| `swiftui-expert-skill` | [AvdLee/SwiftUI-Agent-Skill](https://github.com/AvdLee/SwiftUI-Agent-Skill) | The Mac: the scenes `Settings`, `MenuBarExtra` and `UtilityWindow`, which only the Mac has, how `Window` and `WindowGroup` act there, window styles and Mac views. Also a review of SwiftUI code, and an Instruments trace read by SwiftUI view. |
| `swift-concurrency` | [AvdLee/Swift-Concurrency-Agent-Skill](https://github.com/AvdLee/Swift-Concurrency-Agent-Skill) | Errors of strict concurrency: `Sendable`, `@MainActor`, actors, data races. It reads the settings of `Package.swift` first. |
| `xctrace` | Apple, in Xcode | An Instruments trace, recorded and read from the command line, when the app is slow, hangs or uses too much memory. |
| `apple-design` | [dickwu/apple-design-skill](https://github.com/dickwu/apple-design-skill) | A review of a mockup, a screenshot or a screen against Apple's Human Interface Guidelines, with quotes from them. An approved mockup, an ADR or a PDR wins over its verdict. |
