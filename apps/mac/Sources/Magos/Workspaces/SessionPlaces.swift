import Foundation
import MagosProtocol

/// The lookups of the sessions of a workspace, an agent or a project.
extension WorkspaceStore {
  /// The workspace of a session, or "Other" when it has none or one that the
  /// list does not hold.
  func place(of session: Session) -> Place {
    guard let id = session.workspace, workspaces.contains(where: { $0.id == id }) else {
      return .other
    }
    return .workspace(id)
  }

  /// Each workspace, then "Other" while a session belongs to it.
  func places(in overview: Overview) -> [Place] {
    let list = workspaces.map { Place.workspace($0.id) }
    return overview.sessions.contains { place(of: $0) == .other } ? list + [.other] : list
  }

  /// The sessions of a place, the newest first.
  func sessions(at place: Place, in overview: Overview) -> [Session] {
    overview.sessions.filter { self.place(of: $0) == place }.sorted { $0.startedAt > $1.startedAt }
  }

  func openQuestions(at place: Place, in overview: Overview) -> Int {
    countOpenQuestions(sessions(at: place, in: overview))
  }

  /// The place, the rail item and the agent of a session. A session whose
  /// agent is none of its workspace's projects belongs to the main agent of
  /// that workspace.
  func location(of session: Session) -> SessionLocation {
    guard let id = session.workspace, let workspace = workspaces.first(where: { $0.id == id })
    else {
      return SessionLocation(place: .other, item: nil, agent: nil)
    }
    if let agent = session.agent,
      let project = workspace.projects.first(where: { $0.allAgents.contains { $0.id == agent } })
    {
      return SessionLocation(place: .workspace(id), item: .project(project.id), agent: agent)
    }
    return SessionLocation(place: .workspace(id), item: .main, agent: workspace.mainAgent.id)
  }

  /// The sessions of an agent of a workspace, the newest first.
  func sessions(of agent: UUID, in workspace: Workspace, overview: Overview) -> [Session] {
    newestFirst(
      overview.sessions.filter {
        $0.workspace == workspace.id && location(of: $0).agent == agent
      })
  }

  /// The sessions of all agents of a project, the newest first.
  func sessions(of project: Project, in workspace: Workspace, overview: Overview) -> [Session] {
    newestFirst(
      overview.sessions.filter {
        $0.workspace == workspace.id && location(of: $0).item == .project(project.id)
      })
  }

  /// The sessions that the list page of an agent holds, the newest first: of
  /// the whole workspace for its main agent, of the whole project for the
  /// main agent of a project, else the agent's own.
  func sessions(listedBy agent: Agent, in workspace: Workspace, overview: Overview) -> [Session] {
    if agent.id == workspace.mainAgent.id {
      return sessions(at: .workspace(workspace.id), in: overview)
    }
    if agent.main,
      let project = workspace.projects.first(where: { $0.allAgents.contains { $0.id == agent.id } })
    {
      return sessions(of: project, in: workspace, overview: overview)
    }
    return sessions(of: agent.id, in: workspace, overview: overview)
  }

  /// The agent of a task on the list page of another agent; nil on its own
  /// page.
  func owner(of task: TaskSummary, listedBy agent: Agent, in workspace: Workspace) -> TaskOwner? {
    guard let id = location(of: task.steps[0]).agent, id != agent.id,
      let project = workspace.projects.first(where: { $0.allAgents.contains { $0.id == id } }),
      let owner = project.allAgents.first(where: { $0.id == id })
    else { return nil }
    return TaskOwner(
      name: owner.main ? project.name : owner.name, color: workspace.pair(of: id)?.color)
  }

  private func newestFirst(_ sessions: [Session]) -> [Session] {
    sessions.sorted { $0.startedAt > $1.startedAt }
  }
}

/// The agent of a task as a row names it: its name, for the main agent of a
/// project the project's name, and its colour, as `#RRGGBB`.
struct TaskOwner: Equatable {
  let name: String
  let color: String?
}

/// A place of the rail: a workspace, or "Other", which holds the sessions of
/// no workspace that the list holds.
enum Place: Hashable {
  case workspace(UUID)
  case other
}

/// An item of the rail under the switcher: the main agent of the workspace,
/// or a project.
enum RailItem: Hashable {
  case main
  case project(UUID)
}

/// Where a session belongs: its place, and in a workspace its rail item and
/// its agent.
struct SessionLocation: Equatable {
  let place: Place
  let item: RailItem?
  let agent: UUID?
}
