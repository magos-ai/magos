import MagosProtocol
import SwiftUI

/// The agents of a project as tabs, in a row under the toolbar over the chat
/// column, in the look of the window tabs of macOS 27: the main agent's tab
/// first, pinned and icon-only, then a tab for each other agent. The frame
/// shows the row only for a project with two agents or more.
struct AgentTabs: View {
  let project: Project
  let workspace: Workspace
  let workspaces: WorkspaceStore
  let store: SessionStore
  let places: WindowPlaces
  /// Each change nudges the face of a tab once, by the agent's id.
  let nudges: [UUID: Int]

  var body: some View {
    let agents = project.allAgents
    let open = places.agent(in: project)
    HStack(spacing: 0) {
      ForEach(Array(agents.enumerated()), id: \.element.id) { index, agent in
        let sessions = workspaces.sessions(of: agent.id, in: workspace, overview: store.overview)
        let next = index + 1 < agents.count ? agents[index + 1] : nil
        AgentTab(
          agent: agent, pinned: index == 0, project: project.name,
          pair: workspace.pair(of: agent.id),
          status: AgentStatus.of(
            sessions, linked: store.linked, runnersOnline: store.online.count, quiet: store.quiet),
          count: countOpenQuestions(sessions, quiet: store.quiet), open: agent == open,
          // A separator stands between two closed tabs only.
          separator: next != nil && agent != open && next != open,
          nudge: nudges[agent.id, default: 0]
        ) {
          places.choose(agent, in: project)
        }
      }
    }
    .padding(2)
    .frame(maxWidth: .infinity, alignment: .leading)
    .frame(height: 28)
    .background(.fill.secondary, in: Capsule())
    .overlay(Capsule().strokeBorder(.separator, lineWidth: 0.5))
    // #108 makes the tabs past the track scroll.
    .clipShape(Capsule())
    // The rail stands at the window's edge, so the track gets its own gap.
    .padding(.horizontal, 8)
    .padding(.bottom, 8)
    .overlay(alignment: .bottom) { Divider() }
    .accessibilityElement(children: .contain)
    .accessibilityAddTraits(.isTabBar)
  }
}

/// One tab: 24 tall in the track; the pinned one 28 wide with the face
/// alone, the others at least 112 wide with the flame and the name.
private struct AgentTab: View {
  let agent: Agent
  let pinned: Bool
  let project: String
  let pair: CharacterPair?
  let status: AgentStatus
  let count: Int
  let open: Bool
  let separator: Bool
  let nudge: Int
  let action: () -> Void

  @State private var hovering = false
  @State private var poke = 0
  @AppStorage(AgentIcons.key) private var icons = AgentIcons.characters
  @Environment(\.colorScheme) private var scheme

  /// A session waits with no question: its turn ended.
  private var waits: Bool { status.state == .waiting && count == 0 }

  private var label: String {
    let name = pinned ? "\(project), the main agent of the project" : agent.name
    if count > 0 { return "\(name), \(count) wait for you" }
    return waits ? "\(name), waits for you" : name
  }

  var body: some View {
    Button {
      poke += 1
      action()
    } label: {
      content
        .frame(
          minWidth: pinned ? 28 : 112, maxWidth: pinned ? 28 : .infinity, minHeight: 24,
          maxHeight: 24
        )
        .background(fill, in: Capsule())
        .shadow(color: open ? .black.opacity(0.12) : .clear, radius: 0.75, y: 0.5)
        .contentShape(Capsule())
    }
    .buttonStyle(.plain)
    .overlay(alignment: .trailing) {
      if separator {
        Rectangle().fill(.separator).frame(width: 1, height: 15).offset(x: 0.5)
      }
    }
    .onHover { hovering = $0 }
    .help(pinned ? "\(project), the main agent of the project" : "")
    .accessibilityLabel(label)
    .accessibilityAddTraits(open ? .isSelected : [])
  }

  @ViewBuilder private var content: some View {
    if pinned {
      face.cornerBadge(count: count, waits: waits, offset: CGSize(width: 9, height: -5))
    } else {
      HStack(spacing: 6) {
        if icons == .characters {
          face
        }
        Text(agent.name)
          .lineLimit(1)
          .foregroundStyle(open ? AnyShapeStyle(.primary) : AnyShapeStyle(.secondary))
        if count > 0 {
          CountBadge(count: count)
        } else if waits && icons == .initials {
          WaitDot()
        }
      }
      .font(.system(size: 13))
      .padding(.horizontal, 10)
    }
  }

  private var face: some View {
    AgentFace(
      name: agent.name, pair: pair, state: status.state, size: 18, letterSize: 11,
      hovered: hovering, poke: poke, nudge: nudge)
  }

  /// The open tab is a capsule in the colour of the window, as the selected
  /// segment of a segmented control; a closed one shows a fill on hover.
  private var fill: AnyShapeStyle {
    if open {
      return scheme == .dark ? AnyShapeStyle(.fill.secondary) : AnyShapeStyle(.background)
    }
    return hovering ? AnyShapeStyle(.fill.quaternary) : AnyShapeStyle(.clear)
  }
}
