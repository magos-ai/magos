import Foundation
import MagosProtocol

/// What of an answer runs on the Mac in each session: its hooks, each event
/// once and as the harness names it, its MCP and language servers, and its
/// files that can run as programs. Empty when nothing runs.
func runsSummary(_ answer: Inspected) -> [String] {
  var lines: [String] = []
  if let hooks = answer.hooks, !hooks.isEmpty {
    var events: [String] = []
    for hook in hooks where !events.contains(hook.event) {
      events.append(hook.event)
    }
    lines.append("\(count(hooks.count, "hook")): \(events.joined(separator: ", ")).")
  }
  if let servers = answer.servers, !servers.isEmpty {
    lines.append("\(count(servers.count, "MCP server")): \(names(servers)).")
  }
  if let lsp = answer.lsp, !lsp.isEmpty {
    lines.append("\(count(lsp.count, "language server")): \(names(lsp)).")
  }
  let programs = answer.files?.filter(\.executable).count ?? 0
  if programs == 1 {
    lines.append("1 file can run as a program.")
  } else if programs > 1 {
    lines.append("\(programs) files can run as programs.")
  }
  return lines
}

/// What runs differently in the new answer than in the old one: each hook
/// that is new or gone, each MCP and language server that is new, gone or
/// runs another command, and each changed file that can run.
func runChanges(old: Inspected, new: Inspected, changed: [String]) -> [String] {
  let before = old.hooks ?? []
  let after = new.hooks ?? []
  var lines = after.filter { !before.contains($0) }.map { "Hook \($0.event), new: \($0.run)" }
  lines += before.filter { !after.contains($0) }.map { "Hook \($0.event), gone: \($0.run)" }
  lines += serverChanges("MCP server", old.servers ?? [], new.servers ?? [])
  lines += serverChanges("Language server", old.lsp ?? [], new.lsp ?? [])
  let programs = Set((new.files ?? []).filter(\.executable).map(\.path))
  lines += changed.filter(programs.contains).map { "\($0) can run, and changed." }
  return lines
}

private func serverChanges(_ kind: String, _ old: [Server], _ new: [Server]) -> [String] {
  var lines: [String] = []
  for server in new {
    switch old.first(where: { $0.name == server.name }) {
    case nil: lines.append("\(kind) \(server.name), new: \(server.run)")
    case let was? where was.run != server.run:
      lines.append("\(kind) \(server.name), changed: \(server.run)")
    default: break  // The same server, with the same command.
    }
  }
  for server in old where !new.contains(where: { $0.name == server.name }) {
    lines.append("\(kind) \(server.name), gone: \(server.run)")
  }
  return lines
}

private func count(_ n: Int, _ noun: String) -> String {
  n == 1 ? "1 \(noun)" : "\(n) \(noun)s"
}

private func names(_ servers: [Server]) -> String {
  servers.map(\.name).joined(separator: ", ")
}
