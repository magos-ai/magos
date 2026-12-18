import MagosProtocol
import SwiftUI

/// The sheet "Connect to <name>": the connector, the resource with the
/// suggestions of the connector's list, and a hint for the agents. It closes
/// itself when its owner in the list holds its grant.
struct ConnectSheet: View {
  let workspaces: WorkspaceStore
  /// The owner of the page that opened the sheet: a switch while it is open
  /// does not move the grant.
  let owner: GrantOwner
  @State private var connectorID: String?
  @State private var resource = ""
  @State private var hint = ""
  @State private var adding: UUID?

  private var connector: Connector? {
    workspaces.connectors.first { $0.id == connectorID } ?? workspaces.connectors.first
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
  private var refusal: String? { adding.flatMap { workspaces.refusals[$0] } }
  private var waiting: Bool { adding != nil && refusal == nil }

  var body: some View {
    VStack(alignment: .leading, spacing: 14) {
      Text("Connect to \(name)")
        .font(.system(size: 15, weight: .semibold))
        .lineLimit(1)
      VStack(alignment: .leading, spacing: 6) {
        Text("Connector").font(.caption).foregroundStyle(.secondary)
        if workspaces.connectors.count > 1 {
          Picker("Connector", selection: $connectorID) {
            ForEach(workspaces.connectors, id: \.id) { Text($0.title).tag(Optional($0.id)) }
          }
          .labelsHidden()
          .disabled(waiting)
        } else if let connector {
          Label(connector.title, systemImage: "chevron.left.chevron.right")
            .fontWeight(.semibold)
        }
      }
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
      VStack(alignment: .leading, spacing: 6) {
        Text("Hint for the agents").font(.caption).foregroundStyle(.secondary)
        field("What it is, in a few words (optional)", text: $hint)
      }
      HStack {
        Spacer()
        ProgressView().controlSize(.small).opacity(waiting ? 1 : 0)
          .accessibilityHidden(!waiting)
        Button("Cancel") { workspaces.sheet = nil }
          .keyboardShortcut(.cancelAction)
        Button("Connect", action: connect)
          .keyboardShortcut(.defaultAction)
          .disabled(trimmed.isEmpty || connector == nil || waiting)
      }
    }
    .padding(20)
    .frame(width: 440)
    .presentationCornerRadius(18)
    .onChange(of: workspaces.workspaces) {
      if let adding, workspaces.grants(of: owner).contains(where: { $0.id == adding }) {
        workspaces.sheet = nil
      }
    }
  }

  private func field(_ prompt: String, text: Binding<String>) -> some View {
    TextField(prompt, text: text)
      .textFieldStyle(.plain)
      .padding(.horizontal, 8)
      .frame(height: 30)
      .background(.quaternary, in: RoundedRectangle(cornerRadius: 7, style: .continuous))
      .onSubmit(connect)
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

  private func connect() {
    guard let connector, !trimmed.isEmpty, !waiting else { return }
    adding = workspaces.addGrant(
      to: owner, connector: connector.id, resource: resource, hint: hint)
  }
}
