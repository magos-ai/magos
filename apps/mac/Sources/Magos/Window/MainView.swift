import MagosProtocol
import SwiftUI

/// The window: the rail of workspaces, the name and the agent of the current
/// one in the toolbar, and its sessions, the newest first.
struct MainView: View {
  /// The rail, 68 wide, with 8 on each side.
  private static let leading: CGFloat = 84

  @ObservedObject var workspaces: WorkspaceStore
  @ObservedObject var store: SessionStore
  @ObservedObject var agents: Agents
  /// The frame of the flame in the window while its card shows.
  @State private var card: CGRect?
  @State private var cardWidth: CGFloat = 300
  /// The pointer over the window, for the look of the characters.
  @State private var pointer = Pointer()
  /// Each change nudges the flame in the toolbar once.
  @State private var nudge = 0

  var body: some View {
    let shown = workspaces.shown(in: store.overview)
    let sessions = shown.map { workspaces.sessions(at: $0, in: store.overview) } ?? []
    let agent = WorkspaceAgent.of(
      sessions, linked: store.linked, runnersOnline: store.online.count)
    let name = self.name(of: shown)
    let ready = store.loaded && shown != nil
    let selected = store.selectedSession
    // The content spans the window under the rail, so the edge of the
    // toolbar is the same over the list and over the empty state; what it
    // shows starts 84 from the left edge, right of the rail.
    ZStack(alignment: .leading) {
      Group {
        if ready, !sessions.isEmpty {
          SessionList(sessions: sessions, selection: $store.selected, leading: Self.leading)
        } else if ready {
          // A character of another workspace is another character: it
          // loads in its pose, and no change plays at a switch.
          EmptyWorkspace(name: name, agent: agent).padding(.leading, Self.leading).id(shown)
        } else if store.loaded && workspaces.waiting.isEmpty {
          // A welcome with no place, and no add that waits: the core
          // refused "Personal".
          Text("No workspaces yet.")
            .font(.system(size: 13))
            .foregroundStyle(.secondary)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .padding(.leading, Self.leading)
        } else {
          // Before the first welcome, and while the first add waits. Before
          // the first welcome, the lines of the helper say why the core may
          // not answer; after it, the runners popover shows them, and the bar
          // the approval.
          VStack(spacing: 8) {
            ProgressView()
            if !store.loaded {
              Text(store.connection).foregroundStyle(.secondary)
              HelperNotice(state: agents.state)
            } else {
              Text(
                workspaces.waiting.contains(WorkspaceStore.personal)
                  ? "Making “Personal”…" : "Making the workspace…"
              )
              .font(.system(size: 13))
              .foregroundStyle(.secondary)
            }
          }
          .multilineTextAlignment(.center)
          .frame(maxWidth: .infinity, maxHeight: .infinity)
          .padding(.leading, Self.leading)
        }
      }
      .safeAreaInset(edge: .top, spacing: 0) {
        // Before the first welcome the content shows these lines.
        if store.loaded {
          ContentBar(helper: agents.state, connection: store.linked ? nil : store.connection)
            .padding(.leading, Self.leading)
        }
      }
      WorkspaceRail(workspaces: workspaces, store: store, agents: agents)
        .padding(8)
    }
    // The card of the flame: 6 under it, centred on it, but at least 8 from
    // the left edge of the window. It never takes a click.
    .overlay(alignment: .topLeading) {
      if let card {
        GeometryReader { space in
          let origin = space.frame(in: .global).origin
          AgentCard(agent: agent)
            .onGeometryChange(for: CGFloat.self) {
              $0.size.width
            } action: {
              cardWidth = $0
            }
            .frame(width: 300, alignment: .leading)
            .fixedSize(horizontal: false, vertical: true)
            .offset(
              x: max(8, card.midX - cardWidth / 2) - origin.x, y: card.maxY + 6 - origin.y)
        }
        .allowsHitTesting(false)
      }
    }
    .toolbar {
      ToolbarItem(placement: .navigation) {
        if store.loaded, case .workspace = shown {
          AgentStrip(name: name, agent: agent, nudge: nudge, card: $card).id(shown)
        } else {
          // "Other" and the time before the first welcome show an empty
          // row, as high as the row of flames: the toolbar keeps its height.
          Color.clear.frame(width: 1, height: 46)
        }
      }
      .sharedBackgroundVisibility(.hidden)
    }
    // The rail, the flame and the runners button stay visible.
    .frame(minWidth: 520, minHeight: 320)
    .sheet(isPresented: $workspaces.composing) {
      NewWorkspaceSheet(workspaces: workspaces)
    }
    // The tray and a notification set the selection, also before they open
    // a closed window, and at a cold start before the first welcome: the
    // window switches to the workspace of the session once the overview
    // holds it.
    .onChange(of: selected?.id, initial: true) { _, id in
      if let session = store.overview.sessions.first(where: { $0.id == id }) {
        workspaces.follow(session)
      }
    }
    // A selection that the window no longer shows would switch it back when
    // it opens again. `choose` clears it for the rail and the View menu, also
    // with the window closed; this clears it when an add selects its
    // workspace. The first welcome gives the first place, and clears nothing.
    .onChange(of: shown) { old, place in
      if old != nil, let session = store.selectedSession,
        workspaces.place(of: session) != place
      {
        store.selected = nil
      }
    }
    // A finish nudges only the flame that shows it: a finish in another
    // workspace, or while the window is closed, plays nothing, also later.
    // It runs inside the fold, before the next render: it reads the place of
    // now, not `shown` of the last render.
    .onReceive(store.finished) { entry in
      if let session = store.overview.sessions.first(where: { $0.id == entry.session }),
        workspaces.place(of: session) == workspaces.shown(in: store.overview)
      {
        nudge += 1
      }
    }
    // The theme loads when the window first opens, before the first
    // welcome shows a character.
    .task { _ = CharacterTheme.shared }
    .background(PointerTracking(pointer: pointer))
    // Outermost, so that the toolbar and the card read it too.
    .environment(pointer)
  }

  private func name(of place: Place?) -> String {
    guard case .workspace(let id) = place else { return "Other" }
    return workspaces.workspaces.first { $0.id == id }?.name ?? ""
  }
}

/// A workspace with no session: its agent, and a line that says so.
private struct EmptyWorkspace: View {
  let name: String
  let agent: WorkspaceAgent
  @State private var hovering = false
  @State private var poke = 0

  var body: some View {
    VStack(spacing: 8) {
      AgentCharacter(state: agent.state, size: 112, hovered: hovering, poke: poke)
        .contentShape(Rectangle())
        .onHover { hovering = $0 }
        .onTapGesture { poke += 1 }
      Text(WorkspaceAgent.name).font(.system(size: 20, weight: .semibold))
      Text(agent.caption).foregroundStyle(.secondary)
      Text("No sessions in “\(name)” yet.").foregroundStyle(.tertiary)
    }
    .font(.system(size: 13))
    .multilineTextAlignment(.center)
    .frame(maxWidth: 440)
    .frame(maxWidth: .infinity, maxHeight: .infinity)
  }
}

/// The bar over the content after the first welcome: while macOS waits for
/// the approval of the helper, and while the app has no link to the core.
private struct ContentBar: View {
  let helper: Helper.State
  let connection: String?

  var body: some View {
    if helper.needsApproval || connection != nil {
      VStack(alignment: .leading, spacing: 4) {
        if helper.needsApproval {
          HelperNotice(state: helper)
        }
        if let connection {
          Text(connection)
        }
      }
      .font(.callout)
      .padding(.horizontal, 12)
      .padding(.vertical, 8)
      .frame(maxWidth: .infinity, alignment: .leading)
      .background(.bar)
    }
  }
}
