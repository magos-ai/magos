import MagosProtocol
import SwiftUI

/// The page of a task: its live talk, and at the foot its state and the
/// field, with an open question over it.
struct TaskPage: View {
  let task: TaskSummary
  let store: SessionStore
  @Binding var draft: String
  @State private var height: CGFloat = 0

  var body: some View {
    // The store keeps one talk, and can still hold the one of another page.
    let isOpen = store.talk.task == task.id
    ZStack {
      if isOpen, let talk = store.talk.talk {
        ScrollView {
          TalkRows(talk: talk, works: task.steps[0].works)
            .padding(.vertical, 20)
            .talkColumn()
        }
        .defaultScrollAnchor(.bottom)
        // A short talk starts at the top.
        .defaultScrollAnchor(.top, for: .alignment)
      } else if isOpen, let refusal = store.talk.refusal {
        Text(refusal).contentFont().foregroundStyle(.contentSecondary)
      } else {
        ProgressView()
      }
    }
    .frame(maxWidth: .infinity, maxHeight: .infinity)
    .onGeometryChange(for: CGFloat.self, of: \.size.height) { height = $0 }
    // Not a bar: macOS draws a line over that.
    .safeAreaInset(edge: .bottom, spacing: 0) {
      VStack(alignment: .leading, spacing: 6) {
        StateLine(task: task)
        if FieldAction.of(task) != nil {
          TaskField(task: task, store: store, draft: $draft, maxHeight: height / 2)
        }
      }
      .frame(maxWidth: .infinity, alignment: .leading)
      .talkColumn()
      .padding(.top, 8)
      .padding(.bottom, 18)
      .background(.background)
    }
    .navigationTitle(displayTitle(task.steps[0]))
    .onAppear { store.talk.open(task.id) }
  }
}

/// "Working  12 min · acme/shop".
private struct StateLine: View {
  let task: TaskSummary

  var body: some View {
    let session = task.steps[0]
    let waits = task.state == .status(.waiting) && !session.questions.isEmpty
    HStack(spacing: 8) {
      Text(stateTitle(task))
        .fontWeight(.semibold)
        .foregroundStyle(waits ? AnyShapeStyle(.tint) : AnyShapeStyle(.primary))
      if task.isOpen && !session.connected {
        Text("Its computer is not connected").foregroundStyle(.contentSecondary)
      } else {
        TimelineView(.periodic(from: Date(ms: session.startedAt), by: 60)) { context in
          // An open task counts minutes, from the first one on.
          let time =
            task.endedAt.map { $0 - session.startedAt }
            ?? max(60_000, Int(context.date.timeIntervalSince1970 * 1000) - session.startedAt)
          Text(
            spanWords(time, width: .abbreviated) + " · " + (session.repository ?? "no repository")
          )
          .foregroundStyle(.contentSecondary)
        }
      }
    }
    .contentFont()
    .lineLimit(1)
    .padding(.horizontal, 14)
  }
}
