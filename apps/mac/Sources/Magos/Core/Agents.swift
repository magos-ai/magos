import Combine

/// The state of the agents that the window shows.
@MainActor
final class Agents: ObservableObject {
  @Published var state = Helper.State()
}
