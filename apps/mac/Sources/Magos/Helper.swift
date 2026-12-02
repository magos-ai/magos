import Foundation
import ServiceManagement

/// The helper `magos` in `Contents/Helpers` runs as two LaunchAgents: the core
/// and the Servo (ADR 0001). This serves development on one Mac: the copy of
/// the app that opened last takes the agents (#12). The install for a second
/// computer comes with #43.
enum Helper {
  /// What the window shows: one line for each agent.
  struct State {
    var lines: [String] = []
    var needsApproval = false
  }

  private static let agents = [
    ("The core", "dev.kalinichenko.magos.core.plist"),
    ("The Servo", "dev.kalinichenko.magos.servo.plist"),
  ]

  /// Registers each agent that is not registered. When the helper changed
  /// since the app last registered an agent, registers it again: launchd may
  /// not run a changed executable until then (`SMAppService.h`). Each agent
  /// keeps its own stamp, so an agent that fails does not restart the other
  /// one at each start. With force, it registers each enabled agent again:
  /// the app does that when the core speaks another version, or sends no
  /// overview.
  static func start(force: Bool = false) async -> State {
    // Out of a bundle, as with swift run, register() fails with a code of
    // the signature, and the window would show only that code.
    guard Bundle.main.bundleURL.pathExtension == "app" else {
      return State(lines: ["This copy of the app has no helper: build it with make app."])
    }
    let stamp = currentStamp()
    var state = State()
    for (name, plist) in agents {
      let service = SMAppService.agent(plistName: plist)
      let key = "helperStamp " + plist
      let changed = UserDefaults.standard.string(forKey: key) != stamp
      let status = service.status
      let again = status == .enabled && (changed || force)
      do {
        // Before its first registration, an agent can give notFound too.
        if again || status == .notRegistered || status == .notFound {
          if again {
            // Only after the old process is gone is it safe to register
            // again (`SMAppService.h`): the async unregister waits for it.
            try await service.unregister()
          }
          try service.register()
          UserDefaults.standard.set(stamp, forKey: key)
        }
      } catch {
        state.lines.append("\(name) is not registered: \(error.localizedDescription)")
        continue
      }
      switch service.status {
      case .enabled:
        state.lines.append("\(name) is registered.")
      case .requiresApproval:
        state.needsApproval = true
        state.lines.append("\(name) waits for your approval in Login Items.")
      default:
        state.lines.append("\(name) is not registered.")
      }
    }
    return state
  }

  /// Registers the app as a login item when this copy is not the one that it
  /// registered last, and keeps the path of this copy: a registration at
  /// each start would undo the person's turn-off in System Settings,
  /// General, Login Items, and a start of another copy does undo it. As with
  /// the agents, the copy that opened last starts at login (#12).
  static func registerLoginItem() {
    guard Bundle.main.bundleURL.pathExtension == "app" else { return }
    let key = "loginItemPath"
    let path = Bundle.main.bundlePath
    guard UserDefaults.standard.string(forKey: key) != path else { return }
    // A failed register keeps no path, so the next start tries again.
    if (try? SMAppService.mainApp.register()) != nil {
      UserDefaults.standard.set(path, forKey: key)
    }
  }

  /// The path of the helper and the date of its file: a rebuild, or another
  /// copy of the app, changes it.
  private static func currentStamp() -> String {
    let helper = Bundle.main.bundleURL.appending(path: "Contents/Helpers/magos")
    let values = try? helper.resourceValues(forKeys: [.contentModificationDateKey])
    let date = values?.contentModificationDate?.timeIntervalSince1970 ?? 0
    return "\(helper.path) \(date)"
  }
}
