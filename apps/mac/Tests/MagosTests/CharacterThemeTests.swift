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
  let types = Dictionary(
    try await theme.file.getProperties(of: "Agent").map { ($0.name, $0.type) },
    uniquingKeysWith: { a, _ in a })
  let contract: [String: ViewModelProperty.DataType] = [
    "color": .color, "onColor": .color, "detail": .enum, "state": .enum,
    "reduceMotion": .boolean, "nudge": .trigger, "lookX": .number, "lookY": .number,
    "hovered": .boolean, "poke": .trigger,
  ]
  for (name, type) in contract {
    #expect(types[name] == type, "\(name)")
  }
  let enums = try await theme.file.getViewModelEnums().map { Set($0.values) }
  #expect(enums.contains(Set(AgentState.allCases.map(\.rawValue))))
  #expect(enums.contains(["one", "crown", "twin", "curl", "ember", "blaze"]))
}

/// A made character holds each value that it was made with.
@MainActor @Test(.enabled(if: metal, noMetal))
func theCharacterHoldsItsValues() async throws {
  let theme = try await CharacterTheme(worker: Worker())
  let parts = try await theme.character(
    CharacterValues(
      state: .waiting, pair: try #require(CharacterTheme.slot1), reduceMotion: true,
      look: CGPoint(x: 0.5, y: -0.25), hovered: true))
  #expect(try await parts.model.value(of: EnumProperty(path: "state")) == "waiting")
  #expect(try await parts.model.value(of: BoolProperty(path: "reduceMotion")) == true)
  #expect(try await parts.model.value(of: EnumProperty(path: "detail")) == "one")
  #expect(try await parts.model.value(of: ColorProperty(path: "color")).argbValue == 0xFF3D_7BF0)
  #expect(
    try await parts.model.value(of: ColorProperty(path: "onColor")).argbValue == 0xFFFF_FFFF)
  #expect(try await parts.model.value(of: NumberProperty(path: "lookX")) == 0.5)
  #expect(try await parts.model.value(of: NumberProperty(path: "lookY")) == -0.25)
  #expect(try await parts.model.value(of: BoolProperty(path: "hovered")) == true)
}

/// A change after the load sets the values that differ.
@MainActor @Test(.enabled(if: metal, noMetal))
func aChangeSetsWhatDiffers() async throws {
  let theme = try await CharacterTheme(worker: Worker())
  let idle = CharacterValues(
    state: .idle, pair: try #require(CharacterTheme.slot1), reduceMotion: false,
    look: .zero, hovered: false)
  let parts = try await theme.character(idle)
  var waiting = idle
  waiting.state = .waiting
  parts.set(waiting, from: idle)
  #expect(try await parts.model.value(of: EnumProperty(path: "state")) == "waiting")
}

@MainActor @Test(.enabled(if: metal, noMetal))
func aThemeWithoutItsFilesThrows() async throws {
  let worker = try await Worker()
  await #expect(throws: (any Error).self) {
    try await CharacterTheme(worker: worker, bundle: Bundle(for: BundleProbe.self))
  }
}
