import Foundation
import MagosProtocol
import Testing

@testable import Magos

private let git = Connector(
  id: "git", title: "Git", many: "an organization", one: "a repository", list: true)
private let tracker = Connector(id: "tracker", title: "Tracker")
private let sees = "The agent sees everything that you can see on this Mac."

private func grants(_ resources: [String], of connector: String = "git") -> [Grant] {
  resources.map { Grant(id: UUID(), connector: connector, resource: $0, hint: "") }
}

/// The place of a project with `own` grants in a workspace with `shared` ones.
/// Nil for `own` asks for the main agent of the workspace.
private func place(
  _ own: [Grant]?, _ shared: [Grant] = [],
  list: ResourceList? = ResourceList(paths: ["acme/shop", "acme/api"])
) -> StartPlace {
  let project = own.map { Project(id: UUID(), name: "Shop", grants: $0) }
  let workspace = Workspace(
    id: UUID(), name: "Work", grants: shared, projects: project.map { [$0] } ?? [])
  return StartPlace.of(
    project: project, workspace: workspace, connectors: [git, tracker],
    lists: list.map { ["git": $0] } ?? [:])
}

@Test func oneRepositoryIsTaken() {
  let place = place(grants(["acme/shop"]))
  #expect(place == .repository("acme/shop", connector: "git"))
  #expect(place.line == "Works in acme/shop. \(sees)")
}

@Test func theProjectsOwnGrantsComeFirst() {
  let place = place(grants(["acme/shop"]), grants(["acme/a", "acme/b"]))
  #expect(place == .repository("acme/shop", connector: "git"))
}

@Test func aProjectWithNoneTakesTheWorkspaces() {
  #expect(place([], grants(["acme/api"])) == .repository("acme/api", connector: "git"))
  #expect(place(nil, grants(["acme/api"])) == .repository("acme/api", connector: "git"))
}

@Test(arguments: [["acme/shop", "acme/api"], ["acme"]])
func severalOrAnOrganizationStartInAFolder(_ resources: [String]) {
  let line = { (owner: String) in
    "Starts in an empty folder: this \(owner) has more than one repository. \(sees)"
  }
  #expect(place(grants(resources)).line == line("project"))
  #expect(place([], grants(resources)).line == line("project"))
  #expect(place(nil, grants(resources)).line == line("workspace"))
}

@Test func noGrantStartsInAFolder() {
  #expect(place([]).line == "Starts in an empty folder. \(sees)")
  #expect(place([], list: nil).line == "Starts in an empty folder. \(sees)")
}

@Test func anUnknownOneIsNamed() {
  #expect(
    place(grants(["other/one"])).line
      == "Starts in an empty folder: other/one is not in the list of repositories. \(sees)")
}

@Test func noListIsSaid() {
  #expect(
    place(grants(["acme/shop"]), list: ResourceList(failure: "no Servo is online")).line
      == "Starts in an empty folder: the list of repositories did not come. \(sees)")
}

@Test func itLooksWhileTheFirstListComes() {
  #expect(place(grants(["acme/shop"]), list: nil) == .looking)
  #expect(place(grants(["acme/shop"]), list: ResourceList(loading: true)) == .looking)
  #expect(StartPlace.looking.line == "Looking for the repository…")
}

@Test func anOldListServesWhileANewOneComes() {
  let list = ResourceList(paths: ["acme/shop"], loading: true, failure: "no Servo is online")
  #expect(place(grants(["acme/shop"]), list: list) == .repository("acme/shop", connector: "git"))
}

@Test func aGrantOfAConnectorWithNoListDoesNotCount() {
  let boards = grants(["board/1"], of: "tracker")
  #expect(place(boards + grants(["acme/shop"])) == .repository("acme/shop", connector: "git"))
  #expect(place(boards) == .folder("Starts in an empty folder"))
}
