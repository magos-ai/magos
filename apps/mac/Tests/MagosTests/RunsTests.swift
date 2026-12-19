import Foundation
import MagosProtocol
import Testing

@testable import Magos

private func hook(_ event: String, _ run: String = "x.sh") -> Hook {
  Hook(event: event, type: "command", run: run)
}

private func file(_ path: String, executable: Bool) -> ExtensionFile {
  ExtensionFile(path: path, size: 1, executable: executable, link: nil)
}

@Test func whatRunsInEachSession() {
  let answer = Inspected.answer(
    hooks: [
      hook("SessionStart"), hook("SubagentStart"), hook("PreToolUse", "a.sh"),
      hook("PreToolUse", "b.sh"), hook("UserPromptSubmit"), hook("SessionStart", "c.sh"),
    ],
    servers: [Server(name: "docs", run: "npx docs")], lsp: [Server(name: "gopls", run: "gopls")],
    files: [file("a.sh", executable: true), file("b.md", executable: false)])
  #expect(
    runsSummary(answer) == [
      "6 hooks: SessionStart, SubagentStart, PreToolUse, UserPromptSubmit.",
      "1 MCP server: docs.", "1 language server: gopls.", "1 file can run as a program.",
    ])
  #expect(runsSummary(.answer(hooks: [hook("Stop")])) == ["1 hook: Stop."])
  #expect(runsSummary(.answer(files: [file("b.md", executable: false)])).isEmpty)
  let many = (1...81).map { file("bin/\($0)", executable: true) }
  #expect(runsSummary(.answer(files: many)) == ["81 files can run as programs."])
}

@Test func theChangesInWhatRuns() {
  let old = Inspected.answer(
    hooks: [hook("SessionStart", "old.sh"), hook("Stop")],
    servers: [Server(name: "docs", run: "npx docs@1"), Server(name: "gone", run: "g")])
  let new = Inspected.answer(
    hooks: [hook("Stop"), hook("PreToolUse", "guard.sh")],
    servers: [Server(name: "docs", run: "npx docs@2")], lsp: [Server(name: "gopls", run: "gopls")],
    files: [file("hooks/rules.sh", executable: true), file("README.md", executable: false)])
  #expect(
    runChanges(old: old, new: new, changed: ["hooks/rules.sh", "README.md"]) == [
      "Hook PreToolUse, new: guard.sh", "Hook SessionStart, gone: old.sh",
      "MCP server docs, changed: npx docs@2", "MCP server gone, gone: g",
      "Language server gopls, new: gopls", "hooks/rules.sh can run, and changed.",
    ])
  #expect(runChanges(old: new, new: new, changed: []).isEmpty)
}
