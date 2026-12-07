import MagosProtocol
import SwiftUI

/// The face of an agent at a size: its flame, or its initials, by the
/// setting. A face on the rail or a tab looks ahead: only the centre's
/// character follows the pointer, so a move of the pointer wakes one view.
struct AgentFace: View {
  let name: String
  let pair: CharacterPair?
  let state: AgentState
  let size: CGFloat
  /// The main agent of a workspace keeps its flame: its initials would
  /// repeat the switcher's letter.
  var flameOnly = false
  /// The size of the initials: 14 on a tile, 11 on a tab.
  var letterSize: CGFloat = 14
  var hovered = false
  /// Each change fires `poke` once.
  var poke = 0
  /// Each change fires `nudge` once.
  var nudge = 0

  @AppStorage(AgentIcons.key) private var icons = AgentIcons.characters
  @Environment(\.colorScheme) private var scheme

  var body: some View {
    if icons == .initials && !flameOnly {
      Text(initials(of: name))
        .font(.system(size: letterSize, weight: .semibold))
        .foregroundStyle(letters)
        .frame(width: size, height: size)
    } else {
      AgentCharacter(
        state: state, pair: pair, size: size, look: false, hovered: hovered, poke: poke,
        nudge: nudge)
    }
  }

  /// The agent's colour mixed with 45% black in light mode, 45% white in
  /// dark.
  private var letters: Color {
    let colour = WorkspaceLook.rgb(argb(pair?.color ?? "#8E8E93"))
    return colour.mix(with: scheme == .dark ? .white : .black, by: 0.45)
  }
}

/// How the window draws the agents of the projects and the tabs.
enum AgentIcons: String {
  case characters, initials

  static let key = "agentIcons"
}

/// The first letters of the first two words of a name, or the first two
/// letters of a one-word name, in capitals.
func initials(of name: String) -> String {
  let words = name.split(whereSeparator: \.isWhitespace)
  guard words.count > 1 else {
    return words.first.map { String($0.prefix(2)).uppercased() } ?? ""
  }
  return words.prefix(2).compactMap(\.first).map(String.init).joined().uppercased()
}

extension View {
  /// The count on the top-trailing corner, above 0; else, in initials mode,
  /// the dot of a session that waits with no question. With flames, the
  /// waiting pose shows that wait.
  func cornerBadge(count: Int, waits: Bool, offset: CGSize = CGSize(width: 7, height: -7))
    -> some View
  {
    modifier(CornerBadge(count: count, waits: waits, offset: offset))
  }
}

private struct CornerBadge: ViewModifier {
  let count: Int
  let waits: Bool
  let offset: CGSize
  @AppStorage(AgentIcons.key) private var icons = AgentIcons.characters

  func body(content: Content) -> some View {
    content.overlay(alignment: .topTrailing) {
      if count > 0 {
        CountBadge(count: count).offset(offset)
      } else if waits && icons == .initials {
        WaitDot().offset(x: offset.width / 2, y: offset.height / 2)
      }
    }
  }
}

/// The count of a tile or a tab: 16 tall, at least 16 wide, in the accent
/// colour. The label of its tile or tab says the count.
struct CountBadge: View {
  let count: Int

  var body: some View {
    Text("\(count)")
      .font(.system(size: 10, weight: .bold))
      .foregroundStyle(.white)
      .padding(.horizontal, 4)
      .frame(minWidth: 16, minHeight: 16)
      .background(Color.accentColor, in: Capsule())
      .accessibilityHidden(true)
  }
}

/// The 8 pt dot of a session that waits with no question, in the accent
/// colour, which marks the person's move.
struct WaitDot: View {
  var body: some View {
    Circle()
      .fill(Color.accentColor)
      .frame(width: 8, height: 8)
      .accessibilityHidden(true)
  }
}
