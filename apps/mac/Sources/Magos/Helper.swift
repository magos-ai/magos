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
  /// since the last registration, registers each agent again: launchd may
  /// not run a changed executable until then (`SMAppService.h`).
  static func start() -> State {
    // Out of a bundle, as with swift run, register() fails with a code of
    // the signature, and the window would show only that code.
    guard Bundle.main.bundleURL.pathExtension == "app" else {
      return State(lines: ["This copy of the app has no helper: build it with make app."])
    }
    let stamp = currentStamp()
    let changed = UserDefaults.standard.string(forKey: "helperStamp") != stamp
    var state = State()
    var failed = false
    for (name, plist) in agents {
      let service = SMAppService.agent(plistName: plist)
      var problem: String?
      do {
        switch service.status {
        // Before its first registration, an agent can give notFound too.
        case .notRegistered, .notFound:
          try service.register()
        case .enabled where changed:
          try service.unregister()
          try service.register()
        default:
          break
        }
      } catch {
        failed = true
        problem = error.localizedDescription
      }
      if let problem {
        state.lines.append("\(name) is not registered: \(problem)")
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
    if !failed {
      UserDefaults.standard.set(stamp, forKey: "helperStamp")
    }
    return state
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
