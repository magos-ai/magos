import MagosProtocol
import SwiftUI

/// The sheet "New project": the face of the project's main agent, the name,
/// and the colour and the shape of that agent. It closes itself when its
/// workspace in the list holds its project.
struct NewProjectSheet: View {
  let workspaces: WorkspaceStore
  /// The workspace of the entry that opened the sheet: a switch while it is
  /// open does not move the project.
  let workspace: UUID
  @State private var name = ""
  /// Nil with no theme: then the rows do not show, and the add sends no
  /// look.
  @State private var look: PairKeys?
  @State private var adding: UUID?
  @AppStorage(AgentIcons.key) private var icons = AgentIcons.characters
  @Environment(\.colorScheme) private var scheme

  private let manifest = CharacterTheme.manifest
  private var place: Workspace? { workspaces.workspaces.first { $0.id == workspace } }
  private var trimmed: String { name.trimmingCharacters(in: .whitespacesAndNewlines) }
  private var refusal: String? { adding.flatMap { workspaces.refusals[$0] } }
  private var waiting: Bool { adding != nil && refusal == nil }
  private var pair: CharacterPair? { look.flatMap { manifest?.pair($0) } }

  var body: some View {
    VStack(alignment: .leading, spacing: 14) {
      HStack(spacing: 10) {
        plate
          .frame(width: 40, height: 40)
          .overlay { AgentFace(name: trimmed, pair: pair, state: .idle, size: 32) }
        Text("New project in \(place?.name ?? "")")
          .font(.system(size: 15, weight: .semibold))
          .lineLimit(1)
      }
      VStack(alignment: .leading, spacing: 6) {
        Text("Name").font(.caption).foregroundStyle(.secondary)
        TextField("For example, Shop", text: $name)
          .textFieldStyle(.plain)
          .padding(.horizontal, 8)
          .frame(height: 30)
          .background(.quaternary, in: RoundedRectangle(cornerRadius: 7, style: .continuous))
          .onSubmit(create)
          .disabled(waiting)
        if let refusal {
          Text(refusal).font(.caption).foregroundStyle(.red)
        }
      }
      if let manifest, let look {
        colours(manifest, look)
        shapes(manifest, look)
      }
      Text("The project starts with its main agent, named as the project.")
        .font(.callout)
        .foregroundStyle(.secondary)
        .fixedSize(horizontal: false, vertical: true)
      HStack {
        Spacer()
        ProgressView().controlSize(.small).opacity(waiting ? 1 : 0)
          .accessibilityHidden(!waiting)
        Button("Cancel") {
          if let adding {
            workspaces.cancelSelect(adding)
          }
          workspaces.sheet = nil
        }
        .keyboardShortcut(.cancelAction)
        Button("Create", action: create)
          .keyboardShortcut(.defaultAction)
          .disabled(trimmed.isEmpty || waiting)
      }
    }
    .padding(20)
    .frame(width: 440)
    .presentationCornerRadius(18)
    .onAppear {
      if look == nil, let manifest {
        look = place?.freeKeys(manifest)
      }
    }
    .onChange(of: workspaces.workspaces) {
      if let adding, place?.projects.contains(where: { $0.id == adding }) == true {
        workspaces.sheet = nil
      }
    }
  }

  /// As a project's tile on the rail: the quaternary fill, or in initials
  /// mode the agent's colour, at 16% in light mode and 30% in dark.
  private var plate: some View {
    let colour = WorkspaceLook.rgb(argb(pair?.color ?? "#8E8E93"))
    return RoundedRectangle(cornerRadius: 10, style: .continuous).fill(
      icons == .initials
        ? AnyShapeStyle(colour.opacity(scheme == .dark ? 0.3 : 0.16))
        : AnyShapeStyle(.quaternary))
  }

  private func colours(_ manifest: ThemeManifest, _ look: PairKeys) -> some View {
    VStack(alignment: .leading, spacing: 6) {
      Text("Colour").font(.caption).foregroundStyle(.secondary)
      HStack(spacing: 9) {
        ForEach(manifest.palette, id: \.key) { colour in
          let picked = look.color == colour.key
          Button {
            self.look = PairKeys(detail: look.detail, color: colour.key)
          } label: {
            Circle().fill(WorkspaceLook.rgb(argb(colour.hex))).frame(width: 22, height: 22)
              .overlay {
                if picked {
                  Circle().strokeBorder(.primary, lineWidth: 2).padding(-4)
                }
              }
          }
          .buttonStyle(.plain)
          .accessibilityLabel(colour.key)
          .accessibilityAddTraits(picked ? .isSelected : [])
        }
      }
      .padding(4)
      .disabled(waiting)
    }
  }

  /// Each detail but the crown, as a flame in the picked colour.
  private func shapes(_ manifest: ThemeManifest, _ look: PairKeys) -> some View {
    VStack(alignment: .leading, spacing: 6) {
      Text("Shape").font(.caption).foregroundStyle(.secondary)
      HStack(spacing: 6) {
        ForEach(manifest.shapes, id: \.self) { shape in
          let picked = look.detail == shape
          Button {
            self.look = PairKeys(detail: shape, color: look.color)
          } label: {
            RoundedRectangle(cornerRadius: 9, style: .continuous)
              .fill(picked ? AnyShapeStyle(.primary) : AnyShapeStyle(.quaternary))
              .frame(width: 34, height: 34)
              .overlay {
                AgentFace(
                  name: "", pair: manifest.pair(PairKeys(detail: shape, color: look.color)),
                  state: .idle, size: 26, flameOnly: true)
              }
          }
          .buttonStyle(.plain)
          .accessibilityLabel(shape)
          .accessibilityAddTraits(picked ? .isSelected : [])
        }
      }
      .disabled(waiting)
    }
  }

  private func create() {
    guard !trimmed.isEmpty, !waiting else { return }
    adding = workspaces.addProject(name: trimmed, look: look, in: workspace)
  }
}
