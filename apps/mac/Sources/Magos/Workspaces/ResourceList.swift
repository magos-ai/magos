import Foundation
import MagosProtocol

/// The list of the resources that a connector gives, as paths, and its
/// state: whether a new list is on its way, and why the last one failed.
struct ResourceList: Equatable {
  var paths: [String] = []
  var loading = false
  var failure: String?

  /// The paths of the stdout of a list command: each line trimmed and in
  /// lower case, the empty ones out, each path once.
  static func paths(in data: Data) -> [String] {
    var seen = Set<String>()
    return String(decoding: data, as: UTF8.self).split(whereSeparator: \.isNewline)
      .map { $0.trimmingCharacters(in: .whitespaces).lowercased() }
      .filter { !$0.isEmpty && seen.insert($0).inserted }
  }

  /// The kind of a resource: the connector's `many` for a path above a
  /// listed one, its `one` for a listed path, and nil for a path that the
  /// list does not know.
  func kind(of resource: String, in connector: Connector) -> String? {
    if paths.contains(where: { $0.hasPrefix(resource + "/") }) {
      return connector.many
    }
    return paths.contains(resource) ? connector.one : nil
  }

  /// The suggestions for the text of the resource field: the paths above
  /// the listed ones, then the listed paths, each with the text in it, at
  /// most `limit` together, the paths above first.
  func suggestions(for text: String, limit: Int = 8) -> (many: [String], one: [String]) {
    let text = text.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
    let fits = { (path: String) in text.isEmpty || path.contains(text) }
    var seen = Set<String>()
    var above: [String] = []
    for path in paths {
      for slash in path.indices where path[slash] == "/" {
        let parent = String(path[..<slash])
        if seen.insert(parent).inserted {
          above.append(parent)
        }
      }
    }
    let many = Array(above.filter(fits).prefix(limit))
    return (many, Array(paths.filter(fits).prefix(limit - many.count)))
  }
}

extension Connector {
  /// The web page of a resource: each part of its path escaped into the
  /// connector's `web`, as the core escapes a clone address, or nil when it
  /// has none or one that is not https.
  func page(of path: String) -> URL? {
    page(web, path: path)
  }

  /// The page of an address of the connector: `{path}` and each `{key}` of
  /// values filled, each part between slashes escaped, so a tag with `#` or
  /// `%` stays in its part; nil for no address or one that is not https.
  func page(_ address: String?, path: String, _ values: [String: String] = [:]) -> URL? {
    let allowed = CharacterSet.urlPathAllowed.subtracting(CharacterSet(charactersIn: ";,"))
    func escaped(_ text: String) -> String {
      text.split(separator: "/", omittingEmptySubsequences: false).map {
        $0.addingPercentEncoding(withAllowedCharacters: allowed) ?? ""
      }.joined(separator: "/")
    }
    guard var text = address else { return nil }
    text = text.replacing("{path}", with: escaped(path))
    for (key, value) in values {
      text = text.replacing("{\(key)}", with: escaped(value))
    }
    guard let url = URL(string: text), url.scheme == "https" else { return nil }
    return url
  }
}
