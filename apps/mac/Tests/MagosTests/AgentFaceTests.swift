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
