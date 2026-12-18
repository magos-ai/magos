import MagosProtocol
import SwiftUI

/// The sheet "Connect to <name>": the connector, the resource with the
/// suggestions of the connector's list, and a hint for the agents. It closes
/// itself when its owner in the list holds its grant. With a grant to edit,
/// the sheet "Edit <resource>" changes only the hint, and closes when the
/// grant holds the new hint.
struct ConnectSheet: View {
  let workspaces: WorkspaceStore
  /// The owner of the page that opened the sheet: a switch while it is open
  /// does not move the grant.
  let owner: GrantOwner
  let editing: Grant?
  @State private var connectorID: String?
  @State private var resource = ""
  @State private var hint: String
  @State private var adding: UUID?

  init(workspaces: WorkspaceStore, owner: GrantOwner, editing: Grant? = nil) {
    self.workspaces = workspaces
    self.owner = owner
    self.editing = editing
    _hint = State(initialValue: editing?.hint ?? "")
  }

  private var connector: Connector? {
    let id = editing?.connector ?? connectorID
    return workspaces.connectors.first { $0.id == id }
      ?? (editing == nil ? workspaces.connectors.first : nil)
  }
  private var name: String {
    switch owner {
    case .workspace(let id):
      return workspaces.workspaces.first { $0.id == id }?.name ?? ""
    case .project(let id):
      return workspaces.workspaces.lazy.flatMap(\.projects).first { $0.id == id }?.name ?? ""
    }
  }
  private var list: ResourceList? { connector.flatMap { workspaces.resources[$0.id] } }
  private var trimmed: String { resource.trimmingCharacters(in: .whitespacesAndNewlines) }
  private var trimmedHint: String { hint.trimmingCharacters(in: .whitespacesAndNewlines) }
  private var refusal: String? { adding.flatMap { workspaces.refusals[$0] } }
  private var waiting: Bool { adding != nil && refusal == nil }
  private var ready: Bool {
    if let editing {
      return trimmedHint != editing.hint && !waiting
    }
    return !trimmed.isEmpty && connector != nil && !waiting
  }

  var body: some View {
    VStack(alignment: .leading, spacing: 14) {
      Text(editing.map { "Edit \($0.resource)" } ?? "Connect to \(name)")
        .font(.system(size: 15, weight: .semibold))
        .lineLimit(1)
      VStack(alignment: .leading, spacing: 6) {
        Text("Connector").font(.caption).foregroundStyle(.secondary)
        if editing == nil, workspaces.connectors.count > 1 {
          Picker("Connector", selection: $connectorID) {
            ForEach(workspaces.connectors, id: \.id) { Text($0.title).tag(Optional($0.id)) }
          }
          .labelsHidden()
          .disabled(waiting)
        } else {
          Label(
            connector?.title ?? editing?.connector ?? "", systemImage: "chevron.left.chevron.right"
          )
          .fontWeight(.semibold)
        }
      }
      if editing == nil {
        resourceField
      }
      VStack(alignment: .leading, spacing: 6) {
        Text("Hint for the agents").font(.caption).foregroundStyle(.secondary)
        field("What it is, in a few words (optional)", text: $hint)
        if editing != nil, let refusal {
          Text(refusal).font(.caption).foregroundStyle(.red)
        }
      }
      HStack {
        Spacer()
        ProgressView().controlSize(.small).opacity(waiting ? 1 : 0)
          .accessibilityHidden(!waiting)
        Button("Cancel") { workspaces.sheet = nil }
          .keyboardShortcut(.cancelAction)
        Button(editing == nil ? "Connect" : "Save", action: submit)
          .keyboardShortcut(.defaultAction)
          .disabled(!ready)
      }
    }
    .padding(20)
    .frame(width: 440)
    .presentationCornerRadius(18)
    .onChange(of: workspaces.workspaces) {
      guard let adding else { return }
      let grants = workspaces.grants(of: owner)
      let done =
        editing.map { edited in
          !workspaces.waiting.contains(adding)
            && grants.contains { $0.id == edited.id && $0.hint == trimmedHint }
        } ?? grants.contains { $0.id == adding }
      if done {
        workspaces.sheet = nil
      }
    }
  }

  /// The field of the resource, with its suggestions, their state, the
  /// refusal and the help of the connector.
  private var resourceField: some View {
    VStack(alignment: .leading, spacing: 6) {
      Text(connector?.resource ?? "Resource").font(.caption).foregroundStyle(.secondary)
      field(connector?.example ?? "", text: $resource)
        .textInputSuggestions { suggestions }
      if list?.loading == true {
        HStack(spacing: 6) {
          ProgressView().controlSize(.mini)
          Text("Loading suggestions…")
        }
        .font(.caption).foregroundStyle(.secondary)
      } else if let failure = list?.failure {
        Text("No suggestions: \(failure)").font(.caption).foregroundStyle(.secondary)
      }
      if let refusal {
        Text(refusal).font(.caption).foregroundStyle(.red)
      }
      if let help = connector?.help {
        Text(help).font(.caption).foregroundStyle(.secondary)
      }
    }
  }

  private func field(_ prompt: String, text: Binding<String>) -> some View {
    TextField(prompt, text: text)
      .textFieldStyle(.plain)
      .padding(.horizontal, 8)
      .frame(height: 30)
      .background(.quaternary, in: RoundedRectangle(cornerRadius: 7, style: .continuous))
      .onSubmit(submit)
      .disabled(waiting)
  }

  /// A section of the parents, headed by the connector's `many`, then one of
  /// the paths, headed by its `one`.
  @ViewBuilder private var suggestions: some View {
    if let connector, let list {
      let found = list.suggestions(for: resource)
      section(connector.many, found.many)
      section(connector.one, found.one)
    }
  }

  @ViewBuilder private func section(_ header: String?, _ paths: [String]) -> some View {
    if !paths.isEmpty {
      let rows = ForEach(paths, id: \.self) { Text($0).textInputCompletion($0) }
      if let header {
        Section(header.prefix(1).uppercased() + header.dropFirst()) { rows }
      } else {
        Section { rows }
      }
    }
  }

  private func submit() {
    guard ready else { return }
    if let editing {
      adding = workspaces.changeGrant(editing.id, of: owner, hint: hint)
    } else if let connector {
      adding = workspaces.addGrant(
        to: owner, connector: connector.id, resource: resource, hint: hint)
    }
  }
}
