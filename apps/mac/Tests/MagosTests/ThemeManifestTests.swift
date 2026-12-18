import Foundation
import Testing

@testable import Magos

/// A theme of a crown and four details, with eight colours: 4 and 8 share a
/// factor, so a plain walk of both lists would repeat a pair after 8 slots.
private let madeUp = ThemeManifest(
  contract: 1,
  palette: (0..<8).map {
    ThemeManifest.Colour(key: "c\($0)", hex: String(format: "#0000%02X", $0), on: "#FFFFFF")
  },
  details: ["crown", "a", "b", "c", "d"].map(ThemeManifest.Detail.init),
  order: [["crown", "c0"]])

/// Each slot after the first differs in detail and in colour from the one
/// before, and never wears the crown.
private func checkNeighbours(_ pairs: [CharacterPair], crown: String) {
  #expect(!pairs.contains { $0.detail == crown })
  for (a, b) in zip(pairs, pairs.dropFirst()) {
    #expect(a.detail != b.detail)
    #expect(a.color != b.color)
  }
}

@Test func theManifestGivesSlotOne() throws {
  let manifest = try ThemeManifest.builtIn()
  #expect(manifest.contract == 1)
  #expect(argb("#3D7BF0") == 0xFF3D_7BF0)
}

/// Past `order`, the built-in theme gives 45 different pairs, then repeats.
@Test func slotsPastOrderKeepTheRulesOfTheBuiltInTheme() throws {
  let manifest = try ThemeManifest.builtIn()
  let pairs = try (1...46).map { try #require(manifest.pair($0)) }
  #expect(pairs[0] == CharacterPair(detail: "one", color: "#3D7BF0", onColor: "#FFFFFF"))
  checkNeighbours(pairs, crown: "crown")
  #expect(Set(pairs.prefix(45).map { $0.detail + $0.color }).count == 45)
  #expect(pairs.prefix(45).contains(pairs[45]))
}

@Test func slotsPastOrderKeepTheRulesWithACommonFactor() throws {
  let pairs = try (1...33).map { try #require(madeUp.pair($0)) }
  checkNeighbours(pairs, crown: "crown")
  #expect(pairs[0].color != "#000000")
  #expect(Set(pairs.prefix(32).map { $0.detail + $0.color }).count == 32)
  #expect(pairs.prefix(32).contains(pairs[32]))
}

/// The main agent of a workspace wears the crown in the workspace's colour,
/// with the theme's eyes for that colour, or the rail's where the theme has
/// none.
@Test func theMainAgentWearsTheWorkspaceColour() throws {
  let manifest = try ThemeManifest.builtIn()
  #expect(
    manifest.mainPair(color: "indigo")
      == CharacterPair(detail: "crown", color: "#5B5FE8", onColor: "#FFFFFF"))
  #expect(manifest.mainPair(color: "green")?.onColor == "#FFFFFF")
  #expect(madeUp.mainPair(color: "amber")?.onColor == "#62420E")
}

/// The glyph of a workspace takes a dark tone of the light colours and of
/// the grey of no colour, where white is under 3:1.
@Test func glyphsTakeADarkToneOfLightColours() {
  let tones: [String?: String] = [
    "amber": "#62420E", "orange": "#663113", "green": "#134824", "teal": "#084A42",
    nil: "#4E4E51", "unknown": "#4E4E51",
  ]
  for (key, tone) in tones {
    #expect(WorkspaceLook.onHex(key) == tone)
  }
  #expect(WorkspaceLook.onHex("indigo") == "#FFFFFF")
  #expect(WorkspaceLook.hex("indigo") == "#5B5FE8")
}

/// The sheet offers each detail but the crown, and each colour of the
/// palette.
@Test func shapesHoldNoCrown() throws {
  let manifest = try ThemeManifest.builtIn()
  #expect(manifest.shapes == ["one", "twin", "curl", "ember", "blaze"])
  #expect(manifest.palette.count == 9)
}
