import MagosProtocol
import SwiftUI

/// The page of a step, over the page of its task: its live talk, and at the foot
/// its state. It has no field: the agent of the task talks to the step.
struct StepPage: View {
  let session: Session
  let store: SessionStore

  var body: some View {
    let isOpen = store.talk.task == session.taskID
    let talk = isOpen ? store.talk.steps[session.id] : nil
    VStack(spacing: 0) {
      TalkPane(
        talk: talk, refusal: isOpen ? store.talk.refusal : nil, works: session.works,
        author: "The agent")
      HStack(spacing: 8) {
        Text(stepState(session)).fontWeight(.semibold)
          .foregroundStyle(stepInk(session) ?? AnyShapeStyle(.primary))
        StepTime(session: session, talk: talk) { now in
          Text(
            [stepTime(session, talk, now: now), stepTool(session)].compactMap(\.self)
              .joined(separator: " · "))
        }
        .foregroundStyle(.contentSecondary)
      }
      .contentFont()
      .lineLimit(1)
      .padding(.horizontal, 14)
      .frame(maxWidth: .infinity, minHeight: 28, alignment: .leading)
      .talkColumn()
      .padding(.top, 4)
      .padding(.bottom, 18)
    }
    .navigationTitle(stepName(session))
    .onAppear { store.talk.open(session.taskID) }
  }
}
