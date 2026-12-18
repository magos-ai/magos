import Foundation
import MagosProtocol
import Testing

@testable import Magos

private let pages = Connector(
  id: "git", title: "Git", resource: nil, example: nil, help: nil, many: nil, one: nil,
  list: nil, web: "https://h.example/{path}", webCommit: "https://h.example/{path}/commit/{commit}",
  webTag: "https://h.example/{path}/releases/tag/{tag}")
private let sha = "3f9c2e1" + String(repeating: "a", count: 33)

@Test func theLineOfEachFormOfASource() {
  #expect(
    GitSource("https://git.example/acme/craft.git")?.line(folder: nil) == "git.example/acme/craft")
  #expect(
    GitSource("ssh://git@host.example:2222/acme/agent-skills.git")?.line(folder: "skills/pdf")
      == "host.example/acme/agent-skills › skills/pdf")
  #expect(
    GitSource("git@gitlab.example:globex/lint-plugin.git")?.line(folder: nil)
      == "gitlab.example:globex/lint-plugin")
  #expect(GitSource("git@gitlab.example:globex/lint-plugin.git")?.isWeb == false)
  #expect(GitSource("ssh://git@host.example/acme/x.git")?.isWeb == false)
  #expect(GitSource("https://git.example/acme/craft")?.isWeb == true)
  #expect(GitSource("file:///tmp/x") == nil)
  #expect(GitSource("not a link") == nil)
}

@Test func aConnectorGivesThePagesOfEachFormOfItsHost() {
  for source in [
    "https://h.example/acme/x.git", "git@h.example:acme/x.git", "ssh://git@h.example/acme/x.git",
  ] {
    let found = versionPages(of: source, in: [pages])
    #expect(found?.tag("v1.0.0")?.absoluteString == "https://h.example/acme/x/releases/tag/v1.0.0")
    #expect(found?.commit(sha)?.absoluteString == "https://h.example/acme/x/commit/" + sha)
  }
  #expect(versionPages(of: "https://other.example/acme/x", in: [pages]) == nil)
}

@Test func aTagLinkEscapesEachPart() {
  #expect(
    pages.page(pages.webTag, path: "acme/x", ["tag": "release/v1#2%"])?.absoluteString
      == "https://h.example/acme/x/releases/tag/release/v1%232%25")
  let plain = Connector(
    id: "plain", title: "Plain", resource: nil, example: nil, help: nil, many: nil, one: nil,
    list: nil, web: "https://h.example/{path}", webCommit: nil, webTag: nil)
  #expect(plain.page(plain.webTag, path: "acme/x", ["tag": "v1"]) == nil)
}

/// The folder as the core takes it: no space and no slash at its ends, and
/// nil for the root.
@Test func theFolderOfAField() {
  #expect(folderPath(" skills/x/ ") == "skills/x")
  #expect(folderPath("/skills/x") == "skills/x")
  #expect(folderPath("") == nil)
  #expect(folderPath(" / ") == nil)
}

/// The link as the Servo takes it: no space at its ends and no slash at its
/// end, so "…/craft/" reads the same copy as "…/craft". A link of only
/// slashes stays, for the Servo to refuse.
@Test func theLinkOfAField() {
  #expect(linkSource(" https://h.example/acme/craft/ \n") == "https://h.example/acme/craft")
  #expect(linkSource("git@h.example:acme/craft.git//") == "git@h.example:acme/craft.git")
  #expect(linkSource("https://h.example/acme/craft.git") == "https://h.example/acme/craft.git")
  #expect(linkSource("  ") == "")
  #expect(linkSource("/") == "/")
}

/// The page of a link for Open the Link: its port stays, and no name or
/// password of the link goes to the browser.
@Test func theWebPageOfASource() {
  #expect(
    GitSource("https://me:secret@git.example:8443/team/plugin.git")?.page?.absoluteString
      == "https://git.example:8443/team/plugin")
  #expect(
    GitSource("https://git.example/acme/craft.git")?.page?.absoluteString
      == "https://git.example/acme/craft")
  #expect(GitSource("git@git.example:acme/craft.git")?.page == nil)
  // The path of a link is escaped once.
  #expect(
    GitSource("https://dev.example/org/My%20Project/_git/repo")?.page?.absoluteString
      == "https://dev.example/org/My%20Project/_git/repo")
}
