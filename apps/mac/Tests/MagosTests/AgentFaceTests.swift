import Foundation
import Testing

@testable import Magos

/// The first letters of the first two words, or the first two letters of a
/// one-word name, in capitals.
@Test func initialsTakeTwoWordsOrTwoLetters() {
  #expect(initials(of: "Shop") == "SH")
  #expect(initials(of: "Clinic CRM") == "CC")
  #expect(initials(of: "Personal brand") == "PB")
  #expect(initials(of: "  landing  pages experiments ") == "LP")
  #expect(initials(of: "a") == "A")
  #expect(initials(of: "  ") == "")
}

/// The count of a tile stands 4 from the corner of its plate of initials,
/// 10 in from the corner of the face of 60, and at the face's corner for a
/// flame.
@Test func theBadgeOfATileStandsByItsMark() {
  #expect(
    AgentTileFace.badgeOffset(flameOnly: false, icons: .initials) == CGSize(width: -6, height: 6))
  #expect(AgentTileFace.badgeOffset(flameOnly: true, icons: .initials) == .zero)
  #expect(AgentTileFace.badgeOffset(flameOnly: false, icons: .characters) == .zero)
}
