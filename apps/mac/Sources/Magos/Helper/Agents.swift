import Observation

/// The state of the agents that the window shows.
@MainActor @Observable
final class Agents {
  var state = Helper.State()
}
