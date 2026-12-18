import Foundation
import MagosProtocol
import Testing

@testable import Magos

private let diff = """
  diff --git a/skills/review/SKILL.md b/skills/review/SKILL.md
  index a63cac4..9e1f3b2 100644
  --- a/skills/review/SKILL.md
  +++ b/skills/review/SKILL.md
  @@ -1,4 +1,5 @@
   ---
  -name: review
  +name: review
  +description: Review a change.
   ---
  diff --git a/hooks/rules.sh b/hooks/rules.sh
  index 1111111..2222222 100755
  --- a/hooks/rules.sh
  +++ b/hooks/rules.sh
  @@ -3,3 +3,5 @@
   set -eu
  --- not a header
  +echo one
  +echo two
  +echo three
  diff --git a/new file.txt b/new file.txt
  new file mode 100644
  --- /dev/null
  +++ b/new file.txt
  @@ -0,0 +1,2 @@
  +a
  +b
  diff --git a/logo.png b/logo.png
  index 3333333..4444444 100644
  Binary files a/logo.png and b/logo.png differ

  """

@Test func theCountsOfADiff() {
  let summary = DiffSummary(diff)
  #expect(
    summary.files == ["skills/review/SKILL.md", "hooks/rules.sh", "new file.txt", "logo.png"])
  #expect(summary.added == 7)
  #expect(summary.removed == 2)
  #expect(summaryText(summary) == "4 files · 7 lines added · 2 removed")
  #expect(summary.lines.first == DiffSummary.Line(kind: .file, text: "skills/review/SKILL.md"))
  #expect(summary.lines.contains(DiffSummary.Line(kind: .removed, text: "-- not a header")))
  #expect(
    summary.lines.last
      == DiffSummary.Line(kind: .note, text: "Binary files a/logo.png and b/logo.png differ"))
}

@Test func aDiffCutInALineStillCounts() {
  let summary = DiffSummary("diff --git a/x b/x\n@@ -1 +1 @@\n-old\n+new and cu")
  #expect(summary.files == ["x"])
  #expect(summary.added == 1)
  #expect(summary.lines.last == DiffSummary.Line(kind: .added, text: "new and cu"))
  #expect(summaryText(summary) == "1 file · 1 line added · 1 removed")
}

@Test func anEmptyDiffHasNoFile() {
  let summary = DiffSummary("")
  #expect(summary.files.isEmpty)
  #expect(summary.lines.isEmpty)
}

/// The diff names a file from the root of the repository, and the list of
/// files from the folder of the item.
@Test func theFilesOfADiffInAFolder() {
  let summary = DiffSummary(
    """
    diff --git a/skills/x/run.sh b/skills/x/run.sh
    @@ -1 +1 @@
    -a
    +b
    diff --git a/skills/xy/a b/skills/xy/a
    @@ -1 +1 @@
    -a
    +b
    """)
  #expect(summary.files(in: "skills/x") == ["run.sh", "skills/xy/a"])
  #expect(summary.files(in: "skills/x/") == ["run.sh", "skills/xy/a"])
  #expect(summary.files(in: nil) == ["skills/x/run.sh", "skills/xy/a"])
}

/// A diff as git gives it with its defaults, recorded: a quoted name of
/// other letters, the lines of a file with CRLF, a change of mode, a rename
/// and a name with " b/" in it.
private let gitDiff =
  "diff --git \"a/caf\\303\\251.sh\" \"b/caf\\303\\251.sh\"\n"
  + "index 7898192..08ae698 100644\n--- \"a/caf\\303\\251.sh\"\n+++ \"b/caf\\303\\251.sh\"\n"
  + "@@ -1 +1,2 @@\n a\n+y\n"
  + "diff --git a/crlf b/crlf\nindex c30dea8..4d8526f 100644\n--- a/crlf\n+++ b/crlf\n"
  + "@@ -1,2 +1,2 @@\n-a\r\n+c\r\n b\r\n"
  + "diff --git a/mode.sh b/mode.sh\nold mode 100644\nnew mode 100755\n"
  + "diff --git a/old.txt b/new.txt\nsimilarity index 100%\nrename from old.txt\n"
  + "rename to new.txt\n"
  + "diff --git a/x b/y.sh b/x b/y.sh\nindex b478595..0a1a246 100644\n--- a/x b/y.sh\t\n"
  + "+++ b/x b/y.sh\t\n@@ -1 +1,2 @@\n s\n+t\n"

@Test func theNamesAndTheLinesOfADiffOfGit() {
  let summary = DiffSummary(gitDiff)
  #expect(summary.files == ["café.sh", "crlf", "mode.sh", "new.txt", "x b/y.sh"])
  #expect(summary.added == 3)
  #expect(summary.removed == 1)
  #expect(summary.lines.contains(DiffSummary.Line(kind: .added, text: "c")))
  #expect(summary.lines.contains(DiffSummary.Line(kind: .note, text: "new mode 100755")))
  #expect(summary.lines.contains(DiffSummary.Line(kind: .note, text: "rename from old.txt")))
  #expect(!summary.lines.contains { $0.text.hasPrefix("index ") || $0.text.hasPrefix("+++ ") })
}

/// A line that starts with a combining mark joins its + or - into one
/// Character: it is still an added or a removed line.
@Test func aLineThatStartsWithAMark() {
  let summary = DiffSummary(
    "diff --git a/f b/f\n@@ -1,2 +1,2 @@\n x\n+\u{301}added\n-\u{200D}gone\n")
  #expect(summary.added == 1)
  #expect(summary.removed == 1)
  #expect(summary.lines.contains(DiffSummary.Line(kind: .added, text: "\u{301}added")))
  #expect(summary.lines.contains(DiffSummary.Line(kind: .removed, text: "\u{200D}gone")))
}

/// The Servo quotes a name that is not ASCII: a combining mark at its
/// start stays in the name, not with the b/ before it.
@Test func aQuotedNameThatStartsWithAMark() {
  let summary = DiffSummary(
    "diff --git \"a/\\314\\201x.sh\" \"b/\\314\\201x.sh\"\nnew file mode 100755\n"
      + "@@ -0,0 +1 @@\n+x\n")
  #expect(summary.files == ["\u{301}x.sh"])
}

/// The folder of an item goes from a name by its scalars too.
@Test func aNameInAFolderThatStartsWithAMark() {
  let summary = DiffSummary(
    "diff --git \"a/plugins/p/\\314\\201run.sh\" \"b/plugins/p/\\314\\201run.sh\"\n"
      + "@@ -1 +1 @@\n-x\n+y\n")
  #expect(summary.files(in: "plugins/p") == ["\u{301}run.sh"])
}
