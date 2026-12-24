import MagosProtocol
import SwiftUI

/// The sheet "Add to Work": a git link, a folder and a version, read by a
/// Servo; then what is inside, before "Add to Work". When the place has an
/// item of the same source and folder, the read compares with it, and the
/// sheet of an update takes the place of the contents: no other version
/// comes in before its diff.
struct AddSheet: View {
  let workspaces: WorkspaceStore
  let sessions: SessionStore
  /// The owner of the page that opened the sheet: a switch while it is open
  /// does not move the item.
  let owner: GrantOwner
  @Environment(LibraryChecks.self) private var checks
  @State private var link = ""
  @State private var folder = ""
  @State private var ref = ""
  @State private var reading = false
  /// The read takes more than 5 s: the first read of a link clones its
  /// repository, and gets the files of the link.
  @State private var slow = false
  @State private var failure: String?
  @State private var read: Read?

  /// An answer of a read, with what the person asked for.
  struct Read {
    let answer: Inspected
    let source: String
    let path: String?
    /// The item of the place of the same source and folder.
    let old: Extension?
    /// The person named the ref.
    let named: Bool
  }

  private var source: String { linkSource(link) }
  private var named: String? {
    let ref = ref.trimmingCharacters(in: .whitespacesAndNewlines)
    return ref.isEmpty ? nil : ref
  }

  var body: some View {
    if let read, let old = read.old {
      UpdateView(
        workspaces: workspaces, item: old, answer: read.answer, owner: owner, named: read.named)
    } else if let read {
      AddContents(workspaces: workspaces, owner: owner, read: read) { self.read = nil }
    } else {
      linkStep
    }
  }

  private var linkStep: some View {
    VStack(alignment: .leading, spacing: 14) {
      Text("Add to \(workspaces.name(of: owner))").sheetTitle()
      VStack(alignment: .leading, spacing: 6) {
        Text("Git link of a skill or a plugin").font(.caption).foregroundStyle(.secondary)
        field("https://host/owner/repo.git, or git@host:owner/repo.git", text: $link)
        if let failure {
          Text(failure).font(.caption).foregroundStyle(.red)
        }
      }
      HStack(alignment: .top, spacing: 12) {
        VStack(alignment: .leading, spacing: 6) {
          Text("Folder in the repository").font(.caption).foregroundStyle(.secondary)
          field("Empty for the root", text: $folder)
        }
        VStack(alignment: .leading, spacing: 6) {
          Text("Branch, tag or commit").font(.caption).foregroundStyle(.secondary)
          field("The last release", text: $ref)
        }
      }
      Text(
        "With no version, Magos takes the last release, or the last commit of the default branch. You see what is inside before anything is added."
      )
      .font(.caption).foregroundStyle(.secondary)
      .fixedSize(horizontal: false, vertical: true)
      HStack(spacing: 8) {
        HStack(spacing: 6) {
          ProgressView().controlSize(.small)
          Text(
            slow ? "The first read of a link takes longer…" : "Reading the link on your Mac…"
          )
          .font(.caption).foregroundStyle(.secondary).lineLimit(1)
        }
        .opacity(reading ? 1 : 0)
        .accessibilityHidden(!reading)
        Spacer()
        Button("Cancel") { workspaces.sheet = nil }.keyboardShortcut(.cancelAction)
        Button("Read", action: start)
          .keyboardShortcut(.defaultAction)
          .disabled(source.isEmpty || reading)
      }
    }
    .padding(20)
    .frame(width: 460)
    .presentationCornerRadius(18)
    .task(id: reading) {
      slow = false
      guard reading else { return }
      try? await Task.sleep(for: .seconds(5))
      slow = reading && !Task.isCancelled
    }
  }

  private func field(_ prompt: String, text: Binding<String>) -> some View {
    SheetField(prompt, text: text)
      .onSubmit(start)
      .disabled(reading)
  }

  /// Reads the link, from the commit of the item of the same source and
  /// folder when the place has one. With no Servo online, it sends nothing.
  private func start() {
    guard !source.isEmpty, !reading else { return }
    guard !sessions.online.isEmpty else {
      failure = "No Servo is connected."
      return
    }
    let path = folderPath(folder)
    let named = named
    let old = updated(by: source, path: path, in: workspaces.extensions(of: owner))
    // The link of the item, so that the read takes its copy, and the add
    // takes its place.
    let source = old?.source ?? source
    failure = nil
    reading = true
    Task {
      let answer = await checks.read(source: source, path: path, ref: named, from: old?.commit)
      reading = false
      if let error = answer.error {
        failure = error
      } else {
        read = Read(answer: answer, source: source, path: path, old: old, named: named != nil)
      }
    }
  }
}

/// The second step: "Add superpowers to Work?", on a project's page the
/// line of the workspace's item that the new one takes the place of, the
/// block of the contents, and "‹ Change the Link", Cancel and "Add to
/// Work". It closes the sheet when the store holds the item.
private struct AddContents: View {
  let workspaces: WorkspaceStore
  let owner: GrantOwner
  let read: AddSheet.Read
  let back: () -> Void
  @State private var adding: UUID?

  private var place: String { workspaces.name(of: owner) }
  private var refusal: String? { adding.flatMap { workspaces.refusals[$0] } }
  private var waiting: Bool { adding != nil && refusal == nil }

  /// The line of the workspace's twin, on a project's page.
  private var twinNote: AttributedString? {
    guard case .project(let id) = owner,
      let parent = workspaces.workspaces.first(where: { $0.projects.contains { $0.id == id } }),
      let twin = twin(
        source: read.source, path: read.path, kind: read.answer.kind, name: read.answer.name,
        in: parent.extensions ?? [])
    else { return nil }
    return twinLine(
      twin, workspace: parent.name, project: place,
      pages: versionPages(of: twin.source, in: workspaces.connectors))
  }

  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      VStack(alignment: .leading, spacing: 2) {
        Text("Add \(read.answer.name ?? "") to \(place)?").sheetTitle()
        if let twinNote {
          Text(twinNote).font(.callout).foregroundStyle(.secondary)
        }
      }
      .padding([.horizontal, .top], 20)
      .padding(.bottom, 12)
      ScrollView {
        ContentsBlock(
          answer: read.answer, source: read.source, folder: read.path,
          connectors: workspaces.connectors)
      }
      .contentMargins(.horizontal, 20, for: .scrollContent)
      .contentMargins(.bottom, 16, for: .scrollContent)
      Divider()
      VStack(alignment: .leading, spacing: 8) {
        if let refusal {
          Text(refusal).font(.callout).foregroundStyle(.red)
        }
        HStack(spacing: 8) {
          Button("‹ Change the Link", action: back).buttonStyle(.link).disabled(waiting)
          Spacer()
          ProgressView().controlSize(.small).opacity(waiting ? 1 : 0)
            .accessibilityHidden(!waiting)
          Button("Cancel") { workspaces.sheet = nil }.keyboardShortcut(.cancelAction)
          Button("Add to \(place)") {
            adding = workspaces.addExtension(
              to: owner, source: read.source, path: read.path, answer: read.answer)
          }
          .keyboardShortcut(.defaultAction)
          .disabled(waiting)
        }
      }
      .padding(.horizontal, 20)
      .padding(.vertical, 14)
    }
    .frame(width: 620)
    .frame(minHeight: 300, idealHeight: 640)
    .presentationCornerRadius(18)
    .onChange(of: workspaces.waiting) {
      if let adding, !workspaces.waiting.contains(adding), refusal == nil {
        workspaces.sheet = nil
      }
    }
  }
}
