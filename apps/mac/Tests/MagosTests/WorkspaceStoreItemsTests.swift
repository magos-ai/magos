import Foundation
import MagosProtocol
import Testing

@testable import Magos

private let sha = String(repeating: "a", count: 40)
private let next = String(repeating: "b", count: 40)
private let source = "https://h.example/acme/craft.git"

private func work(_ items: [Extension] = [], projects: [Project] = []) -> Workspace {
  Workspace(
    id: UUID(), name: "Work", color: nil, glyph: nil, grants: [], projects: projects, agent: nil,
    extensions: items)
}

/// The adds, the updates and the removes of the skills and plugins of a
/// workspace or a project.
@MainActor
final class WorkspaceStoreItemsTests {
  private let core = FakeCore()
  private let store: WorkspaceStore

  init() {
    store = WorkspaceStore { [core] in await core.send($0, $1) }
  }

  /// An item goes with the commit, the ref, the kind and the name of the
  /// answer, and joins its workspace at its result.
  @Test func anItemJoinsItsOwnerAtItsResult() async {
    let w = work()
    store.replace([w])
    let answer = Inspected.answer(
      commit: sha, kind: "plugin", name: "craft", ref: "refs/tags/v2.14.0")
    let id = store.addExtension(
      to: .workspace(w.id), source: source, path: "skills/x", answer: answer)
    #expect(store.waiting.contains(id))
    core.answer(.done)
    await store.adding?.value
    guard case .addExtension(let add) = core.sent.last else {
      Issue.record("no addExtension was sent")
      return
    }
    #expect(
      add
        == AddExtension(
          id: id, workspace: w.id, project: nil, source: source, path: "skills/x", commit: sha,
          name: "craft", ref: "refs/tags/v2.14.0", kind: "plugin"))
    #expect(
      store.extensions(of: .workspace(w.id)) == [
        Extension(
          id: id, source: source, path: "skills/x", commit: sha, name: "craft",
          ref: "refs/tags/v2.14.0", kind: "plugin")
      ])
    #expect(!store.waiting.contains(id))
  }

  /// An update is an add of the same source and folder: it takes the place
  /// of the old item, and the others stay.
  @Test func anUpdateTakesThePlaceOfItsSourceAndFolder() async {
    let old = Extension.item(source: source, commit: sha, ref: "refs/tags/v2.14.0")
    let other = Extension.item(source: "https://h.example/acme/b.git", commit: sha, name: "b")
    let shop = Project(id: UUID(), name: "Shop", grants: [], agents: nil, extensions: [old, other])
    store.replace([work(projects: [shop])])
    let id = store.addExtension(
      to: .project(shop.id), source: source, path: nil,
      answer: .answer(commit: next, ref: "refs/tags/v2.15.0"))
    core.answer(.alreadyDone)
    await store.adding?.value
    guard case .addExtension(let add) = core.sent.last else {
      Issue.record("no addExtension was sent")
      return
    }
    #expect(add.project == shop.id)
    #expect(add.workspace == nil)
    #expect(store.extensions(of: .project(shop.id)).map(\.id) == [other.id, id])
    #expect(store.extensions(of: .project(shop.id)).last?.ref == "refs/tags/v2.15.0")
  }

  /// A refused item keeps the reason by its id, and joins nothing.
  @Test func aRefusedItemKeepsItsReason() async {
    let w = work()
    store.replace([w])
    let id = store.addExtension(
      to: .workspace(w.id), source: source, path: nil, answer: .answer(commit: sha))
    let why = "Work has a plugin named craft from h.example/b/craft: remove it first."
    core.answer(.refused, reason: why)
    await store.adding?.value
    #expect(store.refusals[id] == why)
    #expect(store.extensions(of: .workspace(w.id)).isEmpty)
  }

  /// A removed item leaves at its result; a refused remove keeps it, with
  /// its reason.
  @Test func aRemovedItemLeavesAtItsResult() async {
    let item = Extension.item(source: source, commit: sha)
    let w = work([item])
    store.replace([w])
    store.removeExtension(item.id, from: .workspace(w.id))
    #expect(store.removing.contains(item.id))
    core.answer(.unavailable, reason: "the core went away")
    await store.adding?.value
    #expect(store.refusals[item.id] == "the core went away")
    #expect(store.extensions(of: .workspace(w.id)) == [item])
    store.removeExtension(item.id, from: .workspace(w.id))
    #expect(store.refusals[item.id] == nil, "a new remove drops the old reason")
    core.answer(.done)
    await store.adding?.value
    guard case .removeExtension(let remove) = core.sent.last else {
      Issue.record("no removeExtension was sent")
      return
    }
    #expect(remove.extension == item.id)
    #expect(!store.removing.contains(item.id))
    #expect(store.extensions(of: .workspace(w.id)).isEmpty)
  }

  /// A sheet of an item closes when a welcome no longer holds the item.
  @Test func theSheetOfAGoneItemCloses() {
    let item = Extension.item(source: source, commit: sha)
    var w = work([item])
    store.replace([w])
    store.sheet = .contents(.workspace(w.id), item.id)
    store.replace([w])
    #expect(store.sheet == .contents(.workspace(w.id), item.id))
    w.extensions = []
    store.replace([w])
    #expect(store.sheet == nil)
    store.sheet = .update(.workspace(w.id), item.id)
    store.replace([w])
    #expect(store.sheet == nil)
  }

  /// The name of a workspace or a project, as the sheets name it.
  @Test func anOwnerHasItsName() {
    let shop = Project(id: UUID(), name: "Shop", grants: [], agents: nil, extensions: nil)
    let w = work(projects: [shop])
    store.replace([w])
    #expect(store.name(of: .workspace(w.id)) == "Work")
    #expect(store.name(of: .project(shop.id)) == "Shop")
    #expect(store.name(of: .project(UUID())) == "")
  }

  /// The core lists the items in the order of their adds, and an update is a
  /// new add: the page lists them by name, so a row never jumps.
  @Test func itemsComeByName() {
    let w = work([
      .item(source: "https://h.example/z.git", commit: sha, name: "zeta"),
      .item(source: "https://h.example/a.git", commit: sha, name: "Alpha"),
      .item(source: "https://h.example/b.git", commit: sha, name: "beta"),
    ])
    store.replace([w])
    #expect(store.extensions(of: .workspace(w.id)).map(\.name) == ["Alpha", "beta", "zeta"])
    #expect(store.extensions(of: .workspace(UUID())).isEmpty)
  }
}
