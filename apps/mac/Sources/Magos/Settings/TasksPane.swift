import MagosProtocol
import SwiftUI

/// The pane Tasks of the Settings window: how long a finished task stays in
/// the panel, and its folder on the computer that ran it. The core holds the
/// value, so with no link the pane says so in place of the pop-up.
struct TasksPane: View {
  let store: SessionStore
  let send: @MainActor (Message, UUID) async -> CommandResult

  var body: some View {
    Form {
      if !store.linked {
        Text("No link to the core.")
      } else if let stored = store.keepTaskDays {
        let days = store.chosenTaskDays ?? stored
        Picker(
          "Keep finished tasks at hand:",
          selection: Binding(get: { days }, set: { store.keepTasks(days: $0, send: send) })
        ) {
          ForEach(keepChoices(days), id: \.days) { choice in
            Text(choice.title).tag(choice.days)
          }
        }
        .fixedSize()
        VStack(alignment: .leading, spacing: 4) {
          if let refusal = store.keepRefusal {
            Text(refusal).foregroundStyle(.red)
          }
          if days != 0 {
            Text("Then a task leaves the panel, and its folder is removed. Its talk stays.")
            Text("Magos keeps a folder with uncommitted changes.")
          }
        }
        .font(.callout)
        .foregroundStyle(.secondary)
        .fixedSize(horizontal: false, vertical: true)
      } else {
        Text("The core is older than the app.")
      }
    }
    .padding(20)
    .frame(width: 440)
  }
}

/// The choices of the pop-up, 0 days for "Always". A value that is none of the
/// four, as another client can set, has its place by its days.
func keepChoices(_ days: Int) -> [(days: Int, title: String)] {
  let choices = Set([1, 7, 30, days]).subtracting([0]).sorted()
  return choices.map { ($0, $0 == 1 ? "1 day" : "\($0) days") } + [(0, "Always")]
}
