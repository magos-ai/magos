import MagosProtocol
import SwiftUI

/// A step in the talk of its task: one line with its name, what it runs on and
/// its state. A click opens its own talk.
struct StepRow: View {
  let session: Session
  /// Nil until the talk of the step is here.
  let talk: Talk?

  var body: some View {
    NavigationLink(value: Page.step(session.id)) {
      HStack(spacing: 8) {
        ZStack {
          if session.works {
            ProgressView().controlSize(.mini)
          } else {
            Image(systemName: "arrow.turn.down.right").imageScale(.small)
          }
        }
        .frame(width: 14)
        .accessibilityHidden(true)
        // One text, so what it runs on is cut first, and then the name.
        Text("\(name)  \(stepTool(session))")
        Spacer(minLength: 0)
        StepTime(session: session, talk: talk) { Text(stepWords(session, talk, now: $0)) }
          .foregroundStyle(stepInk(session) ?? AnyShapeStyle(.contentSecondary))
          .fixedSize()
        Image(systemName: "chevron.right").imageScale(.small).accessibilityHidden(true)
      }
      .lineLimit(1)
      .foregroundStyle(.contentSecondary)
      .contentShape(.rect)
    }
    .buttonStyle(.plain)
  }

  private var name: Text {
    Text(stepName(session)).fontWeight(.semibold).foregroundStyle(Color.primary)
  }
}

/// Draws the time of a step, again at each minute while it works.
struct StepTime<Content: View>: View {
  let session: Session
  let talk: Talk?
  /// Takes the time now, in Unix ms.
  @ViewBuilder let content: (Int) -> Content

  var body: some View {
    if session.works {
      TimelineView(.periodic(from: Date(ms: talk?.asked ?? session.startedAt), by: 60)) {
        content(Int($0.date.timeIntervalSince1970 * 1000))
      }
    } else {
      content(0)
    }
  }
}

/// The name of a step on one line. The agent gives it, so it can have more.
func stepName(_ session: Session) -> String {
  let line = session.step?.split(whereSeparator: \.isNewline).lazy
    .map { $0.trimmingCharacters(in: .whitespaces) }.first { !$0.isEmpty }
  return line ?? displayTitle(session)
}

/// The harness of a step and, once the harness gave it, its model.
func stepTool(_ session: Session) -> String {
  [session.harness.capitalized, session.model].compactMap(\.self).joined(separator: " · ")
}

/// The state of a step, as "Working".
func stepState(_ session: Session) -> String {
  if session.paused == true, !hasEnded(session.status) { return "Paused" }
  switch session.status {
  case .starting, .working: return "Working"
  case .waiting: return session.questions.isEmpty ? "Replied" : "Waiting for you"
  case .done: return "Done"
  case .failed: return "Failed"
  case .cancelled: return "Cancelled"
  case .lost: return "Lost"
  }
}

/// How long the turn of a step runs, in minutes from the first one on, or how
/// long the last one took. Nil in the other states.
func stepTime(_ session: Session, _ talk: Talk?, now: Int) -> String? {
  let asked = talk?.asked ?? session.startedAt
  if session.works { return spanWords(max(60_000, now - asked), width: .abbreviated) }
  guard session.waits, session.questions.isEmpty, let rested = talk?.rested else { return nil }
  return spanWords(rested - asked, width: .abbreviated)
}

/// The state of a step with its time, as "Replied · 12 min".
func stepWords(_ session: Session, _ talk: Talk?, now: Int) -> String {
  [stepState(session), stepTime(session, talk, now: now)].compactMap(\.self)
    .joined(separator: " · ")
}

/// The colour of a state that needs an eye: a failure, and a question, which is
/// the person's move.
func stepInk(_ session: Session) -> AnyShapeStyle? {
  switch session.status {
  case .failed, .lost: AnyShapeStyle(.red)
  case .waiting where session.waits && !session.questions.isEmpty: AnyShapeStyle(.tint)
  default: nil
  }
}
