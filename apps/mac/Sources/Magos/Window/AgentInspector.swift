import MagosProtocol
import SwiftUI

/// The inspector of an agent: Chat, lit while the agent's centre shows, the
/// settings of a main agent, and its tasks: the open ones, under them the
/// finished ones, and the row of the list page. A click on a row opens its
/// page in the tab.
struct AgentInspector: View {
  /// False at "Other", which has no agent.
  let showsChat: Bool
  /// True for a main agent only.
  let showsSettings: Bool
  let tasks: TaskList
  /// The count of the tasks of the list page.
  let listed: Int
  @Binding var path: [Page]

  private enum Row: Hashable {
    case chat
    case settings
    case task(UUID)
    case list
  }

  /// The lit row follows the first page of the stack, so "All tasks" stays
  /// lit under a task that the list page opened. A click sets the stack.
  private var selection: Binding<Row?> {
    Binding {
      switch path.first {
      case .task(let id): return .task(id)
      case .settings: return .settings
      case .list: return .list
      case nil: return showsChat ? .chat : nil
      }
    } set: { row in
      switch row {
      case .task(let id): path = [.task(id)]
      case .settings: path = [.settings]
      case .list: path = [.list]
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
      if !tasks.open.isEmpty {
        Section("Tasks") { rows(tasks.open) }
      }
      if !tasks.finished.isEmpty {
        Section("Finished") { rows(tasks.finished) }
      }
      if listed > 0 {
        Section {
          Text("All tasks · \(listed) ›")
            .accessibilityLabel("All tasks, \(listed)")
            .frame(maxWidth: .infinity, alignment: .leading)
            .contentShape(.rect)
            // The list sets the selection only on a change, and this row is
            // lit under a task of the page: a click goes back to the page.
            .simultaneousGesture(TapGesture().onEnded { path = [.list] })
            .tag(Row.list)
        }
      }
    }
    .listStyle(.sidebar)
  }

  private func rows(_ tasks: [TaskSummary]) -> some View {
    ForEach(tasks) { task in
      TaskRow(task: task).tag(Row.task(task.id))
    }
  }
}
