import MagosProtocol
import SwiftUI

/// The inspector of an agent: Chat, lit while the agent's centre shows, the
/// settings of a main agent, and its tasks, the newest first. A click on a
/// row opens its page in the tab.
struct AgentInspector: View {
  /// False at "Other", which has no agent.
  let showsChat: Bool
  /// True for a main agent only.
  let showsSettings: Bool
  let sessions: [Session]
  @Binding var path: [Page]

  private enum Row: Hashable {
    case chat
    case settings
    case task(UUID)
  }

  /// The lit row follows the page stack, and a click sets it.
  private var selection: Binding<Row?> {
    Binding {
      switch path.last {
      case .task(let id): return .task(id)
      case .settings: return .settings
      case nil: return showsChat ? .chat : nil
      }
    } set: { row in
      switch row {
      case .task(let id): path = [.task(id)]
      case .settings: path = [.settings]
      case .chat: path = []
      case nil: break
      }
    }
  }

  var body: some View {
    List(selection: selection) {
      if showsChat {
        Label("Chat", systemImage: "bubble.left").tag(Row.chat)
      }
      if showsSettings {
        Label("Settings", systemImage: "gearshape").tag(Row.settings)
      }
      if !sessions.isEmpty {
        Section("Tasks") {
          ForEach(sessions, id: \.id) { session in
            SessionRow(session: session).tag(Row.task(session.id))
          }
        }
      }
    }
    .listStyle(.sidebar)
  }
}
