import MagosProtocol
import SwiftUI

/// The sections of the skills and plugins on the page of a main agent: of
/// the workspace, or of the project and, read only, of its workspace. The
/// rows of the page's own owner offer the updates of the last checks.
struct LibrarySections: View {
  let workspace: Workspace
  /// Nil for the main agent of the workspace.
  let project: Project?
  let workspaces: WorkspaceStore
  /// A Servo is connected: the checks and the updates need one.
  let online: Bool
  let openWorkspacePage: () -> Void
  @Environment(LibraryChecks.self) private var checks

  private var owner: GrantOwner {
    project.map { .project($0.id) } ?? .workspace(workspace.id)
  }
  private var name: String { project?.name ?? workspace.name }

  var body: some View {
    let own = workspaces.extensions(of: owner)
    Section {
      ForEach(own, id: \.id) { item in
        row(item, owner: owner, own: true)
      }
      if own.isEmpty {
        if project == nil {
          Empty(
            title: "No skill or plugin in \(name) yet.",
            text: "Add one from a git link. You see what is inside before it reaches a session.")
        } else {
          Empty(
            title: "No skill or plugin of \(name) itself.",
            text: "\(name) still gets what \(workspace.name) has, below.")
        }
      }
    } header: {
      Text(project == nil ? "Skills and plugins" : "Skills and plugins of \(name)")
        .contentFont(weight: .semibold)
    } footer: {
      VStack(alignment: .leading, spacing: 6) {
        HStack {
          Text(
            project == nil
              ? "Each session in \(name) gets these, and nothing that is installed on this Mac."
              : "A session in \(name) gets these, and what \(workspace.name) has."
          )
          .contentFont(.caption1).foregroundStyle(.secondary)
          Spacer()
          Button("Add…") { workspaces.sheet = .add(owner) }
        }
        ForEach(checkLines(own, failures: checks.failures, online: online), id: \.self) {
          Text($0).contentFont(.caption1).foregroundStyle(.secondary)
        }
      }
    }
    if let project {
      let items = workspaces.extensions(of: .workspace(workspace.id))
      Section {
        ForEach(items, id: \.id) { item in
          let mine = twin(
            source: item.source, path: item.path, kind: item.kind, name: item.name, in: own)
          row(
            item, owner: .workspace(workspace.id), own: false,
            note: mine.map { _ in "\(project.name) has its own \(item.name), above" })
        }
        if items.isEmpty {
          Empty(title: "\(workspace.name) has no skill or plugin.", text: nil)
        }
      } header: {
        Text("Skills and plugins from \(workspace.name)").contentFont(weight: .semibold)
      } footer: {
        HStack {
          Text("Each session in \(workspace.name) gets these.")
            .contentFont(.caption1).foregroundStyle(.secondary)
          Spacer()
          Button("Change in \(workspace.name) ›", action: openWorkspacePage)
            .buttonStyle(.link)
        }
      }
    }
  }

  /// A row, with the offer of the last check of an item of the page's own
  /// owner while a Servo is online.
  private func row(_ item: Extension, owner: GrantOwner, own: Bool, note: String? = nil)
    -> some View
  {
    let answer = own ? checks.answers[item.id] : nil
    return ItemRow(
      item: item, owner: owner, ownerName: workspaces.name(of: owner), own: own, note: note,
      checked: answer?.ref, checking: own && checks.checking.contains(item.id),
      update: answer.flatMap { online && offersUpdate(item, $0) ? updateLabel($0) : nil },
      workspaces: workspaces)
  }
}

/// A skill or a plugin: its icon, its name, its kind and version with the
/// links of the tag and the commit, its source, and a ⋯ pull-down, also its
/// context menu: Show Contents…, the update, Open the Link, and Remove…
/// for an item of the page's own owner. Remove asks first.
private struct ItemRow: View {
  let item: Extension
  /// The workspace or the project that has the item.
  let owner: GrantOwner
  let ownerName: String
  /// The item is of the page's own owner: it can be updated and removed.
  let own: Bool
  /// "Shop has its own craft, above", for an item that a project's own one
  /// takes the place of.
  let note: String?
  /// The ref of the answer of the last check, for ", no release".
  let checked: String?
  let checking: Bool
  /// "Update to v2.15.0…", when the last check offers one.
  let update: String?
  let workspaces: WorkspaceStore
  @State private var confirming = false
  @Environment(\.openURL) private var openURL

  var body: some View {
    let removing = workspaces.removing.contains(item.id)
    let source = GitSource(item.source)
    VStack(alignment: .leading, spacing: 4) {
      HStack(spacing: 10) {
        Image(systemName: item.kind == "skill" ? "doc.text" : "puzzlepiece.extension")
          .frame(width: 28, height: 28)
          .background(.background, in: RoundedRectangle(cornerRadius: 7, style: .continuous))
          .overlay {
            RoundedRectangle(cornerRadius: 7, style: .continuous).strokeBorder(.quaternary)
          }
          .accessibilityHidden(true)
        VStack(alignment: .leading, spacing: 1) {
          Text(item.name).contentFont(weight: .semibold).lineLimit(1)
          Text(
            versionText(
              kind: item.kind, ref: item.ref, commit: item.commit, checked: checked,
              pages: versionPages(of: item.source, in: workspaces.connectors))
          )
          .contentFont(.caption1).foregroundStyle(.secondary).lineLimit(1)
          Text(
            [source?.line(folder: item.path) ?? item.source, note].compactMap(\.self)
              .joined(separator: " · ")
          )
          .contentFont(.caption1).foregroundStyle(.secondary).lineLimit(1).truncationMode(.middle)
        }
        Spacer()
        if own {
          // A reserved slot: the row keeps its width when the check ends.
          ProgressView().controlSize(.small).opacity(checking ? 1 : 0)
            .accessibilityHidden(!checking)
        }
        if let update, !removing {
          Button(update) { workspaces.sheet = .update(owner, item.id) }
        }
        // The spinner takes the place of the menu, so the row keeps its width.
        Group {
          if removing {
            ProgressView().controlSize(.small)
          } else {
            Menu {
              actions(source)
            } label: {
              Image(systemName: "ellipsis").frame(width: 28, height: 28).contentShape(.rect)
            }
            .menuStyle(.button)
            .buttonStyle(.plain)
            .menuIndicator(.hidden)
            .fixedSize()
            .accessibilityLabel("Actions of \(item.name)")
          }
        }
        .frame(width: 28)
      }
      if own, let refusal = workspaces.refusals[item.id] {
        Text(refusal).contentFont(.caption1).foregroundStyle(.red)
      }
    }
    .padding(.vertical, 4)
    // The empty middle of the row takes a right-click too.
    .contentShape(.rect)
    .contextMenu {
      if !removing {
        actions(source)
      }
    }
    .confirmationDialog("Remove \(item.name) from \(ownerName)?", isPresented: $confirming) {
      Button("Remove", role: .destructive) { workspaces.removeExtension(item.id, from: owner) }
    } message: {
      Text(
        "The next sessions in \(ownerName) no longer get it. A session that runs now keeps it until it ends."
      )
    }
  }

  /// The commands of the ⋯ menu and of the context menu.
  @ViewBuilder private func actions(_ source: GitSource?) -> some View {
    Button("Show Contents…") { workspaces.sheet = .contents(owner, item.id) }
    if let update {
      Button(update) { workspaces.sheet = .update(owner, item.id) }
    }
    // The page of the repository: from the host and the path, so no name or
    // password of the link goes to the browser.
    if let source, source.isWeb, let page = URL(string: "https://\(source.host)/\(source.path)") {
      Button("Open the Link") { openURL(page) }
    }
    if own {
      Divider()
      Button("Remove…", role: .destructive) { confirming = true }
    }
  }
}
