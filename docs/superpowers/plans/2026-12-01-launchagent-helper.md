# The helper as two LaunchAgents Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `make app` puts `magos` and two LaunchAgent plists into a
signed `Magos.app`, and the app registers the core and the Servo with
`SMAppService` at each start.

**Architecture:** The plists live in `apps/mac/LaunchAgents/` and run
`magos serve` and `magos servo` with their default folders. `make app`
copies them and the helper, built for darwin/arm64, into the bundle,
and signs it. A new file
`apps/mac/Sources/Magos/Helper.swift` registers the agents, and
registers them again when the helper changed; the window shows their
state. No Go code changes.

**Tech Stack:** Go 1.27.4, Swift 6.4, SwiftUI, ServiceManagement
(`SMAppService`), `codesign` and `plutil` of the Command Line Tools.

**Spec:** `docs/superpowers/specs/2026-12-01-launchagent-helper-design.md`,
approved on 2026-12-01.

## Global Constraints

- For development on the owner's Mac only (the spec, *The owner's
  decision*). No install step, no fixed path.
- The labels: `dev.kalinichenko.magos.core` and
  `dev.kalinichenko.magos.servo`. The helper's signing identifier:
  `dev.kalinichenko.magos.helper`. The app's bundle id stays
  `dev.kalinichenko.magos`.
- The logs: `/tmp/magos-core.log` and `/tmp/magos-servo.log`.
- The signature: `IDENTITY ?= Apple Development`, hardened runtime, no
  timestamp, as in the spike of #3.
- `make check` does not sign and does not run `make app`: CI has no
  certificate.
- No new dependency. `swift format lint --strict` passes.

## Review Focus

1. The app runs from a bundle with no helper (`swift run`, or the
   build of `make check`): the window says to build with `make app`,
   and the app does not crash.
2. The person turned an agent off in Login Items: the window says so,
   and a button opens Login Items.
3. A rebuild while the agents run: the old core can still hold the
   lock of its folder when the new one starts. The new one stops, and
   launchd starts it again within 10 s.
4. No Apple Development certificate on the Mac: `make app` stops at
   `codesign` with its error, and `CLAUDE.md` names the intermediate
   certificate that it needs.
5. Two copies of the app, in two checkouts: the one that opened last
   takes the agents, because the stamp holds the path of the bundle.

Each line is checked by hand in Task 2, step 4: the app package has no
test target, and these paths need launchd and a signed bundle.

---

### Task 1: The bundle

**Files:**
- Create: `apps/mac/LaunchAgents/dev.kalinichenko.magos.core.plist`
- Create: `apps/mac/LaunchAgents/dev.kalinichenko.magos.servo.plist`
- Modify: `Makefile` (`check-mac`, `app`)

**Interfaces:**
- Produces: `Contents/Helpers/magos` and
  `Contents/Library/LaunchAgents/<label>.plist` in
  `apps/mac/.build/Magos.app`.

- [ ] **Step 1: Write the two plists.** Keys: `Label`,
  `BundleProgram` = `Contents/Helpers/magos`, `ProgramArguments` =
  `magos serve` or `magos servo`, `AssociatedBundleIdentifiers` =
  `dev.kalinichenko.magos`, `RunAtLoad` and `KeepAlive` true,
  `StandardErrorPath` as in *Global Constraints*.
- [ ] **Step 2: `check-mac` lints them.** `plutil -lint
  apps/mac/Info.plist apps/mac/LaunchAgents/*.plist`.
- [ ] **Step 3: `make app` builds and signs.** It copies the plists,
  builds `magos` with `CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go -C apps/magos build -trimpath
  -ldflags="-s -w"` to the absolute path of the helper, signs the
  helper with `-i dev.kalinichenko.magos.helper` and then the app, and
  runs `codesign --verify --deep --strict`.
- [ ] **Step 4: Check.** Run: `make app && codesign -dv
  apps/mac/.build/Magos.app/Contents/Helpers/magos`. Expected:
  `Identifier=dev.kalinichenko.magos.helper` and a `TeamIdentifier`
  that is not `not set`. Run: `make check-mac`. Expected: pass.
- [ ] **Step 5: Commit** `feat: build magos and its LaunchAgents into a signed Magos.app`.

### Task 2: The registration

**Files:**
- Create: `apps/mac/Sources/Magos/Helper.swift`
- Modify: `apps/mac/Sources/Magos/MagosApp.swift`

**Interfaces:**
- Consumes: the plist names of Task 1.
- Produces: `enum Helper` with
  `@MainActor static func start() async -> Helper.State`, and
  `struct Helper.State { var lines: [String]; var needsApproval: Bool }`.

- [ ] **Step 1: `Helper.start()`.** The stamp is the path of the
  bundle and the modification date of `Contents/Helpers/magos`, kept
  in `UserDefaults` under `helperStamp`. For each plist, by its status:
  - `.notFound` or `.requiresApproval`: no call.
  - `.notRegistered`: `register()`.
  - `.enabled`, and the stamp changed: `await unregister()`, then
    `register()`.
  - `.enabled`, and the same stamp: no call.

  Save the stamp only when no call threw. Then one line for each
  agent, from its status after the calls: "The core is registered.",
  "The core waits for your approval in Login Items.", "The core is not
  in this bundle: build the app with make app.", or the error of the
  call that threw. `needsApproval` is true when an agent ends in
  `.requiresApproval`.
- [ ] **Step 2: The window.** `MagosApp` shows the lines under
  "Magos", runs `Helper.start()` in `.task`, and shows the button
  "Open Login Items" (`SMAppService.openSystemSettingsLoginItems()`)
  when `needsApproval`.
- [ ] **Step 3: Check the build.** Run: `make check-mac`. Expected:
  pass.
- [ ] **Step 4: Check by hand,** with the Review Focus. Open the app:
  `launchctl print gui/$(id -u)/dev.kalinichenko.magos.core` shows
  `state = running`, and the same for the Servo; the core log shows
  the Servo's connection. Quit the app: both still run. `kill -9` the
  core: a new pid within 10 s. Change the first log line of
  `apps/magos/main.go` for a moment, `make app`, open the app: new
  pids, and the changed line in `/tmp/magos-core.log`; then undo the
  change. Run the app with no helper (`swift run --package-path
  apps/mac`): the window says to build with `make app`. Write the
  results into the description of the pull request.
- [ ] **Step 5: Commit** `feat: register the core and the Servo as LaunchAgents at the app's start`.

### Task 3: The docs

**Files:**
- Modify: `CLAUDE.md`, `docs/ARCHITECTURE.md`,
  `docs/adr/0001-one-go-program-and-native-apps.md`,
  `docs/pdr/0022-install.md`

- [ ] **Step 1:** `CLAUDE.md`: what `make app` builds and signs,
  `IDENTITY`, the intermediate certificate G3, that opening the app
  starts the agents, the logs in `/tmp`, and how to turn the agents
  off (System Settings, General, Login Items).
- [ ] **Step 2:** `docs/ARCHITECTURE.md`: the bird's-eye view and the
  codemap of `apps/mac` name the helper, the two agents and
  `LaunchAgents/`.
- [ ] **Step 3:** ADR 0001: "(#12)" for the core that opens the app
  becomes "(#68)" in *Decision* and *Consequences*, with a line under
  `## Updates`.
- [ ] **Step 4:** PDR 0022: a line under a new `## Checked`: until a
  second computer or the first release, the helper serves development
  on the owner's Mac, and #43 does the install properly.
- [ ] **Step 5: Commit** `docs: describe the helper as two LaunchAgents of Magos.app`.
