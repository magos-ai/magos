import Foundation
import MagosProtocol
import Testing

@testable import Magos

private let sha = "3f9c2e1" + String(repeating: "a", count: 33)
private let next = "9e1f3b2" + String(repeating: "b", count: 33)

private func text(_ s: AttributedString) -> String { String(s.characters) }

@Test func theVersionText() {
  #expect(
    text(versionText(kind: "plugin", ref: "refs/tags/v2.14.0", commit: sha, checked: nil))
      == "Plugin · v2.14.0")
  #expect(
    text(versionText(kind: "skill", ref: "refs/heads/main", commit: sha, checked: nil))
      == "Skill · commit 3f9c2e1 of main")
  #expect(
    text(
      versionText(kind: "skill", ref: "refs/heads/main", commit: sha, checked: "refs/heads/main"))
      == "Skill · commit 3f9c2e1 of main, no release")
  #expect(
    text(versionText(kind: "skill", ref: "refs/heads/main", commit: sha, checked: "refs/tags/v1.0"))
      == "Skill · commit 3f9c2e1 of main")
  #expect(
    text(versionText(kind: nil, ref: nil, commit: sha, checked: nil)) == "Plugin · commit 3f9c2e1")
}

@Test func theReleaseText() {
  #expect(
    text(releaseText(ref: "refs/tags/v7.0.2", commit: sha)) == "the release v7.0.2, commit 3f9c2e1")
  #expect(text(releaseText(ref: "refs/heads/main", commit: sha)) == "commit 3f9c2e1 of main")
  #expect(text(releaseText(ref: nil, commit: sha)) == "commit 3f9c2e1")
}

private let pages = VersionPages(
  connector: Connector(
    id: "git", title: "Git", resource: nil, example: nil, help: nil, many: nil, one: nil,
    list: nil, web: "https://h.example/{path}",
    webCommit: "https://h.example/{path}/commit/{commit}",
    webTag: "https://h.example/{path}/tag/{tag}"),
  path: "acme/x")

@Test func theTagAndTheCommitAreLinks() {
  let links = releaseText(ref: "refs/tags/v7.0.2", commit: sha, pages: pages).runs.compactMap(
    \.link)
  #expect(
    links.map(\.absoluteString) == [
      "https://h.example/acme/x/tag/v7.0.2", "https://h.example/acme/x/commit/" + sha,
    ])
}

@Test func anUpdateIsOfferedOnlyForANewerChange() {
  let item = Extension.item(commit: sha, ref: "refs/tags/v1.2.1")
  // Releases on release branches: v1.9.0 is no descendant of v1.2.1.
  #expect(
    offersUpdate(item, .answer(commit: next, diff: "d", ref: "refs/tags/v1.9.0", ahead: false)))
  #expect(
    !offersUpdate(item, .answer(commit: next, diff: "d", ref: "refs/tags/v1.0.0", ahead: true)))
  let onMain = Extension.item(commit: sha, ref: "refs/heads/main")
  #expect(
    offersUpdate(onMain, .answer(commit: next, diff: "d", ref: "refs/heads/main", ahead: true)))
  #expect(
    !offersUpdate(onMain, .answer(commit: next, diff: "", ref: "refs/heads/main", ahead: true)))
  #expect(
    !offersUpdate(onMain, .answer(commit: next, diff: "d", ref: "refs/heads/main", ahead: nil)))
  #expect(
    !offersUpdate(onMain, .answer(commit: sha, diff: "d", ref: "refs/heads/main", ahead: true)))
  #expect(
    !offersUpdate(onMain, .answer(commit: next, diff: "d", error: "x", ref: nil, ahead: true)))
  let nine = Extension.item(commit: sha, ref: "refs/tags/v9.0")
  #expect(
    offersUpdate(
      nine, .answer(commit: next, diff: "d", ref: "refs/tags/v99999999999999999999.0", ahead: false)
    ))
}

@Test func theLabelOfAnUpdate() {
  #expect(updateLabel(.answer(commit: next, ref: "refs/tags/v2.15.0")) == "Update to v2.15.0…")
  #expect(updateLabel(.answer(commit: next, ref: "refs/heads/main")) == "Update to 9e1f3b2…")
}

@Test func aTwinBySourceOrByKindAndName() {
  let items = [
    Extension.item(
      source: "https://h.example/a/craft.git", commit: sha, name: "craft", kind: "plugin")
  ]
  #expect(
    twin(source: "https://h.example/a/craft.git", path: nil, kind: nil, name: "x", in: items) != nil
  )
  #expect(
    twin(
      source: "https://h.example/b/craft.git", path: nil, kind: "plugin", name: "craft", in: items)
      != nil)
  #expect(
    twin(
      source: "https://h.example/b/craft.git", path: nil, kind: "skill", name: "craft", in: items)
      == nil)
  #expect(
    twin(source: "https://h.example/b/craft.git", path: nil, kind: nil, name: "craft", in: items)
      == nil)
  #expect(
    twin(source: "https://h.example/a/craft.git", path: "skills/x", kind: nil, name: "x", in: items)
      == nil)
}

/// The line of an update: a comma after a release, none after a branch.
@Test func theLineOfAnUpdate() {
  let release = Extension.item(commit: sha, ref: "refs/tags/v2.14.0")
  let branch = Extension.item(commit: sha, ref: "refs/heads/main")
  let newRelease = Inspected.answer(commit: next, ref: "refs/tags/v2.15.0")
  let newBranch = Inspected.answer(commit: next, ref: "refs/heads/main")
  #expect(
    text(updateLine(from: release, to: newRelease))
      == "From the release v2.14.0, commit 3f9c2e1, to the release v2.15.0, commit 9e1f3b2")
  #expect(
    text(updateLine(from: branch, to: newBranch))
      == "From commit 3f9c2e1 of main to commit 9e1f3b2 of main")
  #expect(
    text(updateLine(from: release, to: newBranch))
      == "From the release v2.14.0, commit 3f9c2e1, to commit 9e1f3b2 of main")
}

/// On a project's page, the line of the workspace's item that the new one
/// takes the place of.
@Test func theLineOfTheWorkspacesTwin() {
  let release = twinLine(
    .item(commit: sha, ref: "refs/tags/v2.14.0"), workspace: "Work", project: "Shop",
    pages: pages)
  #expect(text(release) == "Work has craft at v2.14.0. Shop uses this one in its place.")
  #expect(release.runs.compactMap(\.link) == [pages.tag("v2.14.0")!])
  let branch = twinLine(
    .item(commit: sha, ref: "refs/heads/main"), workspace: "Work", project: "Shop",
    pages: pages)
  #expect(text(branch) == "Work has craft at commit 3f9c2e1. Shop uses this one in its place.")
  #expect(branch.runs.compactMap(\.link) == [pages.commit(sha)!])
}

/// A link updates the item of the same folder from the same repository,
/// typed with or without its last ".git".
@Test func theItemThatALinkUpdates() {
  let item = Extension.item(source: "https://git.example/acme/craft.git", commit: sha)
  #expect(updated(by: "https://git.example/acme/craft", path: nil, in: [item]) == item)
  #expect(updated(by: "https://git.example/acme/craft.git", path: "", in: [item]) == item)
  #expect(updated(by: "https://git.example/acme/craft", path: "skills/x", in: [item]) == nil)
  #expect(updated(by: "https://git.example/acme/craft2", path: nil, in: [item]) == nil)
}

/// Why the sheet of an update has nothing to update to.
@Test func theNoticeOfAnUpdate() {
  let item = Extension.item(commit: sha, ref: "refs/tags/v2.14.0")
  let same = Inspected.answer(commit: sha, ref: "refs/tags/v2.14.0")
  let older = Inspected.answer(commit: next, ref: "refs/tags/v2.13.0")
  let newer = Inspected.answer(commit: next, ref: "refs/tags/v2.15.0")
  #expect(updateNotice(item, same, named: true, place: "Work") == "Work has craft at this version.")
  #expect(
    updateNotice(item, older, named: false, place: "Work")
      == "This is not newer than the version in Work.")
  #expect(updateNotice(item, older, named: true, place: "Work") == nil)
  #expect(updateNotice(item, newer, named: false, place: "Work") == nil)
}

/// Only a tag of numbers is a release, and with the same numbers, more of
/// them come later, as the Servo orders them.
@Test func theNumbersOfARelease() {
  for ref in ["refs/tags/v1.9.0-rc1", "refs/tags/v01.2", "refs/tags/nightly", "refs/heads/v1.0"] {
    #expect(versionNumbers(ref) == nil)
  }
  #expect(versionLess(["1", "10"], ["1", "10", "0"]))
  #expect(versionLess(["1", "9", "0"], ["1", "10", "0"]))
  let rc = Extension.item(commit: sha, ref: "refs/tags/v1.9.0-rc1")
  #expect(isNewer(.answer(commit: next, ref: "refs/tags/v1.8.0", ahead: true), than: rc))
}
