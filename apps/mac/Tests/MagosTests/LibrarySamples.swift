import Foundation
import MagosProtocol

/// Answers of an inspection and items of a place for the tests of the
/// library, with nil for each field that a test does not name.
extension Inspected {
  static func answer(
    id: UUID = UUID(), commit: String? = nil, kind: String? = "plugin", name: String? = "craft",
    hooks: [Hook]? = nil, servers: [Server]? = nil, lsp: [Server]? = nil,
    files: [ExtensionFile]? = nil, diff: String? = nil, error: String? = nil, ref: String? = nil,
    ahead: Bool? = nil
  ) -> Inspected {
    Inspected(
      id: id, commit: commit, kind: kind, name: name, description: nil, version: nil, skills: nil,
      commands: nil, agents: nil, hooks: hooks, servers: servers, lsp: lsp, other: nil,
      files: files, filesCut: nil, diff: diff, diffCut: nil, error: error, ref: ref, ahead: ahead)
  }
}

extension Extension {
  static func item(
    id: UUID = UUID(), source: String = "https://git.example/acme/craft.git", path: String? = nil,
    commit: String, name: String = "craft", ref: String? = nil, kind: String? = "plugin"
  ) -> Extension {
    Extension(
      id: id, source: source, path: path, commit: commit, name: name, ref: ref, kind: kind)
  }
}
