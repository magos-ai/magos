import Foundation

/// Defaults kept in memory: a test writes no file, and no other process reads
/// them. A file that `removePersistentDomain` empties stays, and cfprefsd
/// writes it again after a delete.
final class MemoryDefaults: UserDefaults {
  private var values: [String: Any] = [:]

  override func object(forKey key: String) -> Any? {
    values[key]
  }

  override func set(_ value: Any?, forKey key: String) {
    values[key] = value
  }
}
