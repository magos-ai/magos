import MagosProtocol
import SwiftUI

/// The window: the rail of workspaces, the name and the agent of the current
/// one in the toolbar, and its sessions, the newest first.
struct MainView: View {
  @ObservedObject var workspaces: WorkspaceStore
  @ObservedObject var store: SessionStore
  @ObservedObject var agents: Agents

  var body: some View {
    let shown = workspaces.shown(in: store.overview)
    let sessions = shown.map { workspaces.sessions(at: $0, in: store.overview) } ?? []
    let agent = WorkspaceAgent.of(
      sessions, linked: store.linked, runnersOnline: store.online.count)
    let name = self.name(of: shown)
    HStack(spacing: 8) {
      WorkspaceRail(workspaces: workspaces, store: store, agents: agents)
        .padding([.leading, .vertical], 8)
      Group {
        if store.loaded, shown != nil {
          if sessions.isEmpty {
            EmptyWorkspace(name: name, agent: agent)
          } else {
            SessionList(sessions: sessions, selection: $store.selected)
          }
        } else {
          VStack(spacing: 8) {
            ProgressView()
            Text(store.connection).foregroundStyle(.secondary)
          }
          .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
      }
      .safeAreaInset(edge: .top, spacing: 0) {
        ContentBar(
          helper: agents.state, connection: store.loaded && !store.linked ? store.connection : nil)
      }
    }
    .toolbar {
      ToolbarItem(placement: .navigation) {
        if store.loaded, case .workspace = shown {
          AgentStrip(name: name, agent: agent)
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
    // a closed window: the window switches to the workspace of the session.
    .onChange(of: store.selected, initial: true) { _, id in
      if let session = store.overview.sessions.first(where: { $0.id == id }) {
        workspaces.follow(session)
      }
    }
    // A selection that the window no longer shows would switch it back when
    // it opens again.
    .onChange(of: shown) { _, place in
      if let session = store.overview.sessions.first(where: { $0.id == store.selected }),
        workspaces.place(of: session) != place
      {
        store.selected = nil
      }
    }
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

  var body: some View {
    VStack(spacing: 8) {
      Flame(pose: agent.pose, size: 112)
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

/// The bar over the content: while macOS waits for the approval of the
/// helper, and while the app has no link to the core after a welcome.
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
