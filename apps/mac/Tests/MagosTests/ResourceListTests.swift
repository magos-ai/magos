import Foundation
import MagosProtocol
import Testing

@testable import Magos

private let git = Connector(
  id: "git", title: "Git", resource: nil, example: nil, help: nil, many: "all repositories",
  one: "one repository", list: true, web: "https://git.example/{path}", webCommit: nil,
  webTag: nil)
private let list = ResourceList(paths: [
  "acme/shop", "acme/shop-admin", "ivan-k/dotfiles", "magos-ai/magos",
])

/// A parent of a listed path holds many, a listed path one, and the list
/// knows nothing of the rest.
@Test func kindOfAResource() {
  #expect(list.kind(of: "acme", in: git) == "all repositories")
  #expect(list.kind(of: "acme/shop", in: git) == "one repository")
  #expect(list.kind(of: "other", in: git) == nil)
  #expect(list.kind(of: "acme/sh", in: git) == nil)
}

/// The suggestions hold the text, the parents first, at most 8.
@Test func suggestionsOfTheField() {
  let sh = list.suggestions(for: " SH")
  #expect(sh.many == [])
  #expect(sh.one == ["acme/shop", "acme/shop-admin"])
  let all = list.suggestions(for: "")
  #expect(all.many == ["acme", "ivan-k", "magos-ai"])
  #expect(all.one == list.paths)
  let one = ResourceList(paths: (1...10).map { "acme/r\($0)" }).suggestions(for: "")
  #expect(one.many == ["acme"])
  #expect(one.one.count == 7)
  #expect(ResourceList(paths: ["g/sub/proj"]).suggestions(for: "").many == ["g", "g/sub"])
}

@Test func pathsOfAList() {
  #expect(ResourceList.paths(in: Data("B/x\r\n\nb/x\n a/y \n".utf8)) == ["b/x", "a/y"])
  #expect(ResourceList.paths(in: Data()) == [])
}

/// The page of a resource: each part of the path escaped into the web
/// address; none for a connector with no address or one that is not https.
@Test func pageOfAResource() {
  #expect(git.page(of: "acme/shop") == URL(string: "https://git.example/acme/shop"))
  #expect(git.page(of: "a#b/c?d") == URL(string: "https://git.example/a%23b/c%3Fd"))
  #expect(git.page(of: "a;b,c") == URL(string: "https://git.example/a%3Bb%2Cc"))
  var plain = git
  plain.web = nil
  #expect(plain.page(of: "acme") == nil)
  plain.web = "file:///{path}"
  #expect(plain.page(of: "acme") == nil)
}
