import MagosProtocol
import SwiftUI

/// The talk of a page, or why it is not here.
struct TalkPane: View {
  /// Nil until its entries are here.
  let talk: Talk?
  /// Why the core gave no talk.
  let refusal: String?
  let works: Bool
  /// True for a step: its messages are texts of its agent.
  var fromAgent = false
  /// The steps of the task, for the talk of its agent.
  var steps: [Session] = []
  var stepTalks: [UUID: Talk] = [:]

  var body: some View {
    ZStack {
      if let talk {
        ScrollView {
          TalkRows(
            talk: talk, works: works, fromAgent: fromAgent, steps: steps, stepTalks: stepTalks
          )
          .padding(.vertical, 20)
          .talkColumn()
        }
        .defaultScrollAnchor(.bottom)
        // A short talk starts at the top.
        .defaultScrollAnchor(.top, for: .alignment)
      } else if let refusal {
        Text(refusal).contentFont().foregroundStyle(.contentSecondary)
      } else {
        ProgressView()
      }
    }
    .frame(maxWidth: .infinity, maxHeight: .infinity)
  }
}

/// The rows of a talk, and while its session works, what it does now.
private struct TalkRows: View {
  let talk: Talk
  let works: Bool
  let fromAgent: Bool
  let steps: [Session]
  let stepTalks: [UUID: Talk]

  var body: some View {
    let live = works && talk.gathers ? talk.rows.last?.id : nil
    LazyVStack(alignment: .leading, spacing: 14) {
      ForEach(talk.rows) { row in
        if case .step(let id) = row.body {
          if let step = steps.first(where: { $0.id == id }) {
            StepRow(session: step, talk: stepTalks[id])
          }
        } else {
          TalkRow(row: row.body, live: row.id == live, fromAgent: fromAgent)
        }
      }
      if works, live == nil {
        LiveLine(line: "Working", count: nil)
      }
    }
    .contentFont()
  }
}

private struct TalkRow: View {
  let row: Talk.Body
  /// The calls that the agent makes now.
  let live: Bool
  let fromAgent: Bool

  var body: some View {
    switch row {
    case .mine(let text):
      Group {
        if fromAgent { MarkdownBody(text) } else { Text(text).textSelection(.enabled) }
      }
      .padding(.vertical, 8)
      .padding(.horizontal, 14)
      .background(.fill.secondary, in: .rect(cornerRadius: 14))
      .frame(maxWidth: 460, alignment: .trailing)
      .frame(maxWidth: .infinity, alignment: .trailing)
      .accessibilityLabel("\(fromAgent ? "The agent" : "You"): \(text)")
    case .text(let text):
      MarkdownBody(text)
    case .actions(let actions):
      ActionsRow(actions: actions, live: live)
    case .choice(let question, let answer):
      VStack(alignment: .leading, spacing: 4) {
        Text(question).foregroundStyle(.contentSecondary)
        Text(answer).fontWeight(.semibold)
      }
      .textSelection(.enabled)
    case .failure(let reason):
      Text(reason).foregroundStyle(.red).textSelection(.enabled)
    case .link(let title, let url):
      if let url {
        Link(title, destination: url).help(url.absoluteString)
      } else {
        Text(title).textSelection(.enabled)
      }
    // `TalkRows` draws it, with the session of the step.
    case .step: EmptyView()
    case .file(let name):
      Label(name, systemImage: "doc").foregroundStyle(.contentSecondary)
    }
  }
}

/// The calls between two other rows: one line that opens their list. While
/// the agent makes them, it shows the call that runs.
private struct ActionsRow: View {
  let actions: Talk.Actions
  let live: Bool
  @State private var opened = false

  var body: some View {
    VStack(alignment: .leading, spacing: 6) {
      Button {
        opened.toggle()
      } label: {
        if live, let call = actions.current {
          LiveLine(line: call.line, count: count)
        } else {
          HStack(spacing: 6) {
            Image(systemName: opened ? "chevron.down" : "chevron.right")
              .imageScale(.small)
              .frame(width: 12)
            Text("\(count) · \(spanWords(actions.to - actions.from, width: .abbreviated))")
          }
          .foregroundStyle(.contentSecondary)
        }
      }
      .buttonStyle(.plain)
      .accessibilityValue(opened ? "Expanded" : "Collapsed")
      if opened {
        // No lazy stack inside another one: a run of calls has a few hundred
        // lines at most.
        VStack(alignment: .leading, spacing: 4) {
          ForEach(actions.calls.indices, id: \.self) { index in
            CallLine(call: actions.calls[index])
          }
        }
        .padding(.leading, 18)
      }
    }
  }

  private var count: String {
    actions.calls.count == 1 ? "1 action" : "\(actions.calls.count) actions"
  }
}

private struct CallLine: View {
  let call: Talk.Call

  var body: some View {
    HStack(spacing: 8) {
      Text(call.line).lineLimit(1).truncationMode(.middle).foregroundStyle(.contentSecondary)
      if call.failed {
        Text("failed").foregroundStyle(.red)
      }
    }
  }
}

/// What the agent does now, with a spinner.
private struct LiveLine: View {
  let line: String
  let count: String?

  var body: some View {
    HStack(spacing: 8) {
      ProgressView().controlSize(.mini)
      Text(line).lineLimit(1).truncationMode(.middle)
      if let count {
        Text(count).foregroundStyle(.contentSecondary).fixedSize()
      }
    }
  }
}
