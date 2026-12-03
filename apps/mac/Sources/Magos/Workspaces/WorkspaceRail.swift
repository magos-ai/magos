import SwiftUI

/// The floating rail of the window: a tile for each workspace, "+", and at
/// the foot the runners button. It also holds the sheet of a new workspace.
struct WorkspaceRail: View {
  @ObservedObject var workspaces: WorkspaceStore
  @ObservedObject var store: SessionStore
  @ObservedObject var agents: Agents

  var body: some View {
    let places = workspaces.places(in: store.overview)
    let shown = workspaces.shown(in: store.overview)
    VStack(spacing: 0) {
      ScrollView {
        VStack(spacing: 0) {
          ForEach(Array(places.enumerated()), id: \.element) { index, place in
            tile(place, index: index, current: place == shown)
          }
          if store.linked {
            AddTile { workspaces.composing = true }
          }
        }
      }
      .scrollIndicators(.hidden)
      RunnersButton(store: store, agents: agents)
    }
    .frame(width: 68)
    .glassEffect(.regular, in: .rect(cornerRadius: 14))
    .accessibilityElement(children: .contain)
    .accessibilityAddTraits(.isTabBar)
    .sheet(isPresented: $workspaces.composing) {
      NewWorkspaceSheet(workspaces: workspaces)
    }
  }

  private func tile(_ place: Place, index: Int, current: Bool) -> some View {
    var name = "Other"
    var color: String?
    var glyph: String? = "tray"
    var shortcut: String?
    if case .workspace(let id) = place,
      let workspace = workspaces.workspaces.first(where: { $0.id == id })
    {
      name = workspace.name
      color = workspace.color
      glyph = workspace.glyph
      shortcut = index < 9 ? "⌘\(index + 1)" : nil
    }
    return WorkspaceTile(
      name: name, color: color, glyph: glyph,
      count: workspaces.openQuestions(at: place, in: store.overview), shortcut: shortcut,
      current: current
    ) {
      workspaces.current = place
    }
  }
}

/// One place of the rail: 68 by 48, the indicator at the edge of the rail.
private struct WorkspaceTile: View {
  let name: String
  let color: String?
  let glyph: String?
  let count: Int
  let shortcut: String?
  let current: Bool
  let action: () -> Void
  @State private var hovering = false

  private var help: String {
    var lines = [name]
    if count > 0 { lines.append("\(count) wait for your answer") }
    if let shortcut { lines.append(shortcut) }
    return lines.joined(separator: "\n")
  }

  var body: some View {
    Button(action: action) {
      WorkspaceTileFace(name: name, color: color, glyph: glyph, radius: current ? 13 : 11)
        // The ring of the badge is cut out of the tile, so the rail shows
        // through it.
        .overlay(alignment: .topTrailing) { ring }
        .compositingGroup()
        .overlay(alignment: .topTrailing) { badge }
        .scaleEffect(hovering ? 1.06 : 1)
        .frame(width: 68, height: 48)
        .overlay(alignment: .leading) {
          UnevenRoundedRectangle(bottomTrailingRadius: 3, topTrailingRadius: 3)
            .fill(.primary)
            .frame(width: 4, height: current ? 26 : hovering ? 10 : 0)
        }
        .contentShape(Rectangle())
    }
    .buttonStyle(.plain)
    .onHover { hovering = $0 }
    .animation(.easeOut(duration: 0.12), value: hovering)
    .help(help)
    .accessibilityLabel(count > 0 ? "\(name), \(count)" : name)
    .accessibilityAddTraits(current ? .isSelected : [])
  }

  private var badgeLabel: some View {
    Text("\(count)")
      .font(.system(size: 10, weight: .bold))
      .foregroundStyle(.white)
      .padding(.horizontal, 4)
      .frame(minWidth: 16, minHeight: 16)
      .background(Color.accentColor, in: Capsule())
  }

  @ViewBuilder private var badge: some View {
    if count > 0 {
      badgeLabel.offset(x: 7, y: -7)
    }
  }

  /// The badge with a gap of 2 around it, erased from what is under it.
  @ViewBuilder private var ring: some View {
    if count > 0 {
      badgeLabel.opacity(0).padding(2)
        .background(Capsule().blendMode(.destinationOut))
        .offset(x: 7, y: -7)
    }
  }
}

/// "+": a tile with a plus. Black at 5.5 %, 9 % under the pointer.
private struct AddTile: View {
  let action: () -> Void
  @State private var hovering = false

  var body: some View {
    Button(action: action) {
      RoundedRectangle(cornerRadius: 11, style: .continuous)
        .fill(.black.opacity(hovering ? 0.09 : 0.055))
        .frame(width: 38, height: 38)
        .overlay {
          Image(systemName: "plus").font(.system(size: 16, weight: .medium))
            .foregroundStyle(.secondary)
        }
        .frame(width: 68, height: 48)
        .contentShape(Rectangle())
    }
    .buttonStyle(.plain)
    .onHover { hovering = $0 }
    .help("New Workspace ⇧⌘N")
    .accessibilityLabel("New Workspace")
  }
}
