import Foundation

/// The fields of a theme's `manifest.json` that the app reads.
struct ThemeManifest: Decodable {
  struct Colour: Decodable {
    let key: String
    let hex: String
    let on: String
  }

  struct Detail: Decodable {
    let key: String
  }

  let contract: Int
  let palette: [Colour]
  let details: [Detail]
  let order: [[String]]

  static func builtIn(_ bundle: Bundle = .module) throws -> ThemeManifest {
    guard let url = bundle.url(forResource: "manifest", withExtension: "json") else {
      throw CocoaError(.fileNoSuchFile)
    }
    return try JSONDecoder().decode(ThemeManifest.self, from: Data(contentsOf: url))
  }

  /// The detail and the colour of a slot: the entry `slot` of `order`, and
  /// past it a walk of the details without the crown and of the palette.
  /// Each slot differs in detail and in colour from the one before, and no
  /// pair repeats before all of them came: where the two counts share a
  /// factor, the colour steps one further after each full round.
  // ponytail: entries of `order` before its last one can repeat before all
  // pairs came; no theme has more than the crown and one entry yet.
  func pair(_ slot: Int) -> CharacterPair? {
    if order.indices.contains(slot) {
      return pair(detail: order[slot].first, colour: order[slot].last)
    }
    guard let crown = order.first?.first, slot > 0 else { return nil }
    let walk = details.map(\.key).filter { $0 != crown }
    guard !walk.isEmpty, !palette.isEmpty else { return nil }
    let d = walk.count
    let c = palette.count
    let round = d / gcd(d, c) * c
    // The walk starts at the last entry of `order`, or with the crown alone
    // at the first detail and the colour after the crown's.
    var start = (detail: 0, colour: 0)
    var step = slot - 1
    if let last = order.last, order.count > 1 {
      start = (walk.firstIndex(of: last[0]) ?? 0, palette.firstIndex { $0.key == last[1] } ?? 0)
      step = slot - (order.count - 1)
    } else if let colour = order.first?.last {
      start.colour = (palette.firstIndex { $0.key == colour } ?? -1) + 1
    }
    let colour = palette[(start.colour + step + step / round) % c]
    return CharacterPair(
      detail: walk[(start.detail + step) % d], color: colour.hex, onColor: colour.on)
  }

  /// The main agent of a workspace: the crown in the workspace's colour,
  /// with the theme's eyes for that colour, or the rail's where the theme
  /// has none.
  func mainPair(color key: String?) -> CharacterPair? {
    guard let crown = order.first?.first else { return nil }
    let on = palette.first { $0.key == key }?.on ?? WorkspaceLook.onHex(key)
    return CharacterPair(detail: crown, color: WorkspaceLook.hex(key), onColor: on)
  }

  private func pair(detail: String?, colour key: String?) -> CharacterPair? {
    guard let detail, let colour = palette.first(where: { $0.key == key }) else { return nil }
    return CharacterPair(detail: detail, color: colour.hex, onColor: colour.on)
  }
}

private func gcd(_ a: Int, _ b: Int) -> Int {
  b == 0 ? a : gcd(b, a % b)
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
