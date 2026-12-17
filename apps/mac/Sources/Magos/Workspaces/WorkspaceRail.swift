import MagosProtocol
import SwiftUI

/// The rail of the window: a glass column from the top of the window, which
/// holds the window buttons, the switcher of workspaces, the main agent of
/// the open workspace, a tile for each of its projects, and at the foot the
/// runners button. Nothing of another workspace shows on it.
struct WorkspaceRail: View {
  let workspaces: WorkspaceStore
  let store: SessionStore
  let agents: Agents
  let places: WindowPlaces
  /// Each change nudges the face of a tile once.
  let nudges: [RailItem: Int]

  @Environment(\.colorScheme) private var scheme

  var body: some View {
    VStack(spacing: 0) {
      // Before the first welcome, and while the first add waits, there is
      // no place to switch.
      if store.loaded, let shown = places.shown {
        WorkspaceSwitcher(workspaces: workspaces, store: store, places: places, shown: shown)
        if let workspace = places.shownWorkspace {
          hairline.padding(.top, 8).padding(.bottom, 4)
          tiles(of: workspace)
        }
      }
      Spacer(minLength: 8)
      RunnersButton(store: store, agents: agents)
    }
    // Under the window buttons, which stand inside the rail.
    .padding(.top, 44)
    .padding(.bottom, 8)
    .frame(width: 82)
    .frame(maxHeight: .infinity)
    // Plain glass takes the colour of the chat under it, and on white it
    // fades into it (1.03:1). A tint lifts it as the Dock: grey in light,
    // 1.40:1, and lighter in dark, 1.80:1.
    .glassEffect(
      .regular.tint(scheme == .dark ? .white.opacity(0.08) : .black.opacity(0.14)),
      in: .rect(cornerRadius: 18)
    )
    .shadow(color: .black.opacity(0.18), radius: 12, y: 3)
    .accessibilityElement(children: .contain)
  }

  private var hairline: some View {
    Rectangle().fill(.separator).frame(width: 24, height: 1)
  }

  @ViewBuilder private func tiles(of workspace: Workspace) -> some View {
    let overview = store.overview
    let item = places.item(in: workspace)
    let main = workspace.mainAgent
    let mainSessions = workspaces.sessions(of: main.id, in: workspace, overview: overview)
    RailTile(
      name: main.name, pair: workspace.pair(of: main.id),
      status: status(of: mainSessions), main: true, open: item == .main,
      count: countOpenQuestions(mainSessions), nudge: nudges[.main, default: 0],
      help: "\(workspace.name), the main agent · ⌘1"
    ) {
      places.choose(.main, in: workspace)
    }
    // Another workspace's main agent is another character: it loads in its
    // pose, and no change plays at a switch.
    .id(workspace.id)
    if !workspace.projects.isEmpty || store.linked {
      hairline.padding(.vertical, 4)
      ScrollView {
        VStack(spacing: 0) {
          ForEach(Array(workspace.projects.enumerated()), id: \.element.id) { index, project in
            let face = project.allAgents[0]
            let sessions = workspaces.sessions(of: project, in: workspace, overview: overview)
            let open = item == .project(project.id)
            RailTile(
              name: project.name,
              pair: workspace.pair(of: face.id),
              status: status(of: sessions), main: false, open: open,
              count: countOpenQuestions(sessions),
              // The tabs beside the open project show its counts; with one
              // agent there is no tab row, and the tile keeps them.
              badge: !(open && project.allAgents.count > 1),
              nudge: nudges[.project(project.id), default: 0],
              help: index < 8 ? "\(project.name) · ⌘\(index + 2)" : project.name
            ) {
              places.choose(.project(project.id), in: workspace)
            }
          }
          // With no link to the core, no add.
          if store.linked {
            NewProjectTile { workspaces.open(.project(workspace.id)) }
          }
        }
        // Room for the badge of the first tile, which stands out above it.
        .padding(.top, 4)
      }
      .scrollIndicators(.hidden)
    }
  }

  private func status(of sessions: [Session]) -> AgentStatus {
    AgentStatus.of(sessions, linked: store.linked, runnersOnline: store.online.count)
  }
}

/// The big button at the top of the rail: the colour and the glyph of the
/// open workspace, on a stack of a layer for each other place, two at most.
/// It opens a pull-down of the workspaces.
private struct WorkspaceSwitcher: View {
  let workspaces: WorkspaceStore
  let store: SessionStore
  let places: WindowPlaces
  let shown: Place

  @State private var hovering = false

  var body: some View {
    let open = places.shownWorkspace
    let name = open?.name ?? "Other"
    let others = workspaces.places(in: store.overview).count - 1
    Menu {
      ForEach(Array(workspaces.workspaces.enumerated()), id: \.element.id) { index, workspace in
        item(workspace.name, place: .workspace(workspace.id))
          .badge(workspaces.openQuestions(at: .workspace(workspace.id), in: store.overview))
          .keyboardShortcut(
            index < 9
              ? KeyboardShortcut(
                KeyEquivalent(Character("\(index + 1)")), modifiers: [.control, .command])
              : nil)
      }
      if workspaces.places(in: store.overview).contains(.other) {
        item("Other", place: .other)
          .badge(workspaces.openQuestions(at: .other, in: store.overview))
      }
      // As File › New Workspace…: with no link to the core, no add.
      if store.linked {
        Divider()
        Button("New Workspace…") { workspaces.open(.workspace) }
          .keyboardShortcut("n", modifiers: [.command, .shift])
      }
    } label: {
      WorkspaceStack(
        color: open?.color, glyph: open == nil ? "tray" : open?.glyph, name: name,
        layers: min(max(others, 0), 2), fanned: hovering)
    }
    .menuStyle(.button)
    .buttonStyle(.plain)
    .menuIndicator(.hidden)
    .fixedSize()
    .onHover { hovering = $0 }
    .help("Workspace: \(name)")
    .accessibilityLabel("Workspace: \(name)")
  }

  /// A place of the menu, with a check on the open one.
  private func item(_ title: String, place: Place) -> some View {
    Toggle(
      title,
      isOn: Binding(get: { shown == place }, set: { _ in places.choose(place) }))
  }
}

/// The tile of the open workspace on its stack, as a stack in the Dock: each
/// layer is narrower, lighter and 4 lower than the one above it, in the
/// tile's colour, so it names no other workspace. On hover the layers fan
/// out by 2 more each, unless Reduce Motion is on.
private struct WorkspaceStack: View {
  let color: String?
  let glyph: String?
  let name: String
  let layers: Int
  let fanned: Bool

  @Environment(\.accessibilityReduceMotion) private var still

  var body: some View {
    let colour = WorkspaceLook.color(color)
    let step: CGFloat = fanned && !still ? 6 : 4
    ZStack(alignment: .top) {
      ForEach((0..<layers).reversed(), id: \.self) { layer in
        let depth = CGFloat(layer + 1)
        RoundedRectangle(cornerRadius: 10, style: .continuous)
          .fill(colour.opacity(layer == 0 ? 0.6 : 0.35))
          .frame(width: 40 - 5 * depth, height: 40)
          .offset(y: step * depth)
      }
      RoundedRectangle(cornerRadius: 10, style: .continuous)
        .fill(colour)
        .frame(width: 40, height: 40)
        .overlay {
          WorkspaceLook.glyph(glyph, name: name).foregroundStyle(WorkspaceLook.onColor(color))
        }
    }
    .frame(width: 40, height: 40 + 4 * CGFloat(layers), alignment: .top)
    .animation(.easeOut(duration: 0.15), value: fanned)
  }
}

/// The "+" after the projects, bare as the faces, in a row of 56, which opens
/// the sheet of a new project.
private struct NewProjectTile: View {
  let action: () -> Void

  var body: some View {
    Button(action: action) {
      Image(systemName: "plus")
        .font(.system(size: 18, weight: .medium))
        .foregroundStyle(.secondary)
        .frame(width: 82, height: 56)
        .contentShape(Rectangle())
    }
    .buttonStyle(.plain)
    .help("New Project · ⌘N")
    .accessibilityLabel("New project")
  }
}

/// A tile of the rail: a row 56 tall with the face of an agent, and the pill
/// of the open tile at the rail's edge.
private struct RailTile: View {
  let name: String
  let pair: CharacterPair?
  let status: AgentStatus
  /// The main agent of the workspace: its flame in both icon modes.
  let main: Bool
  let open: Bool
  let count: Int
  /// False hides the count and the dot of the tile.
  var badge = true
  let nudge: Int
  let help: String
  let action: () -> Void

  @State private var hovering = false
  @State private var poke = 0

  /// A session waits with no question: its turn ended.
  private var waits: Bool { status.state == .waiting && count == 0 }

  private var label: String {
    if count > 0 { return "\(name), \(count) wait for you" }
    return waits ? "\(name), waits for you" : name
  }

  var body: some View {
    Button {
      poke += 1
      action()
    } label: {
      AgentTileFace(
        name: name, pair: pair, state: status.state, flameOnly: main, hovered: hovering,
        poke: poke, nudge: nudge
      )
      .cornerBadge(
        count: badge ? count : 0, waits: badge && waits, offset: .zero
      )
      .frame(width: 82, height: 56)
      .overlay(alignment: .leading) {
        UnevenRoundedRectangle(bottomTrailingRadius: 3, topTrailingRadius: 3)
          .fill(.primary)
          .frame(width: 4, height: open ? 24 : hovering ? 8 : 0)
      }
      .contentShape(Rectangle())
    }
    .buttonStyle(.plain)
    .onHover { hovering = $0 }
    .animation(.easeOut(duration: 0.12), value: hovering)
    .help(help)
    .accessibilityLabel(label)
    .accessibilityAddTraits(open ? .isSelected : [])
  }
}
