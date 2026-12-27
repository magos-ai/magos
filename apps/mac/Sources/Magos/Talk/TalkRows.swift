import SwiftUI

/// The rows of a talk, and while the agent works, what it does now.
struct TalkRows: View {
  let talk: Talk
  let works: Bool

  var body: some View {
    let live = works ? talk.rows.last?.id : nil
    LazyVStack(alignment: .leading, spacing: 14) {
      ForEach(talk.rows) { row in
        TalkRow(row: row.body, live: row.id == live)
      }
      if works, !endsWithActions {
        LiveLine(line: "Working", count: nil)
      }
    }
    .contentFont()
  }

  private var endsWithActions: Bool {
    if case .actions = talk.rows.last?.body { true } else { false }
  }
}

private struct TalkRow: View {
  let row: Talk.Body
  /// The last row while the agent works.
  let live: Bool

  var body: some View {
    switch row {
    case .mine(let text):
      Text(text)
        .textSelection(.enabled)
        .padding(.vertical, 8)
        .padding(.horizontal, 14)
        .background(.fill.secondary, in: .rect(cornerRadius: 14))
        .frame(maxWidth: 460, alignment: .trailing)
        .frame(maxWidth: .infinity, alignment: .trailing)
        .accessibilityLabel("You: \(text)")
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
    case .file(let name):
      Label(name, systemImage: "doc").foregroundStyle(.contentSecondary)
    }
  }
}

/// The calls between two other rows: one line that opens their list. The last
/// ones, while the agent works, show the call that runs.
private struct ActionsRow: View {
  let actions: Talk.Actions
  let live: Bool
  @State private var opened = false

  var body: some View {
    VStack(alignment: .leading, spacing: 6) {
      Button {
        opened.toggle()
      } label: {
        if live, let call = actions.calls.last {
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
