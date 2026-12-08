import SwiftUI

/// The foot of the rail: an icon with a dot when no runner is online or the
/// core is not linked, and a popover with the state of the helper and of the
/// connection.
struct RunnersButton: View {
  let store: SessionStore
  let agents: Agents
  @State private var shown = false

  private var status: (line: String, dot: Color?) {
    let online = store.online.count
    switch (store.linked, online) {
    case (false, _): return ("No link to the core", .gray)
    case (_, 0): return ("No Mac online", .red)
    case (_, 1): return ("1 Mac online", nil)
    default: return ("\(online) Macs online", nil)
    }
  }

  var body: some View {
    Button {
      shown.toggle()
    } label: {
      Image(systemName: "desktopcomputer")
        .font(.system(size: 17))
        .foregroundStyle(.secondary)
        .overlay(alignment: .topTrailing) {
          if let dot = status.dot {
            Circle().fill(dot).frame(width: 8, height: 8).offset(x: 3, y: -2)
          }
        }
        .frame(width: 28, height: 28)
        .contentShape(Rectangle())
    }
    .buttonStyle(.plain)
    .help(status.line)
    .accessibilityLabel(status.line)
    .popover(isPresented: $shown, arrowEdge: .trailing) { popover }
  }

  private var popover: some View {
    VStack(alignment: .leading, spacing: 6) {
      HStack {
        Text("Runners").font(.system(size: 13, weight: .semibold))
        Spacer()
        Text(status.line).font(.system(size: 12)).foregroundStyle(.secondary)
      }
      Divider()
      HelperNotice(state: agents.state)
      Text(store.connection)
    }
    .font(.callout)
    .padding(14)
    .frame(width: 340, alignment: .leading)
  }
}
