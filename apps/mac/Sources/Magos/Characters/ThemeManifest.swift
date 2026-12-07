import Foundation

/// The fields of a theme's `manifest.json` that the app reads.
struct ThemeManifest: Decodable {
  struct Colour: Decodable {
    let key: String
    let hex: String
    let on: String
  }

  let contract: Int
  let palette: [Colour]
  let order: [[String]]

  static func builtIn(_ bundle: Bundle = .module) throws -> ThemeManifest {
    guard let url = bundle.url(forResource: "manifest", withExtension: "json") else {
      throw CocoaError(.fileNoSuchFile)
    }
    return try JSONDecoder().decode(ThemeManifest.self, from: Data(contentsOf: url))
  }

  /// The detail and the colour of a slot: the entry `slot` of `order`.
  func pair(_ slot: Int) -> CharacterPair? {
    guard order.indices.contains(slot), order[slot].count == 2,
      let colour = palette.first(where: { $0.key == order[slot][1] })
    else { return nil }
    return CharacterPair(detail: order[slot][0], color: colour.hex, onColor: colour.on)
  }
}

/// A detail and a colour of a theme, the colours as `#RRGGBB`.
struct CharacterPair: Equatable {
  let detail: String
  let color: String
  let onColor: String
}

/// `#RRGGBB` as an opaque ARGB number: `#3D7BF0` is `0xFF3D7BF0`.
func argb(_ hex: String) -> UInt32 {
  0xFF00_0000 | (UInt32(hex.dropFirst(), radix: 16) ?? 0)
}
