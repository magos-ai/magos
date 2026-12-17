import MagosProtocol
import SwiftUI

/// The face of an agent on a tile of 48: its flame alone, as an icon in the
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

  var body: some View {
    AgentFace(
      name: name, pair: pair, state: state, size: 48, flameOnly: flameOnly, hovered: hovered,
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
