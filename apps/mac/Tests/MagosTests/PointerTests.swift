import CoreGraphics
import Testing

@testable import Magos

/// The look is the offset of the pointer from the character's centre over
/// 240 points, y down, clamped to −1…1; 0, 0 with the pointer outside.
@Test func theLookIsTheOffsetOver240Clamped() {
  let centre = CGPoint(x: 100, y: 100)
  #expect(Pointer.look(CGPoint(x: 220, y: 40), from: centre) == CGPoint(x: 0.5, y: -0.25))
  #expect(Pointer.look(CGPoint(x: 1000, y: -1000), from: centre) == CGPoint(x: 1, y: -1))
  #expect(Pointer.look(nil, from: centre) == .zero)
}
