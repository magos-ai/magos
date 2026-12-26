import Foundation
import MagosProtocol

extension Workspace {
  /// The main agent. A core from before #119 sends none: then it has the id
  /// and the name of the workspace, as the core makes it.
  var mainAgent: Agent {
    agent ?? Agent(id: id, name: name, main: true, color: nil, detail: nil)
  }

  /// The project of an agent; nil for the main agent of the workspace, and
  /// for an agent that the workspace does not hold.
  func project(of agent: UUID) -> Project? {
    projects.first { $0.allAgents.contains { $0.id == agent } }
  }

  /// The slot of an agent's look: 0 for the main agent, then the agents of
  /// the projects in the order of the welcome; nil for an agent of no
  /// project of this workspace.
  func slot(of agent: UUID) -> Int? {
    if agent == mainAgent.id {
      return 0
    }
    return projects.flatMap(\.allAgents).firstIndex { $0.id == agent }.map { $0 + 1 }
  }

  /// The look of an agent of this workspace: the main agent wears the crown
  /// in the workspace's colour, the others their keys.
  @MainActor func pair(of agent: UUID) -> CharacterPair? {
    guard let manifest = CharacterTheme.manifest else { return nil }
    if agent == mainAgent.id {
      return manifest.mainPair(color: color)
    }
    return projects.flatMap(\.allAgents).first { $0.id == agent }
      .flatMap { keys(of: $0, manifest) }.flatMap(manifest.pair)
  }

  /// The keys of an agent of a project: the kept ones when it has both, the
  /// theme has both and the detail is not the crown, which another client
  /// could send; else the keys of its slot.
  func keys(of agent: Agent, _ manifest: ThemeManifest) -> PairKeys? {
    if let detail = agent.detail, let color = agent.color, manifest.shapes.contains(detail),
      manifest.palette.contains(where: { $0.key == color })
    {
      return PairKeys(detail: detail, color: color)
    }
    return slot(of: agent.id).flatMap(manifest.keys)
  }

  /// The keys that the sheet of a new project starts on: from the slot after
  /// the last agent on, the first whose pair no agent of the workspace
  /// wears; with each pair worn, the next slot's.
  func freeKeys(_ manifest: ThemeManifest) -> PairKeys? {
    let agents = projects.flatMap(\.allAgents)
    let worn = Set(agents.compactMap { keys(of: $0, manifest) })
    let next = agents.count + 1
    let pairs = manifest.shapes.count * manifest.palette.count
    return (next..<next + pairs).lazy.compactMap(manifest.keys).first { !worn.contains($0) }
      ?? manifest.keys(next)
  }
}

extension Project {
  /// The agents, the main one first. A core from before #119 sends none:
  /// then the main agent has the id and the name of the project.
  var allAgents: [Agent] {
    guard let agents, !agents.isEmpty else {
      return [Agent(id: id, name: name, main: true, color: nil, detail: nil)]
    }
    return agents.filter(\.main) + agents.filter { !$0.main }
  }
}
