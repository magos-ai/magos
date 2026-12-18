import Foundation
import MagosProtocol

/// The numbers of a tag of a release, as text: `refs/tags/` and v or none,
/// then numbers joined by dots, none with a leading zero; nil for any other
/// ref. The Servo takes the last release by the same rule.
func versionNumbers(_ ref: String?) -> [String]? {
  guard let ref, ref.wholeMatch(of: /refs\/tags\/v?(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*))*/) != nil
  else { return nil }
  return ref.dropFirst("refs/tags/".count).trimmingPrefix("v").split(separator: ".").map(
    String.init)
}

/// The order of two lists of version numbers, each number of any length:
/// a tag of a source may hold one past an Int. With the same numbers, more
/// of them come later.
func versionLess(_ a: [String], _ b: [String]) -> Bool {
  for (x, y) in zip(a, b) where x != y {
    return x.count != y.count ? x.count < y.count : x < y
  }
  return a.count < b.count
}

/// "Plugin · v2.14.0", or with no tag "Skill · commit 3f9c2e1", " of main"
/// when the ref is a branch, and ", no release" when the answer of a check,
/// `checked`, names a branch too. The tag and the commit link to their
/// pages. An item of no kind reads as a plugin, as its icon.
func versionText(
  kind: String?, ref: String?, commit: String, checked: String?, pages: VersionPages? = nil
) -> AttributedString {
  var text = AttributedString(kindLabel(kind) + " · ")
  if let tag = tagName(ref) {
    text += linked(tag, pages?.tag(tag))
    return text
  }
  text += "commit " + linked(short(commit), pages?.commit(commit))
  if let branch = branchName(ref) {
    text += AttributedString(" of \(branch)")
    if branchName(checked) != nil {
      text += ", no release"
    }
  }
  return text
}

/// "the release v7.0.2, commit 4b1d8f2", or with no tag "commit 4b1d8f2"
/// and " of main" for a branch; the tag and the commit link to their pages.
func releaseText(ref: String?, commit: String, pages: VersionPages? = nil) -> AttributedString {
  let id = linked(short(commit), pages?.commit(commit))
  if let tag = tagName(ref) {
    return "the release " + linked(tag, pages?.tag(tag)) + ", commit " + id
  }
  var text = "commit " + id
  if let branch = branchName(ref) {
    text += AttributedString(" of \(branch)")
  }
  return text
}

/// "From the release v2.14.0, commit a63cac4, to the release v2.15.0,
/// commit 9e1f3b2", or "From commit a63cac4 of main to commit 9e1f3b2 of
/// main": a comma closes a release, as it holds one.
func updateLine(from item: Extension, to answer: Inspected, pages: VersionPages? = nil)
  -> AttributedString
{
  let from = releaseText(ref: item.ref, commit: item.commit, pages: pages)
  let to = releaseText(ref: answer.ref, commit: answer.commit ?? "", pages: pages)
  return "From " + from + (tagName(item.ref) != nil ? ", to " : " to ") + to
}

/// Whether the answer is newer than the item: by the version when both are
/// on a release, as a project may tag its releases on release branches;
/// else when the Servo says that its commit comes after the item's.
func isNewer(_ answer: Inspected, than item: Extension) -> Bool {
  if let new = versionNumbers(answer.ref), let old = versionNumbers(item.ref) {
    return versionLess(old, new)
  }
  return answer.ahead == true
}

/// Whether a check offers an update: a newer commit that changes the folder
/// of the item. In a repository of many skills, a release that does not
/// touch the folder is no update of it.
func offersUpdate(_ item: Extension, _ answer: Inspected) -> Bool {
  guard answer.error == nil, let commit = answer.commit, commit != item.commit else { return false }
  return isNewer(answer, than: item) && !(answer.diff ?? "").isEmpty
}

/// "Update to v2.15.0…", or with no release "Update to 9e1f3b2…".
func updateLabel(_ answer: Inspected) -> String {
  "Update to \(tagName(answer.ref) ?? short(answer.commit ?? ""))…"
}

/// The item of the same source and folder, or of the same kind and name:
/// the one that a dispatch would leave out for the other. An item of no kind
/// takes no part in the rule of the name.
func twin(
  source: String, path: String?, kind: String?, name: String?, in items: [Extension]
) -> Extension? {
  items.first {
    ($0.source == source && ($0.path ?? "") == (path ?? ""))
      || (kind != nil && $0.kind == kind && $0.name == name)
  }
}

/// The item of the place that a link and a folder update: the same folder
/// from the same repository, typed with or without its last ".git", so that
/// the link of a browser updates an item added by its git link.
func updated(by source: String, path: String?, in items: [Extension]) -> Extension? {
  func bare(_ link: String) -> Substring {
    link.hasSuffix(".git") ? link.dropLast(4) : Substring(link)
  }
  return items.first { bare($0.source) == bare(source) && ($0.path ?? "") == (path ?? "") }
}

/// "Work has craft at v2.14.0. Shop uses this one in its place.": the item
/// of the workspace that a new item of the project takes the place of. The
/// tag or the commit links to its page.
func twinLine(_ twin: Extension, workspace: String, project: String, pages: VersionPages?)
  -> AttributedString
{
  let version =
    tagName(twin.ref).map { linked($0, pages?.tag($0)) }
    ?? "commit " + linked(short(twin.commit), pages?.commit(twin.commit))
  return AttributedString("\(workspace) has \(twin.name) at ") + version
    + AttributedString(". \(project) uses this one in its place.")
}

/// Why the sheet of an update has nothing to update to: the place has this
/// version, or it is not newer and the person named no ref that may go
/// back. Nil when the update can go.
func updateNotice(_ item: Extension, _ answer: Inspected, named: Bool, place: String) -> String? {
  if answer.commit == item.commit {
    return "\(place) has \(item.name) at this version."
  }
  return named || isNewer(answer, than: item)
    ? nil : "This is not newer than the version in \(place)."
}

/// "Plugin" or "Skill", by the kind of an item.
func kindLabel(_ kind: String?) -> String {
  guard let kind, !kind.isEmpty else { return "Plugin" }
  return kind.prefix(1).uppercased() + kind.dropFirst()
}

/// The first seven characters of a commit id, as git shows it.
func short(_ commit: String) -> String {
  String(commit.prefix(7))
}

private func tagName(_ ref: String?) -> String? {
  ref?.hasPrefix("refs/tags/") == true ? String(ref!.dropFirst("refs/tags/".count)) : nil
}

private func branchName(_ ref: String?) -> String? {
  ref?.hasPrefix("refs/heads/") == true ? String(ref!.dropFirst("refs/heads/".count)) : nil
}

private func linked(_ text: String, _ url: URL?) -> AttributedString {
  var linked = AttributedString(text)
  linked.link = url
  return linked
}
