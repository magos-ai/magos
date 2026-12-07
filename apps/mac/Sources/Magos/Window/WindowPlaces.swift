import Foundation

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
