import SwiftUI

/// The face of a tile: the colour of the workspace and its glyph.
struct WorkspaceTileFace: View {
  let name: String
  let color: String?
  let glyph: String?

  var body: some View {
    RoundedRectangle(cornerRadius: 11, style: .continuous)
      .fill(WorkspaceLook.color(color))
      .frame(width: 38, height: 38)
      .overlay {
        WorkspaceLook.glyph(glyph, name: name)
          .foregroundStyle(WorkspaceLook.onColor(color))
      }
  }
}
