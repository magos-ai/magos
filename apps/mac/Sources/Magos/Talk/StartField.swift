import MagosProtocol
import SwiftUI

/// The field of an agent's chat: a message starts a task. Under it stands
/// where the task starts, and why the core refused the last one.
struct StartField: View {
  let agent: Agent
  let workspace: UUID
  let project: UUID?
  let workspaces: WorkspaceStore
  let store: SessionStore
  @Bindable var places: WindowPlaces
  @State private var refusal: String?

  var body: some View {
    let place = self.place
    let text = places[draft: agent.id]
    VStack(alignment: .leading, spacing: 8) {
      MessageField(prompt: "Message \(agent.name)", text: $places[draft: agent.id]) {
        start()
      } end: {
        SendButton(
          disabled: !store.linked || store.starting || place == .looking
            || text.allSatisfy(\.isWhitespace)
        ) { start() }
      }
      .messageFrame()
      VStack(alignment: .leading, spacing: 4) {
        if let refusal {
          Text(refusal).foregroundStyle(.red)
        }
        Text(place.line).foregroundStyle(.contentSecondary)
      }
      .contentFont()
      .padding(.horizontal, 16)
    }
    .talkColumn()
    .padding(.top, 8)
    .padding(.bottom, 18)
    // The list comes again when a Servo connects: with none, the core
    // refuses it.
    .task(id: store.online.isEmpty) { await workspaces.loadResources() }
  }

  private var place: StartPlace {
    guard let workspace = workspaces.workspaces.first(where: { $0.id == workspace }) else {
      return .looking
    }
    return StartPlace.of(
      project: workspace.projects.first { $0.id == project }, workspace: workspace,
      connectors: workspaces.connectors, lists: workspaces.resources)
  }

  /// Reads the stores itself: SwiftUI can keep the action of a field from
  /// before their last change.
  private func start() {
    let text = places[draft: agent.id]
    guard store.linked,
      let start = store.start(text, workspace: workspace, project: project, at: place)
    else { return }
    refusal = nil
    places[draft: agent.id] = ""
    Task {
      refusal = await start.value
      // The person can have written on since.
      if refusal != nil, places[draft: agent.id].isEmpty {
        places[draft: agent.id] = text
      }
    }
  }
}
