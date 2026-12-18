import MagosProtocol
import SwiftUI

/// The sheet of Show Contents…: "Reading craft…" while a Servo reads the
/// pinned commit of the item again, then "craft in Work" with the block of
/// the contents, or the error of the read in red, and Done.
struct ContentsSheet: View {
  let workspaces: WorkspaceStore
  let owner: GrantOwner
  let item: Extension
  @Environment(LibraryChecks.self) private var checks
  @State private var answer: Inspected?

  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      HStack(spacing: 8) {
        Text(
          answer == nil ? "Reading \(item.name)…" : "\(item.name) in \(workspaces.name(of: owner))"
        )
        .sheetTitle()
        if answer == nil {
          ProgressView().controlSize(.small)
        }
      }
      .padding([.horizontal, .top], 20)
      .padding(.bottom, 12)
      ScrollView {
        if let error = answer?.error {
          Text(error).foregroundStyle(.red).frame(maxWidth: .infinity, alignment: .leading)
        } else if let answer {
          ContentsBlock(
            answer: answer, source: item.source, folder: item.path,
            connectors: workspaces.connectors)
        }
      }
      .contentMargins(.horizontal, 20, for: .scrollContent)
      .contentMargins(.bottom, 16, for: .scrollContent)
      Divider()
      HStack {
        Spacer()
        Button("Done") { workspaces.sheet = nil }.keyboardShortcut(.defaultAction)
      }
      .padding(.horizontal, 20)
      .padding(.vertical, 14)
    }
    .frame(width: 620)
    .frame(minHeight: 300, idealHeight: 640)
    .presentationCornerRadius(18)
    .task {
      answer = await checks.read(source: item.source, path: item.path, ref: item.commit, from: nil)
    }
  }
}
