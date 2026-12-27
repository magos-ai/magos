import MagosProtocol
import SwiftUI

/// The window of three levels: the rail with the window buttons, the
/// switcher, the main agent and the projects of the open workspace; the
/// agents of the open project as tabs over the chat column; the open agent
/// in the centre, with its page stack; and its Chat and Tasks in the
/// inspector, at full height.
struct MainView: View {
  @Bindable var workspaces: WorkspaceStore
  let store: SessionStore
  let agents: Agents
  @Bindable var places: WindowPlaces
  @Environment(LibraryChecks.self) private var checks
  /// The pointer over the window, for the look of the centre's character.
  @State private var pointer = Pointer()
  /// Each change nudges an agent once: its tab and its centre.
  @State private var nudges: [UUID: Int] = [:]
  /// Each change nudges a tile of the rail once. Not by agent id: the main
  /// agent of a project has the id of the project.
  @State private var tileNudges: [RailItem: Int] = [:]
  /// Shown at the first start, then as the person left it.
  @AppStorage("inspectorShown") private var inspectorShown = true

  init(workspaces: WorkspaceStore, store: SessionStore, agents: Agents, places: WindowPlaces) {
    self.workspaces = workspaces
    self.store = store
    self.agents = agents
    self.places = places
  }

  var body: some View {
    let workspace = places.shownWorkspace
    let project = places.shownProject
    let agent = workspace.map { places.openAgent(in: $0) }
    let key = places.shownKey ?? WindowPlaces.otherKey
    let sessions = self.sessions(of: agent, in: workspace)
    let listed = self.listed(by: agent, in: workspace)
    let title = project?.name ?? workspace?.name ?? (places.shown == .other ? "Other" : "Magos")
    NavigationStack(path: $places[path: key]) {
      // A scroll view, as the talk of a task: macOS draws the toolbar
      // over it as a scroll edge, not as a bar, so the rail shows under the
      // window buttons. The centre is at least as tall as the view, and
      // taller with a large text size: then it scrolls.
      ScrollView {
        ZStack {
          Color.clear.containerRelativeFrame(.vertical)
          centre(agent: agent, in: workspace, sessions: sessions)
        }
        .frame(maxWidth: .infinity)
      }
      .scrollBounceBehavior(.basedOnSize)
      // No line between the talk and the field under it.
      .scrollEdgeEffectStyle(.soft, for: .bottom)
      .safeAreaBar(edge: .bottom, spacing: 0) {
        // Only a main agent can start a task: a dispatch names a workspace
        // or a project, not an agent.
        if store.loaded, let workspace, let agent, agent.main {
          StartField(
            agent: agent, workspace: workspace.id, project: project?.id, workspaces: workspaces,
            store: store, places: places
          )
          .id(agent.id)
        }
      }
      .navigationTitle(title)
      .navigationDestination(for: Page.self) {
        page($0, of: key, listed: listed).navigationTitle(title)
      }
    }
    // Over the chat column only: the inspector keeps its full height.
    .safeAreaBar(edge: .top, spacing: 0) {
      VStack(spacing: 0) {
        if let project, let workspace, project.allAgents.count > 1 {
          AgentTabs(
            project: project, workspace: workspace, workspaces: workspaces, store: store,
            places: places, nudges: nudges)
        }
        // Before the first welcome the centre shows these lines.
        if store.loaded {
          ContentBar(helper: agents.state, connection: store.linked ? nil : store.connection)
        }
      }
    }
    // The rail runs to the top of the window and holds its buttons.
    .safeAreaBar(edge: .leading, spacing: 0) {
      WorkspaceRail(
        workspaces: workspaces, store: store, agents: agents, places: places, nudges: tileNudges
      )
      .ignoresSafeArea(edges: .top)
    }
    .inspector(isPresented: $inspectorShown) {
      AgentInspector(
        showsChat: agent != nil, showsSettings: agent?.main == true,
        // Each new entry makes the list again, so an idle app keeps a row
        // for longer than its days. That does no harm.
        tasks: TaskList(taskSummaries(sessions), keepDays: store.keepTaskDays ?? 7, now: .now),
        listed: listed.open.count + listed.finished.count,
        path: $places[path: key]
      )
      // The panel of each agent starts at its top.
      .id(key)
      .inspectorColumnWidth(min: 220, ideal: 260, max: 360)
      // In the inspector's part of the toolbar, which stays while it hides.
      // An item of the outer view stands above the inspector while it shows
      // and above the chat column while it hides, and after such a move
      // macOS 27 draws the toolbar of the active window as a bar over the
      // rail.
      .toolbar {
        ToolbarSpacer(.flexible)
        ToolbarItem {
          Button {
            inspectorShown.toggle()
          } label: {
            Label(
              inspectorShown ? "Hide Inspector" : "Show Inspector",
              systemImage: "sidebar.trailing")
          }
          .help(inspectorShown ? "Hide Inspector" : "Show Inspector")
        }
      }
    }
    .frame(minWidth: 700, minHeight: 320)
    .sheet(item: $workspaces.sheet) { sheet in
      switch sheet {
      case .workspace: NewWorkspaceSheet(workspaces: workspaces)
      case .project(let id): NewProjectSheet(workspaces: workspaces, workspace: id)
      case .connect(let owner): ConnectSheet(workspaces: workspaces, owner: owner)
      case .edit(let owner, let id):
        if let grant = workspaces.grants(of: owner).first(where: { $0.id == id }) {
          ConnectSheet(workspaces: workspaces, owner: owner, editing: grant)
        }
      case .add(let owner): AddSheet(workspaces: workspaces, sessions: store, owner: owner)
      case .contents(let owner, let id):
        if let item = workspaces.extensions(of: owner).first(where: { $0.id == id }) {
          ContentsSheet(workspaces: workspaces, owner: owner, item: item)
        }
      case .update(let owner, let id):
        RowUpdateSheet(
          workspaces: workspaces, owner: owner,
          item: workspaces.extensions(of: owner).first { $0.id == id }, answer: checks.answers[id])
      }
    }
    // The tray and a notification ask for a session, also before they open
    // a closed window, and at a cold start before the first welcome: the
    // window opens it once the overview holds it. An add that selects its
    // workspace asks the same way.
    .onChange(of: store.requestedSession?.id, initial: true) { places.follow() }
    .onChange(of: workspaces.selectRequest, initial: true) { places.follow() }
    .focusedSceneValue(\.windowPlaces, places)
    // A finish nudges its agent and its tile, if the window shows its
    // workspace: a finish in another workspace, or while the window is
    // closed, plays nothing, also later.
    .onReceive(store.finished) { entry in
      guard let session = store.overview.sessions.first(where: { $0.id == entry.session })
      else { return }
      let location = workspaces.location(of: session)
      guard location.place == places.shown, let agent = location.agent, let item = location.item
      else { return }
      nudges[agent, default: 0] += 1
      tileNudges[item, default: 0] += 1
    }
    // The theme loads when the window first opens, before the first
    // welcome shows a character.
    .task { _ = CharacterTheme.shared }
    .background(PointerTracking(pointer: pointer))
    // Outermost, so that the centre reads it.
    .environment(pointer)
  }

  /// The sessions of the open agent, or of "Other".
  private func sessions(of agent: Agent?, in workspace: Workspace?) -> [Session] {
    if let agent, let workspace {
      return workspaces.sessions(of: agent.id, in: workspace, overview: store.overview)
    }
    return places.shown == .other ? workspaces.sessions(at: .other, in: store.overview) : []
  }

  /// The tasks of the list page of the open agent, or of "Other", each
  /// closed one too.
  private func listed(by agent: Agent?, in workspace: Workspace?) -> TaskList {
    let sessions =
      if let agent, let workspace {
        workspaces.sessions(listedBy: agent, in: workspace, overview: store.overview)
      } else {
        self.sessions(of: agent, in: workspace)
      }
    return TaskList(taskSummaries(sessions), keepDays: 0, now: .now)
  }

  /// The owner of each task of the list page that is of another agent.
  private func owners(of listed: TaskList) -> [UUID: TaskOwner] {
    guard let workspace = places.shownWorkspace else { return [:] }
    let agent = places.openAgent(in: workspace)
    return (listed.open + listed.finished).reduce(into: [:]) {
      $0[$1.id] = workspaces.owner(of: $1, listedBy: agent, in: workspace)
    }
  }

  @ViewBuilder private func page(_ page: Page, of key: UUID, listed: TaskList) -> some View {
    switch page {
    case .task(let id):
      let steps = store.overview.sessions.filter { $0.taskID == id }
      if let task = taskSummaries(steps).first {
        TaskPage(task: task)
      } else {
        Text("This task is gone.").contentFont().foregroundStyle(.contentSecondary)
      }
    case .list:
      // Each agent has a page of its own, with its own text in the field.
      ListPage(
        tasks: listed, owners: owners(of: listed), store: store,
        path: $places[path: key]
      )
      .id(key)
    case .settings:
      if let workspace = places.shownWorkspace {
        AgentSettingsPage(
          workspace: workspace, project: places.shownProject, workspaces: workspaces,
          online: !store.online.isEmpty
        ) { places.openSettings(of: workspace) }
      }
    }
  }

  @ViewBuilder
  private func centre(agent: Agent?, in workspace: Workspace?, sessions: [Session]) -> some View {
    if store.loaded, let agent, let workspace {
      // Another agent is another character: it loads in its pose, and no
      // change plays at a switch.
      // A workspace with no project shows its main agent, and the way to
      // make one; with no link to the core, no add.
      AgentPane(
        pair: workspace.pair(of: agent.id),
        status: AgentStatus.of(sessions, linked: store.linked, runnersOnline: store.online.count),
        nudge: nudges[agent.id, default: 0],
        newProject: workspace.projects.isEmpty && store.linked
          ? { workspaces.open(.project(workspace.id)) } : nil
      )
      .id(agent.id)
    } else if store.loaded, places.shown == .other {
      AgentPane(pair: nil, status: nil)
    } else if store.loaded && workspaces.waiting.isEmpty {
      // A welcome with no place, and no add that waits: the core refused
      // "Personal".
      Text("No workspaces yet.")
        .contentFont()
        .foregroundStyle(.contentSecondary)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    } else {
      // Before the first welcome, and while the first add waits. Before the
      // first welcome, the lines of the helper say why the core may not
      // answer; after it, the runners popover shows them, and the bar the
      // approval. The lines before the first welcome are chrome, as the bar:
      // they keep their size.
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
          .contentFont()
          .foregroundStyle(.contentSecondary)
        }
      }
      .multilineTextAlignment(.center)
      .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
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
