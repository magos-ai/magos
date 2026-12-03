import ServiceManagement
import SwiftUI

/// The foot of the rail: the number of runners online, and a popover with
/// the state of the helper and of the connection.
struct RunnersButton: View {
  @ObservedObject var store: SessionStore
  @ObservedObject var agents: Agents
  @State private var shown = false

  private var line: String {
    if !store.linked { return "No link to the core" }
    return store.online.isEmpty ? "None online" : "\(store.online.count) online"
  }

  private var dot: Color {
    if !store.linked { return .gray }
    return store.online.isEmpty ? .red : .green
  }

  var body: some View {
    Button {
      shown.toggle()
    } label: {
      VStack(spacing: 2) {
        Image(systemName: "desktopcomputer")
          .font(.system(size: 20))
          .overlay(alignment: .topTrailing) {
            Circle().fill(dot).frame(width: 8, height: 8).offset(x: 3, y: -2)
          }
        Text("\(store.online.count)")
          .font(.system(size: 11, weight: .semibold))
          .monospacedDigit()
      }
      .foregroundStyle(.secondary)
      .frame(width: 68, height: 48)
      .contentShape(Rectangle())
    }
    .buttonStyle(.plain)
    .accessibilityLabel("Runners, \(line)")
    .popover(isPresented: $shown, arrowEdge: .trailing) { popover }
  }

  private var popover: some View {
    VStack(alignment: .leading, spacing: 6) {
      HStack {
        Text("Runners").font(.system(size: 13, weight: .semibold))
        Spacer()
        Text(line).font(.system(size: 12)).foregroundStyle(.secondary)
      }
      Divider()
      ForEach(agents.state.lines, id: \.self) { Text($0) }
      if agents.state.needsApproval {
        Button("Open Login Items") {
          SMAppService.openSystemSettingsLoginItems()
        }
      }
      Text(store.connection)
    }
    .font(.callout)
    .padding(6)
    .frame(width: 340, alignment: .leading)
    .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
  }
}
