import MagosProtocol
import SwiftUI

/// The page of a task: its live talk, and at the foot its state and the
/// field, with an open question over it.
struct TaskPage: View {
  let task: TaskSummary
  let store: SessionStore
  @Binding var draft: String
  @State private var height: CGFloat = 0
  @Environment(\.appearsActive) private var active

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
    // Not a bar: macOS draws a line over that.
    .safeAreaInset(edge: .bottom, spacing: 0) {
      VStack(alignment: .leading, spacing: 2) {
        StateLine(task: task, store: store)
        if !hasEnded(task.steps[0].status), !store.finishing.contains(task.id) {
          TaskField(task: task, store: store, draft: $draft, maxHeight: height / 2)
        }
        if task.isOpen, let refusal = store.taskRefusals[task.id] {
          Text(refusal).contentFont().foregroundStyle(.red).padding(.horizontal, 16)
            .padding(.top, 6)
        }
      }
      .frame(maxWidth: .infinity, alignment: .leading)
      .talkColumn()
      .padding(.top, 4)
      .padding(.bottom, 18)
      .background(.background)
    }
    // Of the whole page: under the inset it is what the question leaves.
    .onGeometryChange(for: CGFloat.self, of: \.size.height) { height = $0 }
    .navigationTitle(displayTitle(task.steps[0]))
    .onAppear { store.talk.open(task.id) }
    .onChange(of: showsNewReply, initial: true) { _, shows in
      if shows { store.see(task) }
    }
  }

  /// True while the person looks at a reply that is not marked as seen.
  private var showsNewReply: Bool {
    active && store.talk.task == task.id && store.talk.talk != nil && task.replied
      && store.asks(task)
  }
}

/// "Working  12 min · acme/shop", and ⋯ at its end while it holds something.
private struct StateLine: View {
  let task: TaskSummary
  let store: SessionStore

  var body: some View {
    let session = task.steps[0]
    HStack(spacing: 8) {
      Text(store.title(task))
        .fontWeight(.semibold)
        .foregroundStyle(store.asks(task) ? AnyShapeStyle(.tint) : AnyShapeStyle(.primary))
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
      Spacer(minLength: 0)
      if store.canFinish(task) {
        RowMenu(name: displayTitle(session)) {
          Button("Finish Task") { Task { await store.finish(task) } }
        }
      }
    }
    // The height of the menu, so nothing moves when it comes.
    .frame(minHeight: 28)
    .contentFont()
    .lineLimit(1)
    .padding(.horizontal, 14)
  }
}
