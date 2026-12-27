import AppKit

/// Owns the objects of the app, and starts them once: first the agents
/// (`Helper.swift`), then the connection to the core, so that the app never
/// talks to the core of an older copy that launchd still runs.
@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
  let agents = Agents()
  /// The commands of the stores go through the link, which is made after them.
  private(set) lazy var store: SessionStore = SessionStore(
    send: { [unowned self] in await self.link.send($0, id: $1) },
    read: { [unowned self] in await self.link.read($0) })
  private(set) lazy var workspaces: WorkspaceStore = WorkspaceStore(
    send: { [unowned self] in await self.link.send($0, id: $1) },
    fetch: { [unowned self] in await self.link.fetch($0) })
  private(set) lazy var link = CoreLink(store: store, workspaces: workspaces, agents: agents)
  /// The checks of new versions of the skills and plugins, and the reads of
  /// a link: they outlive a close of the window.
  private(set) lazy var checks = LibraryChecks { [unowned self] in await self.link.inspect($0) }
  private(set) lazy var notifier = Notifier(store: store)
  /// The places of the window. The app holds them, so that the tabs and the
  /// page stacks outlive a close of the window.
  private(set) lazy var places = WindowPlaces(workspaces: workspaces, sessions: store)

  /// The appearance is set before the first window, so that no window
  /// opens in the other one. The delegate of the notifications is set before
  /// the launch ends, so that a click on a notification that opens the app
  /// reaches it.
  func applicationWillFinishLaunching(_ notification: Notification) {
    NSApp.appearance = AppAppearance.stored().appearance
    // Out of a bundle, UNUserNotificationCenter stops the process.
    if Bundle.main.bundleURL.pathExtension == "app" {
      notifier.start()
    }
  }

  func applicationDidFinishLaunching(_ notification: Notification) {
    store.changed.append { [weak self] _ in self?.updateBadge() }
    // ⌘= makes the text bigger too: AppKit matches the ⌘+
    // of the menu only with Shift on a US keyboard, and SwiftUI drops a
    // hidden twin of a menu item.
    NSEvent.addLocalMonitorForEvents(matching: .keyDown) { event in
      let defaults = UserDefaults.standard
      guard TextSize.isBiggerKey(event),
        let bigger = TextSize.step(from: defaults.double(forKey: TextSize.key), by: 1)
      else { return event }
      defaults.set(bigger, forKey: TextSize.key)
      return nil
    }
    Helper.registerLoginItem()
    // At login the app opens no window: the tray, the badge and the
    // notifications work, and the tray or the Dock icon opens it.
    if !Self.launchedAtLogin() {
      store.show(nil)
    }
    Task {
      agents.state = await Helper.start()
      link.start()
    }
  }

  /// The app runs on in the tray when its window closes.
  func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
    false
  }

  /// A click on the Dock icon with no window open opens the window, with
  /// the session that was selected.
  func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows: Bool) -> Bool {
    if !hasVisibleWindows {
      store.wantsWindow = true
    }
    return true
  }

  /// The Dock badge counts the open questions of the sessions that wait.
  private func updateBadge() {
    let count = store.openQuestionCount
    NSApp.dockTile.badgeLabel = count > 0 ? String(count) : nil
  }

  /// Whether macOS opened the app at login: the Apple event that opens it
  /// then says so. Apple does not document that SMAppService.mainApp sets
  /// it; the hand check of #16 proves it at a real login.
  private static func launchedAtLogin() -> Bool {
    guard let event = NSAppleEventManager.shared().currentAppleEvent else { return false }
    return event.eventID == kAEOpenApplication
      && event.paramDescriptor(forKeyword: keyAEPropData)?.enumCodeValue
        == keyAELaunchedAsLogInItem
  }
}
