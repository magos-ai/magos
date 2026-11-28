import Foundation
import MagosProtocol
import Testing

private struct Case: Decodable {
  var entries: [LogEntry]
  var overview: Overview
}

private let casesFolder = URL(filePath: #filePath).deletingLastPathComponent()
  .appending(path: "../../cases")

/// The case files, in the order of their names.
private func caseFiles() -> [URL] {
  let files =
    (try? FileManager.default.contentsOfDirectory(
      at: casesFolder, includingPropertiesForKeys: nil)) ?? []
  return files.filter { $0.pathExtension == "json" }.sorted { $0.path < $1.path }
}

/// The folder holds at least the five hand cases: with no file, the test
/// below would run nothing and pass.
@Test func casesFolderIsNotEmpty() {
  #expect(caseFiles().count >= 5)
}

/// Folding the entries of a case from an empty overview gives its overview.
@Test(arguments: caseFiles())
func foldGivesTheOverview(_ file: URL) throws {
  let content = try JSONDecoder().decode(Case.self, from: Data(contentsOf: file))
  let got = content.entries.reduce(Overview(sessions: [])) { fold($0, $1) }
  #expect(got == content.overview)
}
