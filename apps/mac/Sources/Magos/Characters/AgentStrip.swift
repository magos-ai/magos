import SwiftUI

/// The toolbar row of a workspace: its name, then the row of flames. In M1
/// the row holds one flame, the agent of the workspace, always open.
/// The window draws the card of the flame (`AgentCard`) in its content: a
/// toolbar item that changes its size after it shows moves out of the row.
struct AgentStrip: View {
  let name: String
  let agent: WorkspaceAgent
  /// The frame of the flame in the window while its card shows.
  @Binding var card: CGRect?

  var body: some View {
    HStack(spacing: 10) {
      Text(name)
        .font(.system(size: 15, weight: .semibold))
        .lineLimit(1)
        .truncationMode(.tail)
        // A long name is cut, so the row keeps its place.
        .frame(maxWidth: 240, alignment: .leading)
      AgentButton(agent: agent, card: $card)
    }
    // macOS 27 puts 18 between the traffic lights and the first item; the
    // design has 10.
    .padding(.leading, -8)
  }
}

/// The button of an agent: its still flame, and the dot of the open agent
/// under it. Under the pointer the flame grows, and its card opens after a
/// pause; at keyboard focus the card opens at once.
private struct AgentButton: View {
  let agent: WorkspaceAgent
  @Binding var card: CGRect?
  @State private var hovering = false
  @State private var cardOpen = false
  @State private var frame = CGRect.zero
  @FocusState private var focused: Bool

  var body: some View {
    // In M1 the one agent is always open: a press changes nothing.
    Button {
    } label: {
      VStack(spacing: 2) {
        Flame(state: agent.state, size: 36)
          .scaleEffect(hovering ? 1.2 : 1)
          .offset(y: hovering ? -3 : 0)
        Circle().fill(.primary.opacity(0.75)).frame(width: 5, height: 5)
      }
      .frame(width: 46, height: 46)
      .contentShape(Rectangle())
    }
    .buttonStyle(.plain)
    .focused($focused)
    .onHover { hovering = $0 }
    .animation(.easeOut(duration: 0.12), value: hovering)
    .task(id: hovering) {
      cardOpen = false
      guard hovering else { return }
      try? await Task.sleep(for: .seconds(0.3))
      cardOpen = !Task.isCancelled
    }
    .accessibilityLabel("\(WorkspaceAgent.name), \(agent.caption)")
    .onGeometryChange(for: CGRect.self) {
      $0.frame(in: .global)
    } action: {
      frame = $0
    }
    .onChange(of: cardOpen || focused ? frame : nil, initial: true) { card = $1 }
    .onDisappear { card = nil }
  }
}
