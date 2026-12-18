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
