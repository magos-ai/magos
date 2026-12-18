import MagosProtocol
import SwiftUI

/// The sheet of an update: "Update craft in Work?", the line from the
/// version of the item to the new one, and Changes, with what runs
/// differently, the counts and the diff, or Contents, the block of the new
/// version. Update sends the add of the new version, and the sheet closes
/// when the store holds it. The sheet of a row opens it on the answer of
/// the check, and the sheet of an add on the answer of its read; `named`
/// says that the person named the ref, which may go back.
struct UpdateView: View {
  let workspaces: WorkspaceStore
  let item: Extension
  let answer: Inspected
  let owner: GrantOwner
  let named: Bool
  @Environment(LibraryChecks.self) private var checks
  @State private var showing = Showing.changes
  /// The read of the pinned commit, to compare what runs.
  @State private var old: Inspected?
  @State private var adding: UUID?

  private enum Showing { case changes, contents }

  private var place: String { workspaces.name(of: owner) }
  private var refusal: String? { adding.flatMap { workspaces.refusals[$0] } }
  private var waiting: Bool { adding != nil && refusal == nil }
  private var notice: String? { updateNotice(item, answer, named: named, place: place) }

  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      HStack(alignment: .top, spacing: 12) {
        VStack(alignment: .leading, spacing: 2) {
          Text("Update \(item.name) in \(place)?").sheetTitle()
          Text(
            updateLine(
              from: item, to: answer,
              pages: versionPages(of: item.source, in: workspaces.connectors))
          )
          .font(.callout).foregroundStyle(.secondary)
          if let notice {
            Text(notice).font(.callout)
          }
        }
        Spacer()
        Picker("What to show", selection: $showing) {
          Text("Changes").tag(Showing.changes)
          Text("Contents").tag(Showing.contents)
        }
        .pickerStyle(.segmented)
        .labelsHidden()
        .fixedSize()
      }
      .padding([.horizontal, .top], 20)
      .padding(.bottom, 12)
      ScrollView {
        switch showing {
        case .changes: ChangesView(answer: answer, old: old, folder: item.path)
        case .contents:
          ContentsBlock(
            answer: answer, source: item.source, folder: item.path,
            connectors: workspaces.connectors)
        }
      }
      .contentMargins(.horizontal, 20, for: .scrollContent)
      .contentMargins(.bottom, 16, for: .scrollContent)
      Divider()
      VStack(alignment: .trailing, spacing: 8) {
        if let refusal {
          Text(refusal).font(.callout).foregroundStyle(.red)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        HStack(spacing: 8) {
          ProgressView().controlSize(.small).opacity(waiting ? 1 : 0)
            .accessibilityHidden(!waiting)
          Button("Cancel") { workspaces.sheet = nil }.keyboardShortcut(.cancelAction)
          // A cut diff, a cut list or a failed comparison leaves it on: each
          // note says what the sheet does not show, and the person decides.
          Button("Update") {
            adding = workspaces.addExtension(
              to: owner, source: item.source, path: item.path, answer: answer)
          }
          .keyboardShortcut(.defaultAction)
          .disabled(notice != nil || waiting)
        }
      }
      .frame(maxWidth: .infinity, alignment: .trailing)
      .padding(.horizontal, 20)
      .padding(.vertical, 14)
    }
    .frame(width: 680)
    .frame(minHeight: 300, idealHeight: 640)
    .presentationCornerRadius(18)
    .task {
      old = await checks.read(source: item.source, path: item.path, ref: item.commit, from: nil)
    }
    .onChange(of: workspaces.waiting) {
      if let adding, !workspaces.waiting.contains(adding), refusal == nil {
        workspaces.sheet = nil
      }
    }
  }
}

/// The sheet of an update from a row. It keeps the item and the answer
/// that it opened on: the update replaces the item, and a later check may
/// bring another answer, and neither changes or empties the sheet.
struct RowUpdateSheet: View {
  let workspaces: WorkspaceStore
  let owner: GrantOwner
  @State private var opened: (item: Extension, answer: Inspected)?

  init(workspaces: WorkspaceStore, owner: GrantOwner, item: Extension?, answer: Inspected?) {
    self.workspaces = workspaces
    self.owner = owner
    _opened = State(initialValue: item.flatMap { item in answer.map { (item, $0) } })
  }

  var body: some View {
    if let opened {
      UpdateView(
        workspaces: workspaces, item: opened.item, answer: opened.answer, owner: owner,
        named: false)
    }
  }
}

/// Changes: what runs differently, once the read of the pinned commit
/// came, the counts of the diff, and its lines.
private struct ChangesView: View {
  let answer: Inspected
  let old: Inspected?
  let folder: String?

  var body: some View {
    let diff = DiffSummary(answer.diff ?? "")
    VStack(alignment: .leading, spacing: 12) {
      if let old, let error = old.error {
        Text("Could not compare what runs: \(error).").contentFont(.callout).foregroundStyle(
          .secondary)
      } else if let old {
        let changes = runChanges(old: old, new: answer, changed: diff.files(in: folder))
        if !changes.isEmpty {
          RunsNote(title: "Changes in what runs", lines: changes)
        }
      } else {
        HStack(spacing: 6) {
          ProgressView().controlSize(.small)
          Text("Comparing what runs…").contentFont(.callout)
        }
        .foregroundStyle(.secondary)
      }
      Text(summaryText(diff)).contentFont(.callout).foregroundStyle(.secondary)
      DiffView(lines: diff.lines)
      if answer.diffCut == true {
        Text("Magos shows only the first part of the diff.")
          .contentFont(.callout).foregroundStyle(.secondary)
      }
      if answer.filesCut == true {
        Text("Magos lists only the first part of the files: a changed file past them may run.")
          .contentFont(.callout).foregroundStyle(.secondary)
      }
    }
    .frame(maxWidth: .infinity, alignment: .leading)
  }
}
