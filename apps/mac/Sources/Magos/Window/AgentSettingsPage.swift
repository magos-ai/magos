import MagosProtocol
import SwiftUI

/// The settings page of a main agent: the connections and the skills and
/// plugins of its workspace, or of its project and, read only, of the
/// project's workspace. Each appear looks for new versions of its own
/// skills and plugins.
struct AgentSettingsPage: View {
  let workspace: Workspace
  /// Nil for the main agent of the workspace.
  let project: Project?
  let workspaces: WorkspaceStore
  /// A Servo is connected: the checks of new versions need one.
  let online: Bool
  let openWorkspacePage: () -> Void
  @Environment(LibraryChecks.self) private var checks

  private var owner: GrantOwner {
    project.map { .project($0.id) } ?? .workspace(workspace.id)
  }
  private var name: String { project?.name ?? workspace.name }

  var body: some View {
    Form {
      Section {
        ForEach(workspaces.grants(of: owner), id: \.id) { grant in
          GrantRow(grant: grant, owner: owner, ownerName: name, workspaces: workspaces)
        }
        if workspaces.grants(of: owner).isEmpty {
          if project == nil {
            Empty(
              title: "Nothing is connected to \(name) yet.",
              text: "Each agent of \(name) can work in what you connect here.")
          } else {
            Empty(
              title: "Nothing is connected to \(name) itself.",
              text: "\(name) still gets what \(workspace.name) has, below.")
          }
        }
      } header: {
        VStack(alignment: .leading, spacing: 18) {
          head
          Text(project == nil ? "Connected" : "Connected to \(name)").contentFont(weight: .semibold)
        }
      } footer: {
        HStack {
          Text(
            project == nil
              ? "Each project of \(workspace.name) gets these."
              : "The agents of \(name) use these first."
          )
          .contentFont(.caption1).foregroundStyle(.secondary)
          Spacer()
          // An older core names no connector: nothing to connect with.
          if !workspaces.connectors.isEmpty {
            Button("Connect…") { workspaces.sheet = .connect(owner) }
          }
        }
      }
      if project != nil {
        Section {
          ForEach(workspace.grants, id: \.id) { grant in
            GrantRow(grant: grant, owner: nil, ownerName: workspace.name, workspaces: workspaces)
          }
          if workspace.grants.isEmpty {
            Empty(title: "\(workspace.name) has nothing connected.", text: nil)
          }
        } header: {
          Text("From \(workspace.name)").contentFont(weight: .semibold)
        } footer: {
          HStack {
            Text("Each project of \(workspace.name) gets these.")
              .contentFont(.caption1).foregroundStyle(.secondary)
            Spacer()
            Button("Change in \(workspace.name) ›", action: openWorkspacePage)
              .buttonStyle(.link)
          }
        }
      }
      LibrarySections(
        workspace: workspace, project: project, workspaces: workspaces, online: online,
        openWorkspacePage: openWorkspacePage)
    }
    .formStyle(.grouped)
    .task { await workspaces.loadResources() }
    // Again when a Servo comes online, or the page shows another owner.
    .task(id: Check(owner: owner, online: online)) {
      if online {
        checks.check(workspaces.extensions(of: owner))
      }
    }
  }

  /// What starts the checks of the page again.
  private struct Check: Hashable {
    let owner: GrantOwner
    let online: Bool
  }

  private var head: some View {
    let agent = project?.allAgents.first ?? workspace.mainAgent
    return HStack(spacing: 12) {
      AgentFace(
        name: agent.name, pair: workspace.pair(of: agent.id), state: .idle, size: 44,
        flameOnly: project == nil)
      VStack(alignment: .leading, spacing: 2) {
        Text(name).contentFont(.title2, weight: .semibold).foregroundStyle(.primary)
        Text(
          project == nil
            ? "The main agent of the workspace \(workspace.name)"
            : "The main agent of the project \(name), in \(workspace.name)"
        )
        .contentFont(.caption1).foregroundStyle(.secondary)
      }
    }
  }
}

/// A grant: the connector's icon, the resource, the connector and the kind,
/// the hint, and a ⋯ menu, also its context menu: Open in <connector>, and
/// Edit… and Disconnect… for a grant of the page's own owner. Disconnect
/// asks first.
private struct GrantRow: View {
  let grant: Grant
  /// Nil for a grant of the workspace on a project's page: read only.
  let owner: GrantOwner?
  let ownerName: String
  let workspaces: WorkspaceStore
  @State private var confirming = false
  @Environment(\.openURL) private var openURL

  var body: some View {
    let connector = workspaces.connectors.first { $0.id == grant.connector }
    let kind = connector.flatMap {
      workspaces.resources[$0.id]?.kind(of: grant.resource, in: $0)
    }
    let removing = workspaces.removing.contains(grant.id)
    let page = connector?.page(of: grant.resource)
    VStack(alignment: .leading, spacing: 4) {
      HStack(spacing: 10) {
        Image(systemName: "chevron.left.chevron.right")
          .frame(width: 28, height: 28)
          .background(.background, in: RoundedRectangle(cornerRadius: 7, style: .continuous))
          .overlay {
            RoundedRectangle(cornerRadius: 7, style: .continuous).strokeBorder(.quaternary)
          }
          .accessibilityHidden(true)
        VStack(alignment: .leading, spacing: 1) {
          Text(grant.resource).contentFont(weight: .semibold).lineLimit(1).truncationMode(.middle)
          Text(
            [connector?.title ?? grant.connector, kind].compactMap(\.self).joined(separator: " · ")
          )
          .contentFont(.caption1).foregroundStyle(.secondary).lineLimit(1)
          if !grant.hint.isEmpty {
            Text(grant.hint).contentFont(.caption1).foregroundStyle(.secondary).lineLimit(1)
          }
        }
        Spacer()
        // The spinner takes the place of the menu, so the row keeps its width.
        Group {
          if removing {
            ProgressView().controlSize(.small)
          } else if page != nil || owner != nil {
            Menu {
              actions(connector, page)
            } label: {
              Image(systemName: "ellipsis").frame(width: 28, height: 28).contentShape(.rect)
            }
            .menuStyle(.button)
            .buttonStyle(.plain)
            .menuIndicator(.hidden)
            .fixedSize()
            .accessibilityLabel("Actions of \(grant.resource)")
          }
        }
        .frame(width: 28)
      }
      if owner != nil, let refusal = workspaces.refusals[grant.id] {
        Text(refusal).contentFont(.caption1).foregroundStyle(.red)
      }
    }
    .padding(.vertical, 4)
    // The empty middle of the row takes a right-click too.
    .contentShape(.rect)
    .contextMenu {
      if !removing {
        actions(connector, page)
      }
    }
    .confirmationDialog(
      "Disconnect \(grant.resource) from \(ownerName)?", isPresented: $confirming
    ) {
      if let owner {
        Button("Disconnect", role: .destructive) {
          workspaces.removeGrant(grant.id, from: owner)
        }
      }
    } message: {
      Text("The agents of \(ownerName) lose the access that it gives.")
    }
  }

  /// The commands of the ⋯ menu and of the context menu.
  @ViewBuilder private func actions(_ connector: Connector?, _ page: URL?) -> some View {
    if let connector, let page {
      Button("Open in \(connector.title)") { openURL(page) }
    }
    if let owner {
      // An older core names no connector, and has no changeGrant.
      if !workspaces.connectors.isEmpty {
        Button("Edit…") { workspaces.sheet = .edit(owner, grant.id) }
        Divider()
      }
      Button("Disconnect…", role: .destructive) { confirming = true }
    }
  }
}

/// The text of a group with no entry.
struct Empty: View {
  let title: String
  let text: String?

  var body: some View {
    VStack(spacing: 4) {
      Text(title).contentFont(weight: .semibold)
      if let text {
        Text(text).contentFont(.caption1).foregroundStyle(.secondary)
      }
    }
    .multilineTextAlignment(.center)
    .frame(maxWidth: .infinity)
    .padding(.vertical, 14)
  }
}
