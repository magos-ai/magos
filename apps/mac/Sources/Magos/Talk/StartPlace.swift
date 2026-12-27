import MagosProtocol

/// Where a task of an agent starts: in the one repository that the agent
/// holds, or in an empty folder. The app never guesses which one of several.
enum StartPlace: Equatable {
  /// The list that tells a repository from an organization is on its way.
  case looking
  case repository(String, connector: String)
  /// An empty folder, with the start of its line, which says why.
  case folder(String)

  /// The grants are the project's own, or the workspace's when it has none.
  /// A nil project asks for the main agent of the workspace. Only a connector
  /// that lists its resources has repositories.
  static func of(
    project: Project?, workspace: Workspace, connectors: [Connector],
    lists: [String: ResourceList]
  ) -> StartPlace {
    let empty = "Starts in an empty folder"
    let several =
      "\(empty): this \(project == nil ? "workspace" : "project") has more than one repository"
    let own = project?.grants ?? []
    let grants = (own.isEmpty ? workspace.grants : own).compactMap { grant in
      connectors.first { $0.id == grant.connector && $0.list == true }.map { (grant, $0) }
    }
    guard let (grant, connector) = grants.first else { return .folder(empty) }
    guard grants.count == 1 else { return .folder(several) }
    guard let list = lists[connector.id], !list.loading || !list.paths.isEmpty else {
      return .looking
    }
    if list.paths.isEmpty, list.failure != nil {
      return .folder("\(empty): the list of repositories did not come")
    }
    switch list.kind(of: grant.resource, in: connector) {
    case nil: return .folder("\(empty): \(grant.resource) is not in the list of repositories")
    case connector.one: return .repository(grant.resource, connector: connector.id)
    default: return .folder(several)
    }
  }

  /// The line under the field of the chat.
  var line: String {
    let start =
      switch self {
      case .looking: "Looking for the repository…"
      case .repository(let path, _): "Works in \(path)"
      case .folder(let start): start
      }
    return self == .looking
      ? start : "\(start). The agent sees everything that you can see on this Mac."
  }
}
