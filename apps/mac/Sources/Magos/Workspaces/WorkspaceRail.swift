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
    .glassEffect(.regular, in: .rect(cornerRadius: 18))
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
      status: status(of: mainSessions), round: true, open: item == .main,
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
              status: status(of: sessions), round: false, open: open,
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
/// open workspace, with a chevron. It opens a pull-down of the workspaces.
private struct WorkspaceSwitcher: View {
  let workspaces: WorkspaceStore
  let store: SessionStore
  let places: WindowPlaces
  let shown: Place

  var body: some View {
    let open = places.shownWorkspace
    let name = open?.name ?? "Other"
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
      RoundedRectangle(cornerRadius: 10, style: .continuous)
        .fill(WorkspaceLook.color(open?.color))
        .frame(width: 40, height: 40)
        .overlay {
          HStack(spacing: 3) {
            WorkspaceLook.glyph(open == nil ? "tray" : open?.glyph, name: name, size: 17)
            Image(systemName: "chevron.down").font(.system(size: 8, weight: .heavy))
          }
          .foregroundStyle(WorkspaceLook.onColor(open?.color))
        }
    }
    .menuStyle(.button)
    .buttonStyle(.plain)
    .menuIndicator(.hidden)
    .fixedSize()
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

/// The "+" after the projects: a dashed plate of 40 in a row of 48, which
/// opens the sheet of a new project.
private struct NewProjectTile: View {
  let action: () -> Void

  var body: some View {
    Button(action: action) {
      RoundedRectangle(cornerRadius: 10, style: .continuous)
        .strokeBorder(.tertiary, style: StrokeStyle(lineWidth: 1, dash: [3, 3]))
        .frame(width: 40, height: 40)
        .overlay {
          Image(systemName: "plus")
            .font(.system(size: 14, weight: .medium))
            .foregroundStyle(.secondary)
        }
        .frame(width: 82, height: 48)
        .contentShape(Rectangle())
    }
    .buttonStyle(.plain)
    .help("New Project · ⌘N")
    .accessibilityLabel("New project")
  }
}

/// A tile of the rail: a row 48 tall with a plate of 40, the face of an
/// agent on it, and the pill of the open tile at the rail's edge.
private struct RailTile: View {
  let name: String
  let pair: CharacterPair?
  let status: AgentStatus
  /// The main agent of the workspace: a round plate, and its flame in both
  /// icon modes.
  let round: Bool
  let open: Bool
  let count: Int
  /// False hides the count and the dot of the tile.
  var badge = true
  let nudge: Int
  let help: String
  let action: () -> Void

  @State private var hovering = false
  @State private var poke = 0
  @AppStorage(AgentIcons.key) private var icons = AgentIcons.characters
  @Environment(\.colorScheme) private var scheme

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
      plate
        .frame(width: 40, height: 40)
        .overlay {
          AgentFace(
            name: name, pair: pair, state: status.state, size: 32, flameOnly: round,
            hovered: hovering, poke: poke, nudge: nudge)
        }
        .cornerBadge(
          count: badge ? count : 0, waits: badge && waits, offset: CGSize(width: 4, height: -4)
        )
        .frame(width: 82, height: 48)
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

  /// The quaternary fill; in initials mode a project's plate takes its
  /// agent's colour, at 16% in light mode and 30% in dark.
  private var plate: some View {
    let shape = round ? AnyShape(Circle()) : AnyShape(.rect(cornerRadius: 10, style: .continuous))
    let tint = icons == .initials && !round
    let colour = WorkspaceLook.rgb(argb(pair?.color ?? "#8E8E93"))
    return shape.fill(
      tint
        ? AnyShapeStyle(colour.opacity(scheme == .dark ? 0.3 : 0.16))
        : AnyShapeStyle(.quaternary))
  }
}
