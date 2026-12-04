import Foundation
import Metal
import RiveRuntime
import Testing

@testable import Magos

/// The Rive runtime draws with Metal: a runner with no GPU skips the tests
/// that make a `Worker`.
private let metal = MTLCreateSystemDefaultDevice() != nil
private let noMetal: Comment = "no Metal device: the Rive runtime cannot run here"

/// Its bundle is the test bundle, which holds no theme.
private final class BundleProbe {}

@Test func theManifestGivesSlotOne() throws {
  let manifest = try ThemeManifest.builtIn()
  #expect(manifest.contract == 1)
  #expect(manifest.pair(1) == CharacterPair(detail: "one", color: "#3D7BF0", onColor: "#FFFFFF"))
  #expect(argb("#3D7BF0") == 0xFF3D_7BF0)
}

/// The app's runtime opens the committed theme, and its view model takes each
/// property and each value that the app sets (contract 1, ADR 0007).
@MainActor @Test(.enabled(if: metal, noMetal))
func theBuiltInThemeKeepsContract1() async throws {
  let theme = try await CharacterTheme(worker: Worker())
  #expect(try await theme.file.getArtboardNames().contains("Agent"))
  let names = Set(try await theme.file.getProperties(of: "Agent").map(\.name))
  #expect(
    names.isSuperset(of: [
      "color", "onColor", "detail", "state", "reduceMotion", "nudge", "lookX", "lookY",
      "hovered", "poke",
    ]))
  let enums = try await theme.file.getViewModelEnums().map { Set($0.values) }
  #expect(enums.contains(Set(AgentState.allCases.map(\.rawValue))))
  #expect(enums.contains(["one", "crown", "twin", "curl", "ember", "blaze"]))
}

/// A character loads in its pose only when its values are set before its
/// first frame.
@MainActor @Test(.enabled(if: metal, noMetal))
func theValuesAreSetBeforeTheFirstFrame() async throws {
  let theme = try await CharacterTheme(worker: Worker())
  let parts = try await theme.character(
    CharacterValues(
      state: .waiting, pair: try #require(CharacterTheme.slot1), reduceMotion: true,
      look: .zero, hovered: false))
  #expect(try await parts.model.value(of: EnumProperty(path: "state")) == "waiting")
  #expect(try await parts.model.value(of: BoolProperty(path: "reduceMotion")) == true)
  #expect(try await parts.model.value(of: EnumProperty(path: "detail")) == "one")
  #expect(try await parts.model.value(of: ColorProperty(path: "color")).argbValue == 0xFF3D_7BF0)
  #expect(
    try await parts.model.value(of: ColorProperty(path: "onColor")).argbValue == 0xFFFF_FFFF)
}

@MainActor @Test(.enabled(if: metal, noMetal))
func aThemeWithoutItsFilesThrows() async throws {
  let worker = try await Worker()
  await #expect(throws: (any Error).self) {
    try await CharacterTheme(worker: worker, bundle: Bundle(for: BundleProbe.self))
  }
}
