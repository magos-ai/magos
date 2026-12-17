import SwiftUI

/// The face of a workspace's tile, on the rail and in the sheet of a new
/// workspace: the colour of the workspace and its glyph.
struct WorkspaceTileFace: View {
  let name: String
  let color: String?
  let glyph: String?

  var body: some View {
    RoundedRectangle(cornerRadius: 10, style: .continuous)
      .fill(WorkspaceLook.color(color))
      .frame(width: 40, height: 40)
      .overlay {
        WorkspaceLook.glyph(glyph, name: name)
          .foregroundStyle(WorkspaceLook.onColor(color))
      }
  }
}
