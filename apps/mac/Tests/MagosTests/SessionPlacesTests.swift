import Foundation
import MagosProtocol
import Testing

@testable import Magos

/// The tasks that the list page of an agent holds, and the name of their
/// owner.
@MainActor
final class SessionPlacesTests {
  private let workspaces = WorkspaceStore { [core = FakeCore()] in await core.send($0, $1) }
  private let shopMain = Agent(id: UUID(), name: "Shop", main: true)
  private let dev = Agent(id: UUID(), name: "Development", main: false)
  private let blogMain = Agent(id: UUID(), name: "Blog", main: true)
  private let work: Workspace
  private let ofWork: Session
  private let ofShop: Session
  private let ofDev: Session
  private let ofBlog: Session
  private let overview: Overview

  init() {
    let make = { (name: String, projects: [Project]) in
      Workspace(id: UUID(), name: name, grants: [], projects: projects)
    }
    let home = make("Home", [])
    work = make(
      "Work",
      [
        Project(id: shopMain.id, name: "Shop", grants: [], agents: [shopMain, dev]),
        Project(id: blogMain.id, name: "Blog", grants: [], agents: [blogMain]),
      ])
    let session = { (workspace: UUID?, agent: UUID?) in
      Session(
        id: UUID(), servo: UUID(), harness: "claude", status: .done, connected: true,
        questions: [], title: "Fix the login bug", startedAt: 0, workspace: workspace,
        agent: agent)
    }
    ofWork = session(work.id, nil)
    ofShop = session(work.id, shopMain.id)
    ofDev = session(work.id, dev.id)
    ofBlog = session(work.id, blogMain.id)
    overview = Overview(sessions: [
      ofWork, ofShop, ofDev, ofBlog, session(home.id, nil), session(nil, nil),
    ])
    workspaces.replace([work, home])
  }

  private func listed(by agent: Agent) -> Set<UUID> {
    Set(workspaces.sessions(listedBy: agent, in: work, overview: overview).map(\.id))
  }

  private func owner(of session: Session, listedBy agent: Agent) -> String? {
    workspaces.owner(of: taskSummaries([session])[0], listedBy: agent, in: work)?.name
  }

  @Test func theMainAgentOfAWorkspaceListsTheWholeWorkspace() {
    #expect(listed(by: work.mainAgent) == [ofWork.id, ofShop.id, ofDev.id, ofBlog.id])
  }

  @Test func theMainAgentOfAProjectListsEachAgentOfItsProject() {
    #expect(listed(by: shopMain) == [ofShop.id, ofDev.id])
  }

  @Test func anotherAgentListsItsOwnTasks() {
    #expect(listed(by: dev) == [ofDev.id])
  }

  @Test func aRowNamesItsOwnerOnlyWhenItIsAnotherAgent() {
    #expect(owner(of: ofWork, listedBy: work.mainAgent) == nil)
    #expect(owner(of: ofShop, listedBy: work.mainAgent) == "Shop")
    #expect(owner(of: ofDev, listedBy: work.mainAgent) == "Development")
    #expect(owner(of: ofBlog, listedBy: work.mainAgent) == "Blog")
    #expect(owner(of: ofShop, listedBy: shopMain) == nil)
    #expect(owner(of: ofDev, listedBy: shopMain) == "Development")
  }
}
