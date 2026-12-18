import SwiftUI

/// The colour and the glyph of a workspace, by the keys of the theme's
/// palette. These colours do not change with the appearance.
enum WorkspaceLook {
  private static let palette: [(key: String, hex: UInt32)] = [
    ("red", 0xEF4560), ("orange", 0xFF7A2F), ("amber", 0xF5A623), ("green", 0x2FB45A),
    ("teal", 0x14B8A6), ("indigo", 0x5B5FE8), ("violet", 0x8A5CF5), ("pink", 0xF04FA0),
  ]
  /// The keys of the sheet, in its order.
  static let colors = palette.map(\.key)
  /// The keys of the sheet, in its order. "tray" is for "Other" only.
  static let glyphs = ["briefcase", "house", "sparkle", "chart", "heart", "book"]

  /// The SF Symbol of a glyph key; nil for an unknown key.
  private static func symbol(_ key: String?) -> String? {
    guard let key, glyphs.contains(key) || key == "tray" else { return nil }
    return key == "chart" ? "chart.line.uptrend.xyaxis" : key
  }

  /// The colour of `0xRRGGBB`; a higher byte is ignored.
  static func rgb(_ value: UInt32) -> Color {
    Color(
      red: Double((value >> 16) & 0xFF) / 255, green: Double((value >> 8) & 0xFF) / 255,
      blue: Double(value & 0xFF) / 255)
  }

  /// The colour of a key; an unknown or missing key is grey.
  static func color(_ key: String?) -> Color {
    rgb(value(key))
  }

  /// The colour of a key as `#RRGGBB`, for the theme of the characters.
  static func hex(_ key: String?) -> String {
    String(format: "#%06X", value(key))
  }

  /// The colour of the glyph on a tile of that colour, as `#RRGGBB`: on the
  /// light colours and on the grey of no colour, where white is under the
  /// 3:1 of a glyph, a dark tone of the tile's colour, its red, green and
  /// blue at 40%: 3.9–4.8:1, softer than near-black.
  static func onHex(_ key: String?) -> String {
    let light = ["amber", "orange", "green", "teal"].contains(key)
    guard light || !palette.contains(where: { $0.key == key }) else { return "#FFFFFF" }
    let tone = [16, 8, 0].reduce(UInt32(0)) { tone, shift in
      tone | UInt32((Double((value(key) >> shift) & 0xFF) * 0.4).rounded()) << shift
    }
    return String(format: "#%06X", tone)
  }

  /// The colour of the glyph on a tile of that colour.
  static func onColor(_ key: String?) -> Color {
    rgb(argb(onHex(key)))
  }

  private static func value(_ key: String?) -> UInt32 {
    palette.first { $0.key == key }?.hex ?? 0xC4C4CA
  }

  /// The outline of a glyph, or for an unknown key the first letter of the
  /// name. The caller sets the colour.
  @ViewBuilder
  static func glyph(_ key: String?, name: String, size: CGFloat = 20) -> some View {
    Group {
      if let symbol = symbol(key) {
        Image(systemName: symbol).font(.system(size: size))
      } else {
        Text(name.first.map { String($0).uppercased() } ?? "")
          .font(.system(size: size, weight: .semibold))
      }
    }
    .frame(width: size, height: size)
  }
}
