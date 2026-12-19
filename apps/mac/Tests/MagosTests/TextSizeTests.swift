import AppKit
import Testing

@testable import Magos

/// Five steps from 13 pt, the default, to 26 pt, 200% of it.
@Test func textSizeHasFiveStepsUpTo200Percent() {
  #expect(TextSize.steps == [13, 15, 18, 22, 26])
  #expect(TextSize.normal == 13)
  #expect(TextSize.factor(of: 13) == 1)
  #expect(TextSize.factor(of: 26) == 2)
}

/// Bigger and Smaller move one step, and stop at the ends: there the
/// command is dimmed.
@Test func textSizeStepsStopAtTheEnds() {
  #expect(TextSize.step(from: 13, by: 1) == 15)
  #expect(TextSize.step(from: 22, by: -1) == 18)
  #expect(TextSize.step(from: 26, by: 1) == nil)
  #expect(TextSize.step(from: 13, by: -1) == nil)
}

/// A stored size that is no step, as one written by hand, reads as 13.
@Test func textSizeOffTheStepsReadsAsNormal() {
  #expect(TextSize.factor(of: 40) == 1)
  #expect(TextSize.factor(of: 0) == 1)
  #expect(TextSize.step(from: 40, by: 1) == 15)
  #expect(TextSize.step(from: 40, by: -1) == nil)
}

/// A secondary line of the content is #646464 in Light and #9e9e9e in Dark.
@Test func contentSecondaryIsOurGreyInEachAppearance() {
  func rgb(in name: NSAppearance.Name) -> [Int] {
    var value: [Int] = []
    NSAppearance(named: name)!.performAsCurrentDrawingAppearance {
      let color = NSColor.contentSecondary.usingColorSpace(.sRGB)!
      value = [color.redComponent, color.greenComponent, color.blueComponent, color.alphaComponent]
        .map { Int(($0 * 255).rounded()) }
    }
    return value
  }
  #expect(rgb(in: .aqua) == [0x64, 0x64, 0x64, 0xff])
  #expect(rgb(in: .darkAqua) == [0x9e, 0x9e, 0x9e, 0xff])
}

/// ⌘= makes the text bigger, also with Caps Lock on and from the keypad;
/// ⇧⌘=, the ⌘+ of the menu, ⌥⌘=, ⌃⌘= and ⌘- do not.
@Test func commandEqualsIsTheBiggerKey() {
  func key(_ characters: String, _ flags: NSEvent.ModifierFlags) -> NSEvent {
    NSEvent.keyEvent(
      with: .keyDown, location: .zero, modifierFlags: flags, timestamp: 0, windowNumber: 0,
      context: nil, characters: characters, charactersIgnoringModifiers: characters,
      isARepeat: false, keyCode: 24)!
  }
  #expect(TextSize.isBiggerKey(key("=", .command)))
  #expect(TextSize.isBiggerKey(key("=", [.command, .capsLock])))
  #expect(TextSize.isBiggerKey(key("=", [.command, .numericPad])))
  #expect(!TextSize.isBiggerKey(key("=", [.command, .shift])))
  #expect(!TextSize.isBiggerKey(key("=", [.command, .option])))
  #expect(!TextSize.isBiggerKey(key("=", [.command, .control])))
  #expect(!TextSize.isBiggerKey(key("-", .command)))
}
