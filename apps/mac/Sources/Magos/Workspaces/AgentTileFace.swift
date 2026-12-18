import MagosProtocol
import SwiftUI

/// The face of an agent on a tile of 60: its flame alone, as an icon in the
/// Dock, or in initials mode its letters on a plate of 40 in its colour, as
/// the switcher's tile, at 16% in light mode and 30% in dark.
struct AgentTileFace: View {
  let name: String
  let pair: CharacterPair?
  var state: AgentState = .idle
  /// The main agent of a workspace keeps its flame in both icon modes.
  var flameOnly = false
  var hovered = false
  var poke = 0
  var nudge = 0

  @AppStorage(AgentIcons.key) private var icons = AgentIcons.characters
  @Environment(\.colorScheme) private var scheme

  /// Where the count of a tile stands from the face's corner: 4 from the
  /// corner of a plate of initials, which stands 10 in from the face's corner,
  /// and at the face's corner for a flame.
  static func badgeOffset(flameOnly: Bool, icons: AgentIcons) -> CGSize {
    icons == .initials && !flameOnly ? CGSize(width: -6, height: 6) : .zero
  }

  var body: some View {
    AgentFace(
      name: name, pair: pair, state: state, size: 60, flameOnly: flameOnly, hovered: hovered,
      poke: poke, nudge: nudge
    )
    .background {
      if icons == .initials && !flameOnly {
        RoundedRectangle(cornerRadius: 10, style: .continuous)
          .fill(
            WorkspaceLook.rgb(argb(pair?.color ?? "#8E8E93")).opacity(scheme == .dark ? 0.3 : 0.16)
          )
          .frame(width: 40, height: 40)
      }
    }
  }
}

/// The grey plate behind the face of the open tile, and the lighter one under
/// the pointer. With Increase Contrast, the open plate also gets a ring, as
/// the plate alone stands off the rail at about 1.2:1.
struct TilePlate: View {
  let open: Bool
  var hovering = false

  @Environment(\.colorScheme) private var scheme
  @Environment(\.colorSchemeContrast) private var contrast

  var body: some View {
    let dark = scheme == .dark
    let opacity = open ? (dark ? 0.14 : 0.09) : hovering ? (dark ? 0.08 : 0.05) : 0
    RoundedRectangle(cornerRadius: 12, style: .continuous)
      .fill(.primary.opacity(opacity))
      .strokeBorder(.separator, lineWidth: open && contrast == .increased ? 1 : 0)
      .frame(width: 54, height: 54)
  }
}
