import Foundation
import MagosProtocol

/// The host and the path of the git link of a skill or a plugin: an
/// `https://` or an `ssh://` link, or the scp form `user@host:path`.
struct GitSource: Equatable {
  let host: String
  /// The path on the host, with no `.git`.
  let path: String
  /// An `https` link, which a browser opens.
  let isWeb: Bool
  /// The port of an `https` link, nil for its default.
  private let port: Int?
  /// The scp form, which a person reads as `host:path`.
  private let scp: Bool

  init?(_ source: String) {
    if source.contains("://") {
      guard let url = URL(string: source), let host = url.host(), !host.isEmpty,
        url.scheme == "https" || url.scheme == "ssh"
      else { return nil }
      self.host = host
      path = Self.trim(String(url.path().drop { $0 == "/" }))
      isWeb = url.scheme == "https"
      port = isWeb ? url.port : nil
      scp = false
    } else {
      guard let at = source.firstIndex(of: "@"),
        let colon = source[at...].firstIndex(of: ":")
      else { return nil }
      host = String(source[source.index(after: at)..<colon])
      path = Self.trim(String(source[source.index(after: colon)...]))
      isWeb = false
      port = nil
      scp = true
    }
    if host.isEmpty || path.isEmpty {
      return nil
    }
  }

  /// The source as a person reads it, with " › " and the folder when there
  /// is one.
  func line(folder: String?) -> String {
    let line = scp ? "\(host):\(path)" : "\(host)/\(path)"
    guard let folder, !folder.isEmpty else { return line }
    return "\(line) › \(folder)"
  }

  /// The page of the repository for a browser: an `https` link with its
  /// port and with no name or password of the link; nil for another link.
  var page: URL? {
    guard isWeb else { return nil }
    var parts = URLComponents()
    parts.scheme = "https"
    parts.host = host
    parts.port = port
    // The path of a URL is escaped already.
    parts.percentEncodedPath = "/" + path
    return parts.url
  }

  private static func trim(_ path: String) -> String {
    path.hasSuffix(".git") ? String(path.dropLast(4)) : path
  }
}

/// The pages of the tags and the commits of one repository on the host of
/// a connector.
struct VersionPages: Equatable {
  let connector: Connector
  let path: String

  func tag(_ name: String) -> URL? {
    connector.page(connector.webTag, path: path, ["tag": name])
  }

  func commit(_ id: String) -> URL? {
    connector.page(connector.webCommit, path: path, ["commit": id])
  }
}

/// The pages of the versions of a source: those of the connector whose page
/// of its path is on its host, or nil when no connector has that host.
func versionPages(of source: String, in connectors: [Connector]) -> VersionPages? {
  guard let git = GitSource(source) else { return nil }
  return connectors.first { $0.page(of: git.path)?.host() == git.host }
    .map { VersionPages(connector: $0, path: git.path) }
}

/// The link of a field as the Servo takes it: no space at its ends and no
/// slash at its end, so that "…/craft/" reads the same copy as "…/craft".
/// A link of only slashes stays, for the Servo to refuse.
func linkSource(_ text: String) -> String {
  let link = text.trimmingCharacters(in: .whitespacesAndNewlines)
  guard let end = link.lastIndex(where: { $0 != "/" }) else { return link }
  return String(link[...end])
}

/// The folder of a field as the core takes it: no space and no slash at its
/// ends, as a path pasted from a shell has one, and nil for the root.
func folderPath(_ text: String) -> String? {
  let path = text.trimmingCharacters(in: .whitespaces).trimmingCharacters(
    in: CharacterSet(charactersIn: "/"))
  return path.isEmpty ? nil : path
}
