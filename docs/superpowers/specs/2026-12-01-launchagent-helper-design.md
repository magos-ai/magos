# The helper as two LaunchAgents, for development (#12)

- Date: 2026-12-01
- Issue: #12 Package magos as a LaunchAgent inside Magos.app
- Status: approved by the owner on 2026-12-01

## The start of the feature

**Problem:** The core and the Servo run only while the person keeps
`magos serve` and `magos servo` open in two terminals. When a terminal
closes, the Mac restarts or a process stops, nothing starts them again.

**Touches:**

- `Makefile:48`: `make app` builds `Magos.app` with no helper and no
  signature.
- `apps/mac/Sources/Magos/MagosApp.swift:5`: one window that does no
  work.
- `apps/magos/main.go:79`: each role has a default data folder, so a
  plist can start it with no flags.
- `apps/magos/main.go:112`: the roles log to stderr only.
- `apps/magos/internal/core/conn.go:68`: the core answers
  `versionMismatch` to a hello of another version.

## The product report

The full depth: two readers, Fable and Codex, each with a web search,
merged in the main session on 2026-12-01.

**Verdict:** do it

**Why:** M1 has one user, the owner, and the line of M1 on a reboot and
`kill -9` needs launchd. #13 and #14 wait on it. The spike of #3 took
the risk: the agents registered with no approval, and launchd started
a killed core again 26 ms later. The cost is 0: the free certificate
is valid until 2027-11-27. `unregister()` undoes it. The benefit today
is small, because the Servo runs only the scripted harness; it grows
with #10 and #14.

**Options:**

1. (recommended) Narrow: the helper and two plists in the bundle, a
   signature, and the registration in the app.
2. A plain plist in `~/Library/LaunchAgents`: a few hours, but against
   ADR 0001, and #43 throws it away.
3. Defer until #10: #13 and half of #14 wait, and the faults of
   launchd show late.

**Rests on:** a session inside Magos can rebuild Magos and not stop the
core that it runs on for good.

**Touches decisions:** ADR 0001, "A helper inside the app": the ground
holds. Its sentence "The core opens the app in the background when it
needs a macOS tool (#12)" gives #12 a part that the issue does not ask
for, and the app has no macOS tool yet. PDR 0022: the decision holds;
a line under its *Checked* records that #12 serves development only.

**Readers disagree:** Codex checks both roles through the protocol;
Fable checks the core only. Codex keeps the opening of the app for a
macOS tool in #12; Fable moves it to the issue of the first tool.

**Sources:** `SMAppService.h` in the macOS SDK ("If an app updates
either the plist or the executable for a LaunchAgent …, the
SMAppService must be re-registered … It is recommended to also call
unregister before re-registering if the executable has been changed");
Apple Developer Forums,
[783433](https://developer.apple.com/forums/thread/783433) and
[768592](https://developer.apple.com/forums/thread/768592); the result
of #3.

## The owner's decision

On 2026-12-01 the owner chose the simple way: in M1 the helper serves
development and local tests on the owner's Mac. The install for a
second computer is done properly with the installer (#43).

## Approaches

- **The app registers the agents, from any copy** (chosen): the copy
  of the app that opened last takes the agents. No install step.
- **One fixed install path** (`make install` to
  `/Applications/Magos.app`, and only that copy registers): safer when
  several checkouts build the app, but an install step that M1 does
  not need yet. Moved to #43.
- **The helper restarts itself when its file changes:** against
  Apple's rule above, as an exit does not register the agents again.

## The design

- `make app` builds `magos` for darwin/arm64 into
  `Contents/Helpers/magos`, copies two plists into
  `Contents/Library/LaunchAgents/`, and signs the helper and the app
  with the Apple Development certificate. `IDENTITY` names another
  one. An ad-hoc signature is not for daily use (#3).
- The plists `dev.kalinichenko.magos.core` and
  `dev.kalinichenko.magos.servo` run `magos serve` and `magos servo`
  with their default folders and `--log`, with `RunAtLoad` and
  `KeepAlive`. With `--log`, a role writes its log, and a crash of the
  Go runtime, to the file `log` in its data folder, with the mode 0600.
  It does not follow a symbolic link there.
- At each start, the app registers each agent that is not registered.
  When the helper changed since the app last registered that agent, by
  the path of the bundle and the date of the file, it runs
  `unregister()` and then `register()` for that agent.
- The window shows the state of the two agents and the error at the
  app's start. When macOS waits for an approval, a button opens Login
  Items.

## Changed in the review

The design first sent the stderr of the agents to `/tmp/magos-core.log`
and `/tmp/magos-servo.log`, with no change of the Go code. The review
showed that launchd follows a symbolic link at that path: another user
of the Mac could make the agents write their log into any file of the
person. So the roles got `--log`. The data folder of an agent is in
the person's Library, which other users cannot open. A data folder that
another user made stays #65.

## Out of #12

- A fixed install path, and a check at the start of the app that the
  core answers: #43.
- The check of the protocol version of the running core: #15, where
  the app first connects to the core.
- The core opens the app in the background for a macOS tool: #68.

## How we know it works

By hand on the owner's Mac: open the app, and both agents run; quit
the app, and they still run; `kill -9` the core, and launchd starts it
again; rebuild with a change, open the app, and the new helper runs.
The pull request gives the results.
