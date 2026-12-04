import Foundation
import RiveRuntime
import os

/// The built-in theme of `themes/flame/` in the Rive runtime (ADR 0007,
/// ADR 0012): its file, loaded once on a `Worker`, and the parts of each
/// character made from it.
@MainActor
final class CharacterTheme {
  /// The pair of slot 1, the agent Development, read at its first use.
  static let slot1: CharacterPair? = try? ThemeManifest.builtIn().pair(1)

  /// The built-in theme, loaded at its first read, which the window makes
  /// when it first opens, and kept for the life of the app. `nil` when it
  /// fails: then each character's place stays empty.
  static let shared = Task<CharacterTheme?, Never> {
    do {
      return try await CharacterTheme(worker: Worker())
    } catch {
      log.error("The theme of the characters did not load: \(error, privacy: .public)")
      return nil
    }
  }

  nonisolated static let log = Logger(subsystem: "dev.kalinichenko.magos", category: "characters")

  let file: File

  /// Reads the manifest first, so a theme without its files throws before
  /// the runtime gets them.
  init(worker: Worker, bundle: Bundle = .module) async throws {
    _ = try ThemeManifest.builtIn(bundle)
    guard let riv = bundle.url(forResource: "characters", withExtension: "riv") else {
      throw CocoaError(.fileNoSuchFile)
    }
    file = try await File(source: .data(try Data(contentsOf: riv)), worker: worker)
  }

  /// The parts of one character, with its values set and bound before its
  /// first frame, so that it loads in its still pose.
  func character(_ values: CharacterValues) async throws -> CharacterParts {
    let artboard = try await file.createArtboard("Agent")
    let stateMachine = try await artboard.createStateMachine()
    let model = try await file.createViewModelInstance(
      .viewModelDefault(from: .artboardDefault(artboard)))
    let parts = CharacterParts(
      artboard: artboard, stateMachine: stateMachine, model: model,
      rive: nil)
    parts.set(values, from: nil)
    try await stateMachine.bindViewModelInstances(main: model)
    parts.rive = try await Rive(file: file, artboard: artboard, stateMachine: stateMachine)
    return parts
  }
}

/// The values of contract 1 that the app sets on a character.
struct CharacterValues: Equatable {
  var state: AgentState
  var pair: CharacterPair
  var reduceMotion: Bool
  /// `lookX` and `lookY`, each in −1…1, y down.
  var look: CGPoint
  var hovered: Bool
}

/// The Rive objects of one character.
@MainActor
final class CharacterParts {
  let artboard: Artboard
  let stateMachine: StateMachine
  let model: ViewModelInstance
  /// Made after the bind; the view shows it.
  fileprivate(set) var rive: Rive?

  fileprivate init(
    artboard: Artboard, stateMachine: StateMachine, model: ViewModelInstance, rive: Rive?
  ) {
    self.artboard = artboard
    self.stateMachine = stateMachine
    self.model = model
    self.rive = rive
  }

  /// Sets each value that differs from `old`, and all of them with no `old`.
  func set(_ values: CharacterValues, from old: CharacterValues?) {
    if old?.pair != values.pair {
      model.setValue(of: EnumProperty(path: "detail"), to: values.pair.detail)
      model.setValue(
        of: ColorProperty(path: "color"), to: RiveRuntime.Color(argb(values.pair.color)))
      model.setValue(
        of: ColorProperty(path: "onColor"), to: RiveRuntime.Color(argb(values.pair.onColor)))
    }
    if old?.reduceMotion != values.reduceMotion {
      model.setValue(of: BoolProperty(path: "reduceMotion"), to: values.reduceMotion)
    }
    if old?.state != values.state {
      model.setValue(of: EnumProperty(path: "state"), to: values.state.rawValue)
    }
    if old?.look.x != values.look.x {
      model.setValue(of: NumberProperty(path: "lookX"), to: Float(values.look.x))
    }
    if old?.look.y != values.look.y {
      model.setValue(of: NumberProperty(path: "lookY"), to: Float(values.look.y))
    }
    if old?.hovered != values.hovered {
      model.setValue(of: BoolProperty(path: "hovered"), to: values.hovered)
    }
  }

  /// Fires a trigger of contract 1: `nudge` or `poke`.
  func fire(_ trigger: String) {
    model.fire(trigger: TriggerProperty(path: trigger))
  }
}

/// The fields of a theme's `manifest.json` that the app reads.
struct ThemeManifest: Decodable {
  struct Colour: Decodable {
    let key: String
    let hex: String
    let on: String
  }

  let contract: Int
  let palette: [Colour]
  let order: [[String]]

  static func builtIn(_ bundle: Bundle = .module) throws -> ThemeManifest {
    guard let url = bundle.url(forResource: "manifest", withExtension: "json") else {
      throw CocoaError(.fileNoSuchFile)
    }
    return try JSONDecoder().decode(ThemeManifest.self, from: Data(contentsOf: url))
  }

  /// The detail and the colour of a slot: the entry `slot` of `order`.
  func pair(_ slot: Int) -> CharacterPair? {
    guard order.indices.contains(slot), order[slot].count == 2,
      let colour = palette.first(where: { $0.key == order[slot][1] })
    else { return nil }
    return CharacterPair(detail: order[slot][0], color: colour.hex, onColor: colour.on)
  }
}

/// A detail and a colour of a theme, the colours as `#RRGGBB`.
struct CharacterPair: Equatable {
  let detail: String
  let color: String
  let onColor: String
}

/// `#RRGGBB` as an opaque ARGB number: `#3D7BF0` is `0xFF3D7BF0`.
func argb(_ hex: String) -> UInt32 {
  0xFF00_0000 | (UInt32(hex.dropFirst(), radix: 16) ?? 0)
}
