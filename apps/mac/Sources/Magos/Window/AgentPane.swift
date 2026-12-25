import MagosProtocol
import SwiftUI

/// The centre of an agent until #15: its character at 112, which follows the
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

/// The page of a task until #15 fills it: its title, its state, and the fields
/// of its last step.
struct TaskPage: View {
  let task: TaskSummary

  var body: some View {
    let session = task.steps[task.steps.count - 1]
    Form {
      Section {
        LabeledContent("State", value: stateTitle(task))
        LabeledContent("Harness", value: session.harness)
        if let model = session.model {
          LabeledContent("Model", value: model)
        }
        LabeledContent("Time") { SessionTime(session: session) }
        if let action = session.lastStep {
          LabeledContent("Last action", value: action)
        }
        if !session.connected && !hasEnded(session.status) {
          Label("Its computer is not connected", systemImage: "bolt.horizontal.circle")
            .foregroundStyle(.contentSecondary)
        }
      } header: {
        Text(displayTitle(task.steps[0]))
          .contentFont(.title2, weight: .semibold)
          .foregroundStyle(.primary)
      }
    }
    .formStyle(.grouped)
    // The page holds text only; the symbol of its Label is in a line of
    // text, and scales with it.
    .contentFont()
  }
}

/// From the start to now while the session runs, and to its end after it
/// ended. A resume (#14) changes the status, so endedAt counts only while the
/// status says that the session ended.
private struct SessionTime: View {
  let session: Session

  var body: some View {
    let start = Date(timeIntervalSince1970: Double(session.startedAt) / 1000)
    if !hasEnded(session.status) {
      Text(timerInterval: start...Date.distantFuture, countsDown: false)
    } else if let end = session.endedAt {
      // The same form as the timer: 0:07 under an hour, 1:00:07 after.
      let length = max(0, end - session.startedAt)
      Text(
        Duration.milliseconds(length)
          .formatted(.time(pattern: length < 3_600_000 ? .minuteSecond : .hourMinuteSecond)))
    }
  }
}
