import RiveRuntime
import SwiftUI

/// The Rive character of an agent, from the built-in theme (contract 1,
/// ADR 0007): the still pose of its state, motion only on a trigger, and no
/// CPU at rest. Its place stays empty at its size while it loads, and when
/// the theme fails.
struct AgentCharacter: View {
  let state: AgentState
  /// The detail and the colour of the agent; nil leaves its place empty.
  let pair: CharacterPair?
  let size: CGFloat
  /// With `false`, the character looks ahead: a place may leave out the
  /// pointer.
  var look = true
  var hovered = false
  /// Each change fires `poke` once.
  var poke = 0
  /// Each change fires `nudge` once.
  var nudge = 0

  @Environment(\.accessibilityReduceMotion) private var reduceMotion
  @Environment(Pointer.self) private var pointer: Pointer?
  @State private var parts: CharacterParts?
  /// The values that the parts hold now.
  @State private var shown: CharacterValues?
  @State private var paused = false
  /// A value or a trigger came since the last settle.
  @State private var woke = false
  @State private var centre = CGPoint.zero

  private var values: CharacterValues? {
    pair.map {
      CharacterValues(
        state: state, pair: $0, reduceMotion: reduceMotion,
        look: look ? Pointer.look(pointer?.location, from: centre) : .zero, hovered: hovered)
    }
  }

  var body: some View {
    ZStack {
      if let rive = parts?.rive {
        // The view takes no hit: its button keeps its own hover and click.
        RiveUIViewRepresentable(rive: rive, delegate: RiveErrors.shared)
          .paused(paused)
          .allowsHitTesting(false)
      }
    }
    .frame(width: size, height: size)
    .onGeometryChange(for: CGPoint.self) {
      let frame = $0.frame(in: .global)
      return CGPoint(x: frame.midX, y: frame.midY)
    } action: {
      centre = $0
    }
    // Again when a pair comes after none: the place stays empty until then.
    .task(id: pair == nil) { await load() }
    // Keyed on the parts too: a value that changed during the load plays
    // when the parts come.
    .onChange(of: parts == nil ? nil : values) { _, new in
      guard let parts, let new, new != shown else { return }
      parts.set(new, from: shown)
      shown = new
      wake()
    }
    .onChange(of: poke) { fire("poke") }
    .onChange(of: nudge) { fire("nudge") }
    .accessibilityHidden(true)
  }

  /// Makes the parts with the values of the view's start, so that the
  /// character loads in its pose, then pauses the view at each settle of its
  /// state machine.
  private func load() async {
    guard let theme = await CharacterTheme.shared.value, let made = values else { return }
    do {
      let new = try await theme.character(made)
      shown = made
      // A view that appears again keeps its state, also a pause.
      paused = false
      parts = new
      for await _ in new.stateMachine.settledStream() {
        paused = true
        // A settle that the runtime posted before a new value can come after
        // it, and pause the view before that value plays. So after a new
        // value the view starts once more, and settles again.
        if woke {
          woke = false
          try? await Task.sleep(for: .milliseconds(50))
          paused = false
        }
      }
    } catch is CancellationError {
      // The view went away during the load.
    } catch {
      CharacterTheme.log.error("A character did not load: \(error, privacy: .public)")
    }
  }

  private func wake() {
    paused = false
    woke = true
  }

  private func fire(_ trigger: String) {
    guard let parts else { return }
    parts.fire(trigger)
    wake()
  }
}

/// Writes each error of a Rive view to the unified log.
@MainActor
private final class RiveErrors: RiveUIViewDelegate {
  static let shared = RiveErrors()

  func view(_ view: RiveUIView, didReceiveError error: RiveUIViewError) {
    CharacterTheme.log.error(
      "A character view failed: \(String(describing: error), privacy: .public)")
  }
}
