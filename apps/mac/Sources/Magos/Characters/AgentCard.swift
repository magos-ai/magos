import SwiftUI

/// The hover card of an agent: 200 to 300 wide, its text at most 4 lines.
struct AgentCard: View {
  let agent: AgentStatus

  /// The caption of `waiting` takes the agent's colour from the theme.
  private var accent: AnyShapeStyle {
    guard agent.state == .waiting, let pair = CharacterTheme.manifest?.pair(1) else {
      return AnyShapeStyle(.secondary)
    }
    return AnyShapeStyle(WorkspaceLook.rgb(argb(pair.color)))
  }

  var body: some View {
    VStack(alignment: .leading, spacing: 4) {
      HStack(spacing: 7) {
        // The card takes no hit: its character is never hovered nor poked.
        AgentCharacter(state: agent.state, pair: CharacterTheme.manifest?.pair(1), size: 18)
        Text(AgentStatus.name).fontWeight(.semibold)
      }
      Text(agent.caption).foregroundStyle(accent)
      if !agent.line.isEmpty {
        Text(agent.line).lineLimit(4)
      }
      if let ended = agent.ended {
        // "12 seconds ago" moves on while the card is open, only while the
        // pointer or the focus is on the flame.
        TimelineView(.periodic(from: .now, by: 1)) { _ in
          Text(ended.formatted(.relative(presentation: .named)))
        }
        .foregroundStyle(.secondary)
      }
    }
    .font(.system(size: 13))
    .padding(EdgeInsets(top: 10, leading: 14, bottom: 11, trailing: 14))
    .frame(minWidth: 200, alignment: .leading)
    .background(Color(nsColor: .windowBackgroundColor), in: .rect(cornerRadius: 14))
    .shadow(color: .black.opacity(0.18), radius: 12, y: 4)
  }
}
