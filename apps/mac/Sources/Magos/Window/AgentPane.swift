import MagosProtocol
import SwiftUI

/// The centre of an agent's chat: its character at 112, which follows the
/// pointer, and one state line under it; in a workspace with no project, the
/// way to make one. At "Other", which has no agent, the tray glyph.
struct AgentPane: View {
  let pair: CharacterPair?
  /// Nil at "Other".
  let status: AgentStatus?
  /// Each change fires `nudge` once.
  var nudge = 0
  /// Opens the sheet of a new project; nil hides its sentence and button.
  var newProject: (() -> Void)? = nil
  @State private var hovering = false
  @State private var poke = 0

  var body: some View {
    VStack(spacing: 8) {
      if let status {
        AgentCharacter(
          state: status.state, pair: pair, size: 112, hovered: hovering, poke: poke, nudge: nudge
        )
        .contentShape(Rectangle())
        .onHover { hovering = $0 }
        .onTapGesture { poke += 1 }
        Text(status.line.isEmpty ? status.caption : "\(status.caption) · \(status.line)")
          .contentFont()
          .foregroundStyle(.contentSecondary)
          .lineLimit(2)
        if let newProject {
          Text(
            "Make a project with “+” when a direction needs its own repositories, agents and memory."
          )
          .contentFont()
          .foregroundStyle(.contentSecondary)
          .padding(.top, 8)
          Button("New project", action: newProject)
        }
      } else {
        Image(systemName: "tray")
          .font(.system(size: 64))
          .foregroundStyle(.tertiary)
        Text("Tasks of no workspace").contentFont().foregroundStyle(.contentSecondary)
      }
    }
    .multilineTextAlignment(.center)
    .frame(maxWidth: 440)
    .frame(maxWidth: .infinity, maxHeight: .infinity)
  }
}
