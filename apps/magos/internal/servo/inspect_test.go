package servo

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"unicode/utf8"

	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// tag marks the head of the repository with name.
func (r *testRepo) tag(name string) {
	r.t.Helper()
	r.git("tag", name)
}

const (
	demoPlugin = `{"name":"demo","version":"1.0.0"}`
	demoSkill  = "---\nname: one\ndescription: first\n---\n"
)

// longPlugin is a manifest whose error is longer than 4096 bytes: the error
// of the file system for its path of commands quotes that path whole.
var longPlugin = `{"name":"demo","commands":"` + strings.Repeat("x", 5000) + `"}`

// inspectOn sends m to a Servo on repo and gives its answer. The Servo stops
// before it returns: the check of its stop finds no goroutine of a Servo,
// and a test can inspect more than once.
func inspectOn(t *testing.T, repo *testRepo, m protocol.Inspect) (protocol.Inspected, *servo) {
	t.Helper()
	f := listen(t)
	s, stop := startServo(t, Config{Dir: t.TempDir(), Core: f.sock}, loginOn(t, "/usr/bin:/bin"), repo.allowFile)
	p, _ := f.accept()
	p.welcome(s, 0)
	m.ID = uuid.NewV7()
	m.Source = repo.url
	p.send(m)
	got, ok := p.next().(protocol.Inspected)
	require.True(t, ok, "want an inspected")
	require.Equal(t, m.ID, got.ID)
	stop()
	return got, s
}

func TestInspectHead(t *testing.T) {
	repo := gitRepo(t)
	repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin, "skills/one/SKILL.md": demoSkill})
	head := repo.commit(map[string]string{"skills/one/SKILL.md": demoSkill + "changed\n"})
	got, s := inspectOn(t, repo, protocol.Inspect{})
	require.Nil(t, got.Error)
	assert.Equal(t, &head, got.Commit)
	assert.Equal(t, "plugin", *got.Kind)
	assert.Equal(t, "demo", *got.Name)
	require.Len(t, *got.Skills, 1)
	assert.Equal(t, "one", (*got.Skills)[0].Name)
	paths := make([]string, 0, len(*got.Files))
	for _, f := range *got.Files {
		paths = append(paths, f.Path)
	}
	assert.Contains(t, paths, ".claude-plugin/plugin.json")
	assert.NoDirExists(t, s.extensionsPath("inspect", got.ID.String()))
}

func TestInspectRefAndDiff(t *testing.T) {
	repo := gitRepo(t)
	a := repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin, "skills/one/SKILL.md": demoSkill})
	repo.tag("v1")
	b := repo.commit(map[string]string{"skills/one/SKILL.md": demoSkill + "a changed line\n"})
	c := repo.commit(map[string]string{"big.txt": strings.Repeat("x", 5<<20) + "\n"})

	got, _ := inspectOn(t, repo, protocol.Inspect{Ref: new("v1")})
	require.Nil(t, got.Error)
	assert.Equal(t, a, *got.Commit)

	got, _ = inspectOn(t, repo, protocol.Inspect{Ref: new(b), From: &a})
	require.Nil(t, got.Error)
	assert.Contains(t, *got.Diff, "+a changed line")
	assert.Nil(t, got.DiffCut)

	got, _ = inspectOn(t, repo, protocol.Inspect{Ref: new(c), From: &b})
	if got.Error != nil {
		t.Fatal(*got.Error)
	}
	assert.Len(t, *got.Diff, maxDiff)
	assert.True(t, *got.DiffCut)
}

// The diff is the patch of git: no external diff or textconv of the person,
// and no attribute of the source, takes its place.
func TestInspectDiffIsThePatch(t *testing.T) {
	marker := fakeShell(t, "echo MARKER")
	attributes := filepath.Join(t.TempDir(), "attributes")
	require.NoError(t, os.WriteFile(attributes, []byte("* diff=conv\n"), 0o600))
	for _, tc := range []struct{ name, config string }{
		{"an external diff of the person", "[diff]\n\texternal = " + marker + "\n"},
		{"a textconv of the person", "[core]\n\tattributesFile = " + attributes + "\n[diff \"conv\"]\n\ttextconv = " + marker + "\n"},
		{"the attributes of the source at HEAD", "[attr]\n\ttree = HEAD\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := gitRepo(t)
			from := repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin, "a.txt": "one\n"})
			repo.commit(map[string]string{".gitattributes": "* -diff\n", "a.txt": "two\n"})
			global := filepath.Join(t.TempDir(), "gitconfig")
			require.NoError(t, os.WriteFile(global, []byte(tc.config), 0o600))
			t.Setenv("GIT_CONFIG_GLOBAL", global)
			got, _ := inspectOn(t, repo, protocol.Inspect{From: &from})
			require.Nil(t, got.Error)
			assert.Contains(t, *got.Diff, "+two")
			assert.NotContains(t, *got.Diff, "MARKER")
		})
	}
}

func TestInspectNotUTF8(t *testing.T) {
	repo := gitRepo(t)
	a := repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin, "n.txt": "a \xff\xfe b\n"})
	repo.commit(map[string]string{"n.txt": "a \xff\xfe c\n"})
	got, _ := inspectOn(t, repo, protocol.Inspect{From: &a})
	require.Nil(t, got.Error)
	assert.Contains(t, *got.Diff, "\uFFFD")
}

func TestInspectErrors(t *testing.T) {
	repo := gitRepo(t)
	good := repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin})
	out := gitRepo(t)
	out.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin, "out": "link:../../x"})
	for _, tc := range []struct {
		name string
		m    protocol.Inspect
		want string
	}{
		{"a ref of an option", protocol.Inspect{Ref: new("-x")}, "the ref is not a branch, a tag or a commit"},
		{"an unknown ref", protocol.Inspect{Ref: new("nope")}, "the ref is not a branch, a tag or a commit"},
		{"a from the source lacks", protocol.Inspect{From: new(strings.Repeat("a", 40))}, "the source has no commit"},
		{"a tree of neither kind", protocol.Inspect{Ref: new(good), Path: new("nothing")}, "the commit has no folder nothing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := inspectOn(t, repo, tc.m)
			require.NotNil(t, got.Error)
			assert.Contains(t, *got.Error, tc.want)
			want := protocol.Inspected{ID: got.ID, Error: got.Error}
			same(t, got, want)
		})
	}
	t.Run("a link out of the tree", func(t *testing.T) {
		got, _ := inspectOn(t, out, protocol.Inspect{})
		require.NotNil(t, got.Error)
		assert.Contains(t, *got.Error, "leaves the tree")
	})
	t.Run("neither kind", func(t *testing.T) {
		r := gitRepo(t)
		r.commit(map[string]string{"x": "y"})
		got, _ := inspectOn(t, r, protocol.Inspect{})
		require.NotNil(t, got.Error)
		assert.Contains(t, *got.Error, "neither")
	})
}

// The error of an inspection reaches the core in a form that fits: valid
// UTF-8 of at most 4096 bytes, cut with …, and a name of the tree in it is at
// most 64 characters.
func TestInspectErrorFits(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files []string // the entries of the root, each "<mode> <content>\t<name>"
		want  string
	}{
		{"a long error", []string{"100644 " + longPlugin + "\t.claude-plugin/plugin.json"}, "…"},
		{"a long name", []string{"100644 {\"name\":\"" + strings.Repeat("A", 1000) + "\"}\t.claude-plugin/plugin.json"},
			`the name "` + strings.Repeat("A", 64) + `…" is not`},
		{"a name that is not UTF-8", []string{"100644 " + demoPlugin + "\t.claude-plugin/plugin.json", "120000 ../../x\t\xff"},
			"the link \uFFFD leaves the tree"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := gitRepo(t)
			var root, plugin []string
			for _, f := range tc.files {
				meta, name, _ := strings.Cut(f, "\t")
				mode, content, _ := strings.Cut(meta, " ")
				line := mode + " blob " + repo.gitIn(content, "hash-object", "-w", "--stdin") + "\t"
				if dir, base, ok := strings.Cut(name, "/"); ok && dir == ".claude-plugin" {
					plugin = append(plugin, line+base)
					continue
				}
				root = append(root, line+name)
			}
			if plugin != nil {
				root = append(root, "040000 tree "+repo.mktree(plugin...)+"\t.claude-plugin")
			}
			repo.commitTree(repo.mktree(root...))
			got, _ := inspectOn(t, repo, protocol.Inspect{})
			require.NotNil(t, got.Error)
			assert.LessOrEqual(t, len(*got.Error), 4096)
			assert.True(t, utf8.ValidString(*got.Error), "UTF-8")
			assert.Contains(t, *got.Error, tc.want)
			assert.NotContains(t, *got.Error, strings.Repeat("A", 65))
		})
	}
}

// inspectHead inspects the ref of repo on s, its HEAD for "", and gives the
// commit.
func inspectHead(t *testing.T, s *servo, repo *testRepo, ref string) (string, error) {
	t.Helper()
	m := protocol.Inspect{ID: uuid.NewV7(), Source: repo.url}
	if ref != "" {
		m.Ref = &ref
	}
	got, err := s.inspection(t.Context(), m)
	if err != nil {
		return "", err
	}
	return *got.Commit, nil
}

// An inspection with no ref takes the default branch of the source as it is
// at that time: the mirror follows a change of it, with any git.
func TestInspectFollowsTheDefaultBranch(t *testing.T) {
	repo := gitRepo(t)
	first := repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin})
	repo.git("checkout", "-q", "-b", "next")
	next := repo.commit(map[string]string{"a.txt": "a\n"})
	// A fetch of git 2.48 or later moves HEAD of a mirror by itself, unless
	// the config of the person says never; one of an older git never does.
	global := filepath.Join(t.TempDir(), "gitconfig")
	require.NoError(t, os.WriteFile(global, []byte("[fetch]\n\tfollowRemoteHEAD = never\n"), 0o600))
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	s := gitServo(t, repo.allowFile)
	for _, tc := range []struct{ branch, want string }{{"main", first}, {"next", next}} {
		repo.git("checkout", "-q", tc.branch)
		got, err := inspectHead(t, s, repo, "")
		require.NoError(t, err)
		assert.Equal(t, tc.want, got, tc.branch)
	}
}

// A branch that the source deleted is gone from the mirror at its next
// fetch, and the commit that it held stays for a pin.
func TestInspectPrunesARef(t *testing.T) {
	repo := gitRepo(t)
	repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin})
	repo.git("checkout", "-q", "-b", "gone")
	pinned := repo.commit(map[string]string{"a.txt": "a\n"})
	repo.git("checkout", "-q", "main")
	s := gitServo(t, repo.allowFile)
	got, err := inspectHead(t, s, repo, "gone")
	require.NoError(t, err)
	require.Equal(t, pinned, got)

	repo.git("branch", "-q", "-D", "gone")
	_, err = inspectHead(t, s, repo, "gone")
	require.EqualError(t, err, "the ref is not a branch, a tag or a commit")
	dir, err := repo.treeOf(s, pinned, "")
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(dir, "a.txt"))
}

// An inspection with no ref takes the greatest version tag, also an
// annotated one, and names it.
func TestInspectTakesTheLastRelease(t *testing.T) {
	repo := gitRepo(t)
	repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin})
	repo.tag("v1.2.0")
	ten := repo.commit(map[string]string{"a.txt": "a\n"})
	repo.git("tag", "-a", "-m", "a release", "v1.10.0")
	repo.commit(map[string]string{"b.txt": "b\n"})
	repo.tag("v1.9.0")
	repo.commit(map[string]string{"c.txt": "c\n"})
	repo.tag("nightly")
	repo.commit(map[string]string{"d.txt": "d\n"})
	got, _ := inspectOn(t, repo, protocol.Inspect{})
	require.Nil(t, got.Error)
	assert.Equal(t, &ten, got.Commit)
	assert.Equal(t, new("refs/tags/v1.10.0"), got.Ref)
}

func TestInspectWithNoReleaseTakesTheDefaultBranch(t *testing.T) {
	repo := gitRepo(t)
	head := repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin})
	repo.tag("nightly")
	got, _ := inspectOn(t, repo, protocol.Inspect{})
	require.Nil(t, got.Error)
	assert.Equal(t, &head, got.Commit)
	assert.Equal(t, new("refs/heads/main"), got.Ref)
}

// The greatest release whose tree holds the folder of the request is the
// one to take: a later one may have moved or dropped it.
func TestInspectTakesTheLastReleaseThatHoldsTheFolder(t *testing.T) {
	repo := gitRepo(t)
	one := repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin, "skills/pdf/SKILL.md": demoSkill})
	repo.tag("v1.0.0")
	repo.git("rm", "-r", "-q", "skills/pdf")
	repo.commit(map[string]string{"a.txt": "a\n"})
	repo.tag("v2.0.0")
	got, _ := inspectOn(t, repo, protocol.Inspect{Path: new("skills/pdf")})
	require.Nil(t, got.Error)
	assert.Equal(t, &one, got.Commit)
	assert.Equal(t, new("refs/tags/v1.0.0"), got.Ref)
}

// A release whose folder is a file, or a tag of a version that names no
// commit, is no release to take: the one below it is.
func TestInspectSkipsAReleaseItCannotRead(t *testing.T) {
	repo := gitRepo(t)
	one := repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin, "skills/pdf/SKILL.md": demoSkill})
	repo.tag("v1.0.0")
	repo.git("rm", "-r", "-q", "skills/pdf")
	repo.commit(map[string]string{"skills/pdf": "a file\n"})
	repo.tag("v2.0.0")
	repo.git("tag", "v3.0.0", repo.git("rev-parse", "HEAD^{tree}"))
	got, _ := inspectOn(t, repo, protocol.Inspect{Path: new("skills/pdf")})
	require.Nil(t, got.Error)
	assert.Equal(t, &one, got.Commit)
	assert.Equal(t, new("refs/tags/v1.0.0"), got.Ref)
	root := gitRepo(t)
	first := root.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin})
	root.tag("v1.0.0")
	root.git("tag", "v2.0.0", root.git("rev-parse", "HEAD^{tree}"))
	got, _ = inspectOn(t, root, protocol.Inspect{})
	require.Nil(t, got.Error)
	assert.Equal(t, &first, got.Commit)
	assert.Equal(t, new("refs/tags/v1.0.0"), got.Ref)
}

// The name of a folder goes to git as it is: a % is no verb of a format,
// and a name that ends in " tree" is no answer of git.
func TestInspectReleaseOfAFolderOfAnyName(t *testing.T) {
	repo := gitRepo(t)
	one := repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin, "skills/50%off/SKILL.md": demoSkill})
	repo.tag("v1.0.0")
	head := repo.commit(map[string]string{"skills/decision tree/SKILL.md": demoSkill})
	got, _ := inspectOn(t, repo, protocol.Inspect{Path: new("skills/50%off")})
	require.Nil(t, got.Error)
	assert.Equal(t, &one, got.Commit)
	got, _ = inspectOn(t, repo, protocol.Inspect{Path: new("skills/decision tree")})
	require.Nil(t, got.Error)
	assert.Equal(t, &head, got.Commit)
	assert.Equal(t, new("refs/heads/main"), got.Ref)
}

// A release from before the plugin or the skill came into its folder is
// no release to take: the default branch is.
func TestInspectSkipsAReleaseWithNoItem(t *testing.T) {
	repo := gitRepo(t)
	repo.commit(map[string]string{"README.md": "a tool\n", "skills/pdf/notes.txt": "notes\n"})
	repo.tag("v3.2.0")
	head := repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin, "skills/pdf/SKILL.md": demoSkill})
	for _, path := range []*string{nil, new("skills/pdf")} {
		got, _ := inspectOn(t, repo, protocol.Inspect{Path: path})
		require.Nil(t, got.Error)
		assert.Equal(t, &head, got.Commit)
		assert.Equal(t, new("refs/heads/main"), got.Ref)
	}
}

// The diff names its files as a/… and b/…, and quotes a name that is not
// ASCII, as the app reads them, also when the person's git config drops the
// prefixes and the quotes.
func TestInspectDiffKeepsItsForm(t *testing.T) {
	repo := gitRepo(t)
	t.Setenv("GIT_CONFIG_COUNT", "2")
	t.Setenv("GIT_CONFIG_KEY_0", "diff.noprefix")
	t.Setenv("GIT_CONFIG_VALUE_0", "true")
	t.Setenv("GIT_CONFIG_KEY_1", "core.quotePath")
	t.Setenv("GIT_CONFIG_VALUE_1", "false")
	a := repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin})
	b := repo.commit(map[string]string{"a.txt": "a\n", "\u0301x.sh": "x\n"})
	s := gitServo(t, repo.allowFile)
	got, err := s.inspection(t.Context(), protocol.Inspect{ID: uuid.NewV7(), Source: repo.url, Ref: &b, From: &a})
	require.NoError(t, err)
	require.NotNil(t, got.Diff)
	assert.True(t, strings.HasPrefix(*got.Diff, "diff --git a/a.txt b/a.txt\n"), *got.Diff)
	assert.Contains(t, *got.Diff, `diff --git "a/\314\201x.sh" "b/\314\201x.sh"`+"\n")
}

// A skill that came into a repository after its last release takes the
// default branch.
func TestInspectSkipsAReleaseWithoutTheFolder(t *testing.T) {
	repo := gitRepo(t)
	repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin})
	repo.tag("v1.0.0")
	head := repo.commit(map[string]string{"skills/pdf/SKILL.md": demoSkill})
	got, _ := inspectOn(t, repo, protocol.Inspect{Path: new("skills/pdf")})
	require.Nil(t, got.Error)
	assert.Equal(t, &head, got.Commit)
	assert.Equal(t, new("refs/heads/main"), got.Ref)
}

// The answer names a branch or a tag that the request named, and no other
// ref.
func TestInspectNamesItsRef(t *testing.T) {
	repo := gitRepo(t)
	first := repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin})
	repo.tag("v1.0.0")
	repo.git("update-ref", "refs/pull/1/head", first)
	repo.git("checkout", "-q", "-b", "next")
	repo.commit(map[string]string{"a.txt": "a\n"})
	repo.git("checkout", "-q", "main")
	s := gitServo(t, repo.allowFile)
	for ref, want := range map[string]*string{
		"v1.0.0": new("refs/tags/v1.0.0"), "next": new("refs/heads/next"),
		first: nil, "refs/pull/1/head": nil,
	} {
		got, err := s.inspection(t.Context(), protocol.Inspect{ID: uuid.NewV7(), Source: repo.url, Ref: &ref})
		require.NoError(t, err, ref)
		assert.Equal(t, want, got.Ref, ref)
	}
}

// A source whose HEAD is a commit of no branch, with no release, gives that
// commit and no ref.
func TestInspectOfADetachedHead(t *testing.T) {
	repo := gitRepo(t)
	repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin})
	repo.git("checkout", "-q", "--detach")
	head := repo.commit(map[string]string{"a.txt": "a\n"})
	got, _ := inspectOn(t, repo, protocol.Inspect{})
	require.Nil(t, got.Error)
	assert.Equal(t, &head, got.Commit)
	assert.Nil(t, got.Ref)
}

// ahead says whether the commit of the answer comes after from.
func TestInspectAhead(t *testing.T) {
	repo := gitRepo(t)
	a := repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin})
	b := repo.commit(map[string]string{"a.txt": "a\n"})
	repo.git("checkout", "-q", "-b", "side", a)
	c := repo.commit(map[string]string{"c.txt": "c\n"})
	repo.git("checkout", "-q", "main")
	s := gitServo(t, repo.allowFile)
	for _, tc := range []struct {
		ref, from string
		want      bool
	}{{b, a, true}, {a, b, false}, {a, a, false}, {c, b, false}, {b, c, false}} {
		got, err := s.inspection(t.Context(), protocol.Inspect{ID: uuid.NewV7(), Source: repo.url, Ref: &tc.ref, From: &tc.from})
		require.NoError(t, err)
		assert.Equal(t, &tc.want, got.Ahead, "%s from %s", tc.ref, tc.from)
	}
}

// The search for the last release reads no blob, and the diff from an older
// commit brings the blobs that it lacks in one fetch. Then the same
// inspection of the commit works with the source out of reach.
func TestInspectFetchesFewTimes(t *testing.T) {
	repo := gitRepo(t)
	from := repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin, "a.txt": "a one\n", "b.txt": "b one\n", "c.txt": "c\n"})
	repo.tag("v1.0.0")
	last := repo.commit(map[string]string{"a.txt": "a two\n", "b.txt": "b two\n"})
	repo.tag("v2.0.0")
	repo.git("rm", "-r", "-q", ".claude-plugin")
	repo.commit(map[string]string{"SKILL.md/d.txt": "a folder of the name\n"})
	repo.tag("v3.0.0")
	s := gitServo(t, repo.allowFile)
	m, err := s.mirror(t.Context(), repo.url, false)
	require.NoError(t, err)
	tag, err := s.lastRelease(t.Context(), m, "")
	require.NoError(t, err)
	assert.Equal(t, "v2.0.0", tag)
	assert.Equal(t, 1, packsOf(t, s, repo.url), "the clone alone")

	inspect := func(ref *string) {
		t.Helper()
		got, err := s.inspection(t.Context(), protocol.Inspect{ID: uuid.NewV7(), Source: repo.url, Ref: ref, From: &from})
		require.NoError(t, err)
		assert.Equal(t, last, *got.Commit)
		for _, line := range []string{"-a one", "+a two", "-b one", "+b two"} {
			assert.Contains(t, *got.Diff, line+"\n")
		}
		assert.NotContains(t, *got.Diff, "c.txt")
		assert.True(t, *got.Ahead)
		assert.Equal(t, 3, packsOf(t, s, repo.url), "the clone, the tree and the diff")
	}
	inspect(nil)
	repo.goAway()
	inspect(&last)
}

// The diff of a folder holds that folder alone, also when its name is a
// pattern of git that names another folder too, whose blobs stay in the
// source.
func TestInspectDiffOfAFolderNamedAsAPattern(t *testing.T) {
	repo := gitRepo(t)
	from := repo.commit(map[string]string{"a*/SKILL.md": demoSkill, "another/b.txt": "b one\n"})
	last := repo.commit(map[string]string{"a*/SKILL.md": demoSkill + "two\n", "another/b.txt": "b two\n"})
	s := gitServo(t, repo.allowFile)
	got, err := s.inspection(t.Context(), protocol.Inspect{ID: uuid.NewV7(), Source: repo.url, Path: new("a*"), From: &from})
	require.NoError(t, err)
	assert.Contains(t, *got.Diff, "+two\n")
	assert.NotContains(t, *got.Diff, "another")
	for _, commit := range []string{from, last} {
		assert.Equal(t, 1, missingIn(t, s, repo.url, commit), "the blob of the other folder")
	}
}

// The greatest release wins, whichever of the two kinds of item it holds.
// The file of a skill can be a link, as git keeps it in a blob, and not a
// submodule.
func TestInspectReleaseOfASkillFile(t *testing.T) {
	for _, tc := range []struct{ name, entry, want string }{
		{"a skill after a plugin", "100644 blob BLOB\tSKILL.md", "v2.0.0"},
		{"a link", "120000 blob BLOB\tSKILL.md", "v2.0.0"},
		{"a submodule", "160000 commit " + strings.Repeat("ab", 20) + "\tSKILL.md", "v1.0.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := gitRepo(t)
			repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin})
			repo.tag("v1.0.0")
			blob := repo.gitIn("skill.txt", "hash-object", "-w", "--stdin")
			repo.git("tag", "v2.0.0", repo.commitTree(repo.mktree(strings.Replace(tc.entry, "BLOB", blob, 1))))
			s := gitServo(t, repo.allowFile)
			m, err := s.mirror(t.Context(), repo.url, false)
			require.NoError(t, err)
			tag, err := s.lastRelease(t.Context(), m, "")
			require.NoError(t, err)
			assert.Equal(t, tc.want, tag)
		})
	}
}

// The search for the last release works in a repository of SHA-256 too, whose
// empty tree has an id of its own.
func TestInspectOfASHA256Repository(t *testing.T) {
	repo := gitRepo(t)
	require.NoError(t, os.RemoveAll(filepath.Join(repo.dir, ".git")))
	repo.git("init", "-q", "-b", "main", "--object-format=sha256")
	repo.git("config", "uploadpack.allowFilter", "true")
	first := repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin})
	repo.tag("v1.0.0")
	repo.commit(map[string]string{"a.txt": "a\n"})
	got, err := inspectHead(t, gitServo(t, repo.allowFile), repo, "")
	require.NoError(t, err)
	assert.Len(t, got, 64)
	assert.Equal(t, first, got)
}

// A from that the mirror lacks, with the source out of reach, gives the
// error of git: the source may hold it.
func TestInspectFromWithTheSourceOutOfReach(t *testing.T) {
	repo := gitRepo(t)
	pinned := repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin})
	s := gitServo(t, repo.allowFile)
	_, err := inspectHead(t, s, repo, "")
	require.NoError(t, err)
	repo.goAway()
	from := strings.Repeat("ab", 20)
	_, err = s.inspection(t.Context(), protocol.Inspect{ID: uuid.NewV7(), Source: repo.url, Ref: &pinned, From: &from})
	require.ErrorContains(t, err, "git ls-remote: ")
}

// The fifth of five inspections at once waits for a place, and its wait ends
// with its context.
func TestInspectionWaitsPastTheLimit(t *testing.T) {
	s := newTestServo(t, Config{Dir: t.TempDir()})
	// With no git transport, an inspection that runs fails at once.
	s.git.allow = "none"
	synctest.Test(t, func(t *testing.T) {
		// The channel of the bubble: a wait on it is durable.
		s.inspections = make(chan struct{}, maxInspections)
		for range maxInspections {
			s.inspections <- struct{}{}
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() {
			_, err := s.inspection(ctx, protocol.Inspect{ID: uuid.NewV7(), Source: "https://example.com/demo.git"})
			done <- err
		}()
		synctest.Wait()
		assert.Empty(t, done, "the fifth inspection runs")
		cancel()
		require.ErrorIs(t, <-done, context.Canceled)
	})
}

func TestHelloNamesItsHarnesses(t *testing.T) {
	f := listen(t)
	startServo(t, Config{Core: f.sock})
	_, h := f.accept()
	require.NotNil(t, h.Extensions)
	assert.Equal(t, []string{"claude"}, *h.Extensions)
}
