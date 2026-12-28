import AppKit
import MagosProtocol
import SwiftUI

/// The list page of an agent: every task that the agent holds, the open ones
/// first and then the closed ones by month, under a field that filters them by
/// name and a choice of all or only the closed ones. A click on a row opens
/// the page of its task over this one. Topics and screens join it with #105
/// and #109.
struct ListPage: View {
  /// With each closed task in `finished`, none left out for its age.
  let tasks: TaskList
  /// The owner of each task of another agent than the one of the page.
  let owners: [UUID: TaskOwner]
  let store: SessionStore
  /// The page stack that this page is on.
  @Binding var path: [Page]

  @State private var text = ""
  @State private var closed = false
  /// The row that the arrow keys are on.
  @State private var selected: UUID?
  @FocusState private var typing: Bool

  var body: some View {
    let sections = tasks.sections(text, closed: closed)
    List(selection: $selected) {
      ForEach(sections) { section in
        Section {
          ForEach(section.tasks) { task in
            ListRow(task: task, owner: owners[task.id], store: store) {
              open(task.id)
            }
          }
        } header: {
          Text(section.title).contentFont(.title3).foregroundStyle(.contentSecondary)
        }
      }
    }
    // Return, and the Enter key of a number pad.
    .onKeyPress(keys: [.return, "\u{3}"]) { _ in
      // The list keeps the choice of a row that the filter hides.
      guard let selected, sections.contains(where: { $0.tasks.contains { $0.id == selected } })
      else { return .ignored }
      open(selected)
      return .handled
    }
    .overlay {
      if sections.isEmpty {
        Text(noHit).contentFont().foregroundStyle(.contentSecondary)
      }
    }
    .safeAreaBar(edge: .top, spacing: 0) {
      VStack(alignment: .leading, spacing: 10) {
        SheetField("Filter by name", text: $text).focused($typing)
        Picker("Tasks to show", selection: $closed) {
          Text("All · \(tasks.open.count + tasks.finished.count)").tag(false)
          Text("Closed · \(tasks.finished.count)").tag(true)
        }
        .pickerStyle(.segmented)
        .labelsHidden()
        .fixedSize()
      }
      // The edges of the rows.
      .padding(.horizontal, 16)
      .padding(.vertical, 12)
    }
    // On the next turn: the field does not take the focus in the turn that
    // pushes the page.
    .onAppear { Task { typing = true } }
  }

  private func open(_ task: UUID) { path = [.list, .task(task)] }

  private var noHit: String {
    let name = text.trimmingCharacters(in: .whitespacesAndNewlines)
    if !name.isEmpty {
      return "No task has “\(name)” in its name."
    }
    return closed ? "No closed tasks yet." : "No tasks yet."
  }
}

/// A task of the list page: the symbol of its state, its title over what it
/// does or how it went, and at the trailing edge its date over its owner, when
/// that is another agent. The commands of a task are in the context menu, and
/// in a ⋯ menu that shows under the pointer, so a long list stays quiet.
private struct ListRow: View {
  let task: TaskSummary
  let owner: TaskOwner?
  let store: SessionStore
  let open: () -> Void

  @State private var hovering = false
  @AppStorage(TextSize.key) private var textSize = TextSize.normal

  private var name: String { displayTitle(task.steps[0]) }

  var body: some View {
    // Not a NavigationLink: after Back, the list keeps its row selected, and a
    // second click on the same task opens nothing. The button takes the insets
    // of the row too: a click beside it only selects the row. The narrow margin
    // of the list at each side stays outside.
    Button(action: open) {
      content.frame(maxWidth: .infinity, alignment: .leading)
        .padding(.trailing, 36)
        .padding(.vertical, 4)
        .contentShape(.rect)
    }
    .buttonStyle(.plain)
    .overlay(alignment: .trailing) {
      RowMenu(name: name) { actions }
        .opacity(hovering ? 1 : 0)
    }
    .listRowInsets(EdgeInsets())
    .onHover { hovering = $0 }
    .contextMenu { actions }
  }

  private var content: some View {
    HStack(alignment: .firstTextBaseline, spacing: 10) {
      StateSymbol(task: task, asks: store.asks(task))
      VStack(alignment: .leading, spacing: 3) {
        ViewThatFits(in: .horizontal) {
          VStack(spacing: 3) {
            line(title) { date }
            line(details) { ownerName }
          }
          // In a narrow window or with large text, the title keeps the width.
          VStack(alignment: .leading, spacing: 3) {
            title
            details
            ownerName
            date
          }
        }
        if task.isOpen, let refusal = store.taskRefusals[task.id] {
          Text(refusal).contentFont().foregroundStyle(OnRow(.red))
        }
      }
    }
    .padding(.vertical, 5)
    .accessibilityElement(children: .combine)
  }

  /// A text and, at the trailing edge, a short one. The line fits while the
  /// text gets 140 pt at the normal text size.
  private func line(_ text: some View, @ViewBuilder trailing: () -> some View) -> some View {
    HStack(alignment: .firstTextBaseline, spacing: 12) {
      text.frame(
        idealWidth: 140 * TextSize.factor(of: textSize), maxWidth: .infinity, alignment: .leading)
      trailing().fixedSize()
    }
  }

  private var title: some View {
    Text(name).contentFont(weight: .semibold).lineLimit(2)
  }

  private var details: some View {
    Text("\(state)\(detailWords(task).map { " · \($0)" } ?? "")")
      .contentFont()
      .foregroundStyle(OnRow(.contentSecondary))
      .lineLimit(2)
  }

  private var date: some View {
    Text(dateWords(task)).contentFont().foregroundStyle(OnRow(.contentSecondary))
  }

  /// A dot in the colour of the owner, and its name.
  @ViewBuilder private var ownerName: some View {
    if let owner {
      HStack(alignment: .firstTextBaseline, spacing: 5) {
        if let color = owner.color {
          Text("●").foregroundStyle(OnRow(WorkspaceLook.rgb(argb(color)))).accessibilityHidden(true)
        }
        Text(owner.name).foregroundStyle(OnRow(.contentSecondary)).lineLimit(1)
      }
      .contentFont()
    }
  }

  /// The words of a task that asks are in the accent colour, as in the
  /// inspector.
  private var state: Text {
    Text(store.title(task))
      .foregroundStyle(store.asks(task) ? OnRow(.tint) : OnRow(.contentSecondary))
  }

  /// The commands of the context menu and of the ⋯ menu. One that cannot run
  /// is left out.
  @ViewBuilder private var actions: some View {
    if let owner {
      Button("Show in \(owner.name)") { store.request = task.id }
    }
    if store.linked && task.canContinue {
      Button("Continue") { store.goOn(task.id) }
    }
    if store.linked && task.canPause {
      Button("Pause") { store.pause(task.id) }
    }
    if store.canFinish(task) {
      Button("Finish Task") { Task { await store.finish(task) } }
    }
    Button("Copy Name") {
      NSPasteboard.general.clearContents()
      NSPasteboard.general.setString(name, forType: .string)
    }
  }
}

/// The state of a task as a symbol. Only the two states that ask for the
/// person have a colour: it waits, or it failed.
private struct StateSymbol: View {
  let task: TaskSummary
  let asks: Bool

  var body: some View {
    let (name, style): (String, OnRow) =
      switch task.state {
      case .paused: ("pause.circle", OnRow(.contentSecondary))
      case .status(.waiting):
        (
          task.replied ? (asks ? "bubble.left.fill" : "bubble.left") : "questionmark.bubble.fill",
          asks ? OnRow(.tint) : OnRow(.contentSecondary)
        )
      case .status(.starting), .status(.working):
        ("ellipsis.circle", OnRow(.contentSecondary))
      case .status(.done): ("checkmark.circle", OnRow(.contentSecondary))
      case .status(.failed), .status(.lost): ("exclamationmark.triangle.fill", OnRow(.red))
      case .status(.cancelled): ("minus.circle", OnRow(.contentSecondary))
      }
    Image(systemName: name)
      .contentFont(.title3)
      .foregroundStyle(style)
      .frame(minWidth: 22)
      // The state stands in words beside it.
      .accessibilityHidden(true)
  }
}

/// A style of a row. On the accent colour of the row that the arrow keys are
/// on, it is the primary style: a grey or the accent colour does not read
/// there.
private struct OnRow: ShapeStyle {
  private let style: AnyShapeStyle

  init(_ style: some ShapeStyle) { self.style = AnyShapeStyle(style) }

  func resolve(in environment: EnvironmentValues) -> AnyShapeStyle {
    environment.backgroundProminence == .increased ? AnyShapeStyle(.primary) : style
  }
}
