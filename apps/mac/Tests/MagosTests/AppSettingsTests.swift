import AppKit
import Testing

@testable import Magos

/// Auto gives the appearance back to macOS; Light and Dark set it.
@Test func appearanceSetsTheAppsAppearance() {
  #expect(AppAppearance.auto.appearance == nil)
  #expect(AppAppearance.light.appearance?.name == .aqua)
  #expect(AppAppearance.dark.appearance?.name == .darkAqua)
}

/// No value, or one that is no case, starts the app in Auto.
@Test func storedAppearanceFallsBackToAuto() {
  let defaults = MemoryDefaults()
  #expect(AppAppearance.stored(in: defaults) == .auto)
  defaults.set("sepia", forKey: AppAppearance.key)
  #expect(AppAppearance.stored(in: defaults) == .auto)
  defaults.set("dark", forKey: AppAppearance.key)
  #expect(AppAppearance.stored(in: defaults) == .dark)
}
