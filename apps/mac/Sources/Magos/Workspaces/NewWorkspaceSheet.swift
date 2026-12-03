import SwiftUI

/// The sheet "New Workspace": a preview, the name, the colour and the glyph.
/// It closes itself when the list of workspaces holds its workspace.
struct NewWorkspaceSheet: View {
  @ObservedObject var workspaces: WorkspaceStore
  @State private var name = ""
  @State private var color = "red"
  @State private var glyph = "heart"
  @State private var adding: UUID?

  private var trimmed: String { name.trimmingCharacters(in: .whitespacesAndNewlines) }
  private var refusal: String? { adding.flatMap { workspaces.refusals[$0] } }
  private var waiting: Bool { adding != nil && refusal == nil }

  var body: some View {
    VStack(alignment: .leading, spacing: 14) {
      HStack(spacing: 10) {
        WorkspaceTileFace(name: trimmed, color: color, glyph: glyph)
        Text(trimmed.isEmpty ? "New Workspace" : trimmed)
          .font(.system(size: 15, weight: .semibold))
          .lineLimit(1)
      }
      VStack(alignment: .leading, spacing: 6) {
        Text("Name").font(.caption).foregroundStyle(.secondary)
        TextField("For example, Family and Home", text: $name)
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
      VStack(alignment: .leading, spacing: 6) {
        Text("Colour").font(.caption).foregroundStyle(.secondary)
        HStack(spacing: 9) {
          ForEach(WorkspaceLook.colors, id: \.self) { key in
            Button {
              color = key
            } label: {
              Circle().fill(WorkspaceLook.color(key)).frame(width: 22, height: 22)
                .overlay {
                  if color == key {
                    Circle().strokeBorder(.primary, lineWidth: 2).padding(-4)
                  }
                }
            }
            .buttonStyle(.plain)
            .accessibilityLabel(key)
            .accessibilityAddTraits(color == key ? .isSelected : [])
          }
        }
        .padding(4)
        .disabled(waiting)
      }
      VStack(alignment: .leading, spacing: 6) {
        Text("Glyph").font(.caption).foregroundStyle(.secondary)
        HStack(spacing: 6) {
          ForEach(WorkspaceLook.glyphs, id: \.self) { key in
            Button {
              glyph = key
            } label: {
              RoundedRectangle(cornerRadius: 9, style: .continuous)
                .fill(glyph == key ? AnyShapeStyle(.primary) : AnyShapeStyle(.quaternary))
                .frame(width: 34, height: 34)
                .overlay {
                  WorkspaceLook.glyph(key, name: "")
                    .foregroundStyle(
                      glyph == key
                        ? AnyShapeStyle(Color(nsColor: .windowBackgroundColor))
                        : AnyShapeStyle(.primary))
                }
            }
            .buttonStyle(.plain)
            .accessibilityLabel(key)
            .accessibilityAddTraits(glyph == key ? .isSelected : [])
          }
        }
        .disabled(waiting)
      }
      HStack {
        Spacer()
        ProgressView().controlSize(.small).opacity(waiting ? 1 : 0)
          .accessibilityHidden(!waiting)
        Button("Cancel") {
          if let adding {
            workspaces.cancelSelect(adding)
          }
          workspaces.composing = false
        }
        .keyboardShortcut(.cancelAction)
        // Always in its slot, so "Cancel" does not move.
        Button("Create", action: create)
          .keyboardShortcut(.defaultAction)
          .disabled(trimmed.isEmpty || waiting)
          .opacity(trimmed.isEmpty ? 0 : 1)
          .accessibilityHidden(trimmed.isEmpty)
      }
    }
    .padding(20)
    .frame(width: 440)
    .presentationCornerRadius(18)
    .onChange(of: workspaces.workspaces) {
      if let adding, workspaces.workspaces.contains(where: { $0.id == adding }) {
        workspaces.composing = false
      }
    }
  }

  private func create() {
    guard !trimmed.isEmpty, !waiting else { return }
    adding = workspaces.add(name: trimmed, color: color, glyph: glyph, select: true)
  }
}
