import SwiftUI

/// The colour and the glyph of a workspace, by the keys of the theme's
/// palette. These colours do not change with the appearance.
enum WorkspaceLook {
  /// The keys of the sheet, in its order.
  static let colors = ["red", "orange", "amber", "green", "teal", "indigo", "violet", "pink"]
  /// The keys of the sheet, in its order. "tray" is for "Other" only.
  static let glyphs = ["briefcase", "house", "sparkle", "chart", "heart", "book"]

  private static let hex: [String: UInt32] = [
    "red": 0xEF4560, "orange": 0xFF7A2F, "amber": 0xF5A623, "green": 0x2FB45A,
    "teal": 0x14B8A6, "indigo": 0x5B5FE8, "violet": 0x8A5CF5, "pink": 0xF04FA0,
  ]
  private static let symbols = [
    "briefcase": "briefcase", "house": "house", "sparkle": "sparkle",
    "chart": "chart.line.uptrend.xyaxis", "heart": "heart", "book": "book", "tray": "tray",
  ]

  private static func rgb(_ value: UInt32) -> Color {
    Color(
      red: Double((value >> 16) & 0xFF) / 255, green: Double((value >> 8) & 0xFF) / 255,
      blue: Double(value & 0xFF) / 255)
  }

  /// The colour of a key; an unknown or missing key is grey.
  static func color(_ key: String?) -> Color {
    rgb(key.flatMap { hex[$0] } ?? 0xC4C4CA)
  }

  /// The colour of the glyph on a tile of that colour.
  static func onColor(_ key: String?) -> Color {
    key == "amber" ? rgb(0x1E2030) : .white
  }

  /// The outline of a glyph, or for an unknown key the first letter of the
  /// name. The caller sets the colour.
  @ViewBuilder
  static func glyph(_ key: String?, name: String) -> some View {
    if let symbol = key.flatMap({ symbols[$0] }) {
      Image(systemName: symbol)
        .font(.system(size: 20))
        .frame(width: 20, height: 20)
    } else {
      Text(name.first.map { String($0).uppercased() } ?? "")
        .font(.system(size: 20, weight: .semibold))
        .frame(width: 20, height: 20)
    }
  }
}

/// The face of a tile: the colour of the workspace and its glyph.
struct WorkspaceTileFace: View {
  let name: String
  let color: String?
  let glyph: String?
  var radius: CGFloat = 11

  var body: some View {
    RoundedRectangle(cornerRadius: radius, style: .continuous)
      .fill(WorkspaceLook.color(color))
      .frame(width: 38, height: 38)
      .overlay {
        WorkspaceLook.glyph(glyph, name: name)
          .foregroundStyle(WorkspaceLook.onColor(color))
      }
  }
}
