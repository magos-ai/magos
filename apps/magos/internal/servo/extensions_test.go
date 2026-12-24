package servo

import (
	"bytes"
	"cmp"
	"compress/zlib"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// treeOf writes the tree of the folder path of commit in the repository, the
// whole commit for an empty path, into a new folder of s, as a session does,
// and gives the path of that folder.
func (r *testRepo) treeOf(s *servo, commit, path string) (string, error) {
	r.t.Helper()
	dir := filepath.Join(r.t.TempDir(), "tree")
	unlock, err := s.lockSource(r.t.Context(), r.url)
	require.NoError(r.t, err)
	defer unlock()
	m, err := s.commitIn(r.t.Context(), r.url, commit)
	if err != nil {
		return dir, err
	}
	return dir, s.writeTree(r.t.Context(), m, protocol.Extension{Source: r.url, Commit: commit, Path: new(path)}, dir)
}

// modesIn gives the mode of each name in dir, by its path in dir.
func modesIn(t *testing.T, dir string) map[string]os.FileMode {
	t.Helper()
	modes := map[string]os.FileMode{}
	require.NoError(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		require.NoError(t, err)
		info, err := d.Info()
		require.NoError(t, err)
		rel, err := filepath.Rel(dir, path)
		require.NoError(t, err)
		modes[rel] = info.Mode()
		return nil
	}))
	return modes
}

// The tree of a folder of a commit holds that folder alone, with no .git,
// and only the person can open it. A commit that the mirror lacks comes with
// a fetch.
func TestTreeOfACommit(t *testing.T) {
	repo := gitRepo(t)
	first := repo.commit(map[string]string{
		"plugin/.claude-plugin/plugin.json": `{"name":"demo"}`,
		"plugin/run.sh":                     "#!/bin/sh\n",
		"README.md":                         "# demo\n",
	}, "plugin/run.sh")
	s := gitServo(t, repo.allowFile)
	dir, err := repo.treeOf(s, first, "plugin")
	require.NoError(t, err)
	assert.Equal(t, map[string]os.FileMode{
		".":                          fs.ModeDir | 0o700,
		".claude-plugin":             fs.ModeDir | 0o700,
		".claude-plugin/plugin.json": 0o600,
		"run.sh":                     0o700,
	}, modesIn(t, dir))

	second := repo.commit(map[string]string{"plugin/run.sh": "#!/bin/sh\necho two\n"})
	dir, err = repo.treeOf(s, second, "plugin")
	require.NoError(t, err)
	b, err := os.ReadFile(filepath.Join(dir, "run.sh"))
	require.NoError(t, err)
	assert.Equal(t, "#!/bin/sh\necho two\n", string(b))
}

// A replace ref of the source changes no pinned commit: the mirror fetches
// refs/replace too, and git reads the commit as it is.
func TestTreeOfAReplacedCommit(t *testing.T) {
	repo := gitRepo(t)
	first := repo.commit(map[string]string{"a.txt": "one\n"})
	second := repo.commit(map[string]string{"a.txt": "two\n"})
	repo.git("replace", first, second)
	dir, err := repo.treeOf(gitServo(t, repo.allowFile), first, "")
	require.NoError(t, err)
	b, err := os.ReadFile(filepath.Join(dir, "a.txt"))
	require.NoError(t, err)
	assert.Equal(t, "one\n", string(b))
}

// The tree holds the blobs of the commit byte for byte: no attribute of
// the tree drops a file, fills a placeholder or changes an end of line.
func TestTreeIgnoresAttributes(t *testing.T) {
	repo := gitRepo(t)
	files := map[string]string{
		".gitattributes": "subst.txt export-subst\nignored.txt export-ignore\ncrlf.txt text eol=crlf\nident.txt ident\n",
		"subst.txt":      "commit $Format:%H$\n",
		"ignored.txt":    "kept\n",
		"crlf.txt":       "one\ntwo\n",
		"ident.txt":      "$Id$\n",
	}
	commit := repo.commit(files)
	dir, err := repo.treeOf(gitServo(t, repo.allowFile), commit, "")
	require.NoError(t, err)
	for name, want := range files {
		b, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err, name)
		assert.Equal(t, want, string(b), name)
	}
}

// A link out of the tree, also through a link before it, an id of an object
// that is no commit, a commit that the source lacks and a path that is no
// folder each fail, and leave no tree.
func TestTreeRefuses(t *testing.T) {
	repo := gitRepo(t)
	base := repo.commit(map[string]string{"plugin/a.txt": "a\n", "README.md": "# demo\n"})
	tree := repo.git("rev-parse", "HEAD^{tree}")
	s := gitServo(t, repo.allowFile)
	for _, tc := range []struct{ name, commit, path, want string }{
		{"an id of a tree", tree, "", tree + " is not a commit"},
		{"a commit that the source lacks", strings.Repeat("ab", 20), "", "the source has no commit"},
		{"a missing path", base, "missing", "the commit has no folder missing"},
		{"a path of a file", base, "README.md", "the commit has no folder README.md"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, err := repo.treeOf(s, tc.commit, tc.path)
			require.ErrorContains(t, err, tc.want)
			assert.NoDirExists(t, dir)
		})
	}
	// Each link has a repository of its own: a tree stops at its first bad
	// link.
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"a link out of the tree", map[string]string{"evil": "link:../../outside"}, "the link evil leaves the tree"},
		{"a link through a link", map[string]string{"a/l": "link:..", "x": "link:a/l/.."}, "the link x leaves the tree"},
		{"a link through two links", map[string]string{"a/l": "link:..", "c/m": "link:../a/l", "y": "link:c/m/.."}, "the link y leaves the tree"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := gitRepo(t)
			commit := repo.commit(tc.files)
			dir, err := repo.treeOf(gitServo(t, repo.allowFile), commit, "")
			require.ErrorContains(t, err, tc.want)
			assert.NoDirExists(t, dir)
		})
	}
}

// A tree that holds .git, in any case or with a code point that HFS+ drops,
// is refused, and leaves no tree: a .git/config can name a command that
// each git in that folder runs.
func TestTreeRefusesDotGit(t *testing.T) {
	for _, tc := range []struct{ name, path, item string }{
		{"a .git at the root", ".git", ""},
		{"a .GIT in a folder", "a/.GIT", ""},
		{"a .git with a code point that HFS+ drops", ".g\u200cit", ""},
		{"an item in a .Git", "a/.Git", "a/.Git"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := gitRepo(t)
			blob := repo.gitIn("[core]\n\tbare = false\n", "hash-object", "-w", "--stdin")
			tree := repo.mktree("100644 blob " + blob + "\tconfig")
			for _, part := range slices.Backward(strings.Split(tc.path, "/")) {
				tree = repo.mktree("040000 tree " + tree + "\t" + part)
			}
			dir, err := repo.treeOf(gitServo(t, repo.allowFile), repo.commitTree(tree), tc.item)
			require.ErrorContains(t, err, "the tree holds .git at "+tc.path)
			assert.NoDirExists(t, dir)
		})
	}
}

// A folder that git takes for a repository, the root too, is refused, and
// leaves no tree: a git that runs in that folder, or below it, runs the
// commands of its config. Git takes a folder with a HEAD and objects and
// refs, of any kind, or a HEAD and a commondir, which names the folder of
// objects and refs.
func TestTreeRefusesARepository(t *testing.T) {
	for _, tc := range []struct {
		name, folder string
		marks        []string // the entries of the folder, with %[1]s for a blob and %[2]s for a tree
	}{
		{"a repository at the root", "", []string{"100644 blob %[1]s\tHEAD", "040000 tree %[2]s\tobjects", "040000 tree %[2]s\trefs"}},
		{"names in another case", "a", []string{"100644 blob %[1]s\thead", "040000 tree %[2]s\tOBJECTS", "040000 tree %[2]s\tRefs"}},
		{"a HEAD with a commondir", "b", []string{"100644 blob %[1]s\tHEAD", "100644 blob %[1]s\tcommondir"}},
		{"objects and refs that are files", "c", []string{"100644 blob %[1]s\tHEAD", "100755 blob %[1]s\tobjects", "100644 blob %[1]s\trefs"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := gitRepo(t)
			blob := repo.gitIn("ref: refs/heads/main\n", "hash-object", "-w", "--stdin")
			inner := repo.mktree("100644 blob " + blob + "\tkeep")
			lines := make([]string, len(tc.marks))
			for i, m := range tc.marks {
				lines[i] = fmt.Sprintf(m, blob, inner)
			}
			tree := repo.mktree(lines...)
			if tc.folder != "" {
				tree = repo.mktree("040000 tree " + tree + "\t" + tc.folder)
			}
			dir, err := repo.treeOf(gitServo(t, repo.allowFile), repo.commitTree(tree), "")
			require.ErrorContains(t, err, "the tree holds a git repository at "+cmp.Or(tc.folder, "."))
			assert.NoDirExists(t, dir)
		})
	}
}

// bomb commits on main a tree of depth levels of width folders, which all
// share one tree, over width copies of blob: width^depth files from depth
// trees. It gives the id of the commit.
func (r *testRepo) bomb(blob string, width, depth int) string {
	r.t.Helper()
	id := r.gitIn(blob, "hash-object", "-w", "--stdin")
	entry := "100644 blob %s\tf%d"
	for range depth {
		lines := make([]string, width)
		for i := range lines {
			lines[i] = fmt.Sprintf(entry, id, i)
		}
		id = r.mktree(lines...)
		entry = "040000 tree %s\td%d"
	}
	return r.commitTree(id)
}

// A tree past its count of entries or its size of files is refused, and
// leaves no tree; a tree at its limits is written. Past the count of
// entries, the Servo fetches no blob.
func TestTreeLimits(t *testing.T) {
	for _, tc := range []struct {
		name         string
		blob         string
		width, depth int
		entries      int // the limit of entries of the Servo, 0 for its own
		packs        int // the packs of the mirror after the read: 1 with no fetch of blobs
		want         string
	}{
		{"more entries than the limit", "x\n", 10, 3, 1109, 1, "the tree has more than 1109 entries"},
		{"more bytes than the limit", strings.Repeat("x", 1<<20), 33, 2, 0, 2, "the tree has more than 1 GiB of files"},
		{"a tree at its limits", "x\n", 10, 3, 1110, 2, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := gitRepo(t)
			commit := repo.bomb(tc.blob, tc.width, tc.depth)
			s := gitServo(t, repo.allowFile)
			if tc.entries != 0 {
				s.treeEntries = tc.entries
			}
			dir, err := repo.treeOf(s, commit, "")
			assert.Equal(t, tc.packs, packsOf(t, s, repo.url))
			if tc.want == "" {
				require.NoError(t, err)
				assert.FileExists(t, filepath.Join(dir, "d9", "d9", "f9"))
				return
			}
			require.ErrorContains(t, err, tc.want)
			assert.NoDirExists(t, dir)
		})
	}
}

// A person's config that takes a bare repository only by --git-dir stops no
// run of git in a mirror.
func TestTreeWithExplicitBareRepositories(t *testing.T) {
	repo := gitRepo(t)
	commit := repo.commit(map[string]string{"plugin/a.txt": "a\n"})
	global := filepath.Join(t.TempDir(), "gitconfig")
	require.NoError(t, os.WriteFile(global, []byte("[safe]\n\tbareRepository = explicit\n"), 0o600))
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	dir, err := repo.treeOf(gitServo(t, repo.allowFile), commit, "plugin")
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(dir, "a.txt"))
}

// A tree that git does not write is refused too: a name out of the tree,
// an entry under a link, as a link that a link before it would carry out of
// the tree, an entry of another mode, and an entry too long to hold in
// memory as it comes.
func TestFillRefuses(t *testing.T) {
	for _, tc := range []struct {
		name    string
		entries []treeEntry // the mode, the content of a file or a link, and the name
		want    string
	}{
		{"a name out of the tree", []treeEntry{{modeFile, "x", "../x"}}, "the name ../x leaves the tree"},
		{"an absolute name", []treeEntry{{modeFile, "x", "/x"}}, "the name /x leaves the tree"},
		{"an absolute link", []treeEntry{{modeLink, "/etc", "l"}}, "the link l leaves the tree"},
		{"an entry under a link", []treeEntry{
			{modeFolder, "", "a"},
			{modeLink, "..", "a/b"},
			{modeLink, "..", "a/b/x"},
		}, "a/b/x is in no folder of the tree"},
		{"an entry with no folder", []treeEntry{{modeFile, "x", "a/x"}}, "a/x is in no folder of the tree"},
		{"an entry of another mode", []treeEntry{{"100600", "x", "h"}}, "h is no file, folder or link"},
		{"two files of one name", []treeEntry{{modeFile, "x", "f"}, {modeFile, "x", "f"}}, "write f"},
		{"a link that is too long", []treeEntry{{modeLink, strings.Repeat("a", maxLink+1), "l"}}, "the link l is longer than 4096 bytes"},
		{"an entry that is too long", []treeEntry{{modeFile, "x", strings.Repeat("a", maxEntry)}}, "an entry of the tree is longer than"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			list, blobs := lsTree(tc.entries)
			parent := t.TempDir()
			dir := filepath.Join(parent, "tree")
			require.NoError(t, os.Mkdir(dir, 0o700))
			root, err := os.OpenRoot(dir)
			require.NoError(t, err)
			defer root.Close()
			entries, err := listTree(strings.NewReader(list), maxTreeEntries)
			var got []treeEntry
			if err == nil {
				got, err = makeFolders(t.Context(), root, entries)
			}
			if err == nil {
				err = writeBlobs(t.Context(), root, got, strings.NewReader(blobs))
			}
			require.ErrorContains(t, err, tc.want)
			assert.Equal(t, []string{"tree"}, namesIn(t, parent), "a name out of the tree")
		})
	}
}

// lsTree gives the list of ls-tree -r -t -z --long and the blobs of
// cat-file --batch, as git would give them for entries: the mode, the
// content of a file or a link, and the name of each.
func lsTree(entries []treeEntry) (string, string) {
	var list, blobs strings.Builder
	for i, e := range entries {
		id := fmt.Sprintf("%040x", i)
		kind, size := "tree", "-"
		if e.mode != modeFolder {
			kind, size = "blob", strconv.Itoa(len(e.id))
			fmt.Fprintf(&blobs, "%s blob %d\n%s\n", id, len(e.id), e.id)
		}
		fmt.Fprintf(&list, "%s %s %s %7s\t%s\x00", e.mode, kind, id, size, e.name)
	}
	return list.String(), blobs.String()
}

// deepPath gives the entries of a file whose path has n parts, in n-1
// folders, each in the one before it.
func deepPath(n int) []treeEntry {
	entries := make([]treeEntry, 0, n)
	for i := 1; i < n; i++ {
		entries = append(entries, treeEntry{modeFolder, "", strings.Repeat("a/", i-1) + "a"})
	}
	return append(entries, treeEntry{modeFile, "x", strings.Repeat("a/", n-1) + "f"})
}

// rootFiles gives the entries of n files at the root, with names of size
// bytes.
func rootFiles(n, size int) []treeEntry {
	entries := make([]treeEntry, n)
	for i := range entries {
		entries[i] = treeEntry{modeFile, "x", fmt.Sprintf("%0*d", size, i)}
	}
	return entries
}

// A path of more than 64 parts or of more than 1024 bytes, and more than
// 16 MiB of names, are refused as the list comes: each folder of a deep path
// costs each write and each removal below it. A list at these limits passes.
func TestListTreeLimits(t *testing.T) {
	for _, tc := range []struct {
		name    string
		entries []treeEntry
		want    string // "" for a list that passes
	}{
		{"a path of 64 parts", deepPath(64), ""},
		{"a path of 65 parts", deepPath(65), "the tree has a path deeper than 64 folders"},
		{"a path of 1024 bytes", rootFiles(1, 1024), ""},
		{"a path of 1025 bytes", rootFiles(1, 1025), "the tree has a path longer than 1024 bytes"},
		{"16 MiB of names", rootFiles(16384, 1024), ""},
		{"more than 16 MiB of names", rootFiles(16385, 1024), "the tree has more than 16 MiB of names"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			list, _ := lsTree(tc.entries)
			got, err := listTree(strings.NewReader(list), maxTreeEntries)
			if tc.want != "" {
				require.ErrorContains(t, err, tc.want)
				return
			}
			require.NoError(t, err)
			assert.Len(t, got, len(tc.entries))
		})
	}
}

// The write of the folders of a tree ends with its context: it runs after
// git, out of the limit of git.
func TestMakeFoldersEndsWithItsContext(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	require.NoError(t, err)
	defer root.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = makeFolders(ctx, root, deepPath(3))
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, namesIn(t, dir))
}

// A stop ends the check of the links of a tree.
func TestCheckLinksEndsWithItsContext(t *testing.T) {
	root, err := os.OpenRoot(linkTree(t, map[string]string{"a": ""}, "a", []string{"b"}))
	require.NoError(t, err)
	defer root.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, checkLinks(ctx, root, []string{"b"}), context.Canceled)
}

// The wait for the lock of a source ends with its context.
func TestLockSourceEndsWithItsContext(t *testing.T) {
	s := &servo{mirrorLocks: map[string]chan struct{}{}}
	const source = "https://example.com/demo.git"
	unlock, err := s.lockSource(t.Context(), source)
	require.NoError(t, err)
	defer unlock()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := s.lockSource(ctx, source)
		done <- err
	}()
	cancel()
	require.ErrorIs(t, <-done, context.Canceled)
}

// readOnlyFolder makes the folder dir with a file in it, and takes away its
// write access, as a Go module cache has none.
func readOnlyFolder(t *testing.T, dir string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "f"), nil, 0o600))
	require.NoError(t, os.Chmod(dir, 0o555))
	// A removal that fails leaves dir, which the cleanup of t.TempDir cannot
	// empty.
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
}

// namesIn gives the names in the folder dir.
func namesIn(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// The mirror of a source keeps each object: git runs no gc of its own in it.
func TestMirrorSettings(t *testing.T) {
	repo := gitRepo(t)
	repo.commit(map[string]string{"README.md": "# demo\n"})
	s := gitServo(t, repo.allowFile)
	m, err := s.mirror(t.Context(), repo.url, false)
	require.NoError(t, err)
	assert.Equal(t, s.extensionsPath("sources"), filepath.Dir(m))
	assert.Regexp(t, `^[0-9a-f]{64}\.git$`, filepath.Base(m))
	got, err := s.git.output(t.Context(), m, "config", "gc.auto")
	require.NoError(t, err)
	assert.Equal(t, "0", got)
}

// The config of the person can give the remote of a clone another name: the
// fetches of a mirror still find its source.
func TestMirrorNamesItsRemote(t *testing.T) {
	repo := gitRepo(t)
	first := repo.commit(map[string]string{"a.txt": "a\n"})
	global := filepath.Join(t.TempDir(), "gitconfig")
	require.NoError(t, os.WriteFile(global, []byte("[clone]\n\tdefaultRemoteName = other\n"), 0o600))
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	s := gitServo(t, repo.allowFile)
	_, err := repo.treeOf(s, first, "")
	require.NoError(t, err)
	second := repo.commit(map[string]string{"a.txt": "b\n"})
	_, err = repo.treeOf(s, second, "")
	require.NoError(t, err)
}

// Nor does a fetch start the maintenance of git in a mirror, whatever the
// config of the person says: git 2.54 runs its geometric strategy also with
// gc.auto=0, and it drops a commit with no ref after 2 weeks.
func TestMirrorKeepsItsPacks(t *testing.T) {
	repo := gitRepo(t)
	repo.git("config", "uploadpack.allowFilter", "false")
	first := repo.commit(map[string]string{"a.txt": "a\n"})
	repo.commit(map[string]string{"b.txt": "b\n"})
	global := filepath.Join(t.TempDir(), "gitconfig")
	require.NoError(t, os.WriteFile(global, []byte("[fetch]\n\tunpackLimit = 1\n"+
		"[maintenance]\n\tauto = true\n\tautoDetach = false\n\tstrategy = geometric\n"+
		"[maintenance \"geometric-repack\"]\n\tauto = -1\n"), 0o600))
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	s := gitServo(t, repo.allowFile)
	_, err := s.mirror(t.Context(), repo.url, false)
	require.NoError(t, err)
	repo.git("reset", "-q", "--hard", first)
	repo.commit(map[string]string{"c.txt": "c\n"})
	_, err = s.mirror(t.Context(), repo.url, true)
	require.NoError(t, err)
	assert.Equal(t, 2, packsOf(t, s, repo.url), "the clone and the fetch")
	cruft, err := filepath.Glob(filepath.Join(mirrorPath(s, repo.url), "objects", "pack", "*.mtimes"))
	require.NoError(t, err)
	assert.Empty(t, cruft, "a pack of objects to drop")
}

// A first clone moves into its place only when git ends: while git runs, the
// mirror does not exist, so a Servo that is killed in a clone leaves no
// mirror with no source. A clone that stops leaves nothing.
func TestMirrorClonesWhole(t *testing.T) {
	gitRepo(t)
	started := filepath.Join(t.TempDir(), "started")
	t.Setenv("GIT_SSH_COMMAND", fakeShell(t, "touch "+started+"\nexec sleep 30"))
	t.Setenv("GIT_SSH_VARIANT", "simple")
	s := gitServo(t)
	const source = "ssh://example.com/demo.git"
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := s.mirror(ctx, source, false)
		done <- err
	}()
	require.Eventually(t, func() bool { _, err := os.Stat(started); return err == nil },
		waitLimit, 10*time.Millisecond, "the ssh of git starts")
	assert.NoDirExists(t, mirrorPath(s, source))
	assert.Len(t, namesIn(t, s.extensionsPath("sources")), 1, "the clone")
	cancel()
	require.ErrorIs(t, <-done, context.Canceled)
	assert.Empty(t, namesIn(t, s.extensionsPath("sources")))
}

// Two callers that need a new source at once get one mirror.
func TestMirrorOnceForTwoCallers(t *testing.T) {
	repo := gitRepo(t)
	sha := repo.commit(map[string]string{"README.md": "# demo\n"})
	s := gitServo(t, repo.allowFile)
	var wg sync.WaitGroup
	mirrors := make([]string, 2)
	errs := make([]error, 2)
	for i := range 2 {
		wg.Go(func() {
			unlock, err := s.lockSource(t.Context(), repo.url)
			if err != nil {
				errs[i] = err
				return
			}
			defer unlock()
			mirrors[i], errs[i] = s.commitIn(t.Context(), repo.url, sha)
		})
	}
	wg.Wait()
	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	assert.Equal(t, mirrors[0], mirrors[1])
}

// A link in the place of a tree goes alone: the folder that it points to
// keeps its files and its modes.
func TestRemoveTreeOfALink(t *testing.T) {
	target := t.TempDir()
	ro := filepath.Join(target, "ro")
	readOnlyFolder(t, ro)
	link := filepath.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink(target, link))
	require.NoError(t, removeTree(link))
	_, err := os.Lstat(link)
	require.ErrorIs(t, err, fs.ErrNotExist)
	info, err := os.Stat(ro)
	require.NoError(t, err)
	assert.Equal(t, fs.ModeDir|0o555, info.Mode())
	assert.FileExists(t, filepath.Join(ro, "f"))
}

// A start removes the trees and the clones of sources that a Servo that was
// killed left, also a folder in them that the person cannot write, and keeps
// the mirrors.
func TestSweepAtStart(t *testing.T) {
	dir := t.TempDir()
	ext := filepath.Join(dir, "extensions")
	for _, p := range []string{"sessions/x/ro", "inspect/y", "sources/z", "sources/" + tempPrefix + "x"} {
		require.NoError(t, os.MkdirAll(filepath.Join(ext, p), 0o700))
	}
	readOnlyFolder(t, filepath.Join(ext, "sessions", "x", "ro"))
	newTestServo(t, Config{Dir: dir})
	assert.NoDirExists(t, filepath.Join(ext, "sessions", "x"))
	assert.NoDirExists(t, filepath.Join(ext, "inspect", "y"))
	assert.DirExists(t, filepath.Join(ext, "sources", "z"))
	assert.NoDirExists(t, filepath.Join(ext, "sources", tempPrefix+"x"), "a clone that did not end")
	for _, p := range []string{"sources", "sessions", "inspect"} {
		info, err := os.Stat(filepath.Join(ext, p))
		require.NoError(t, err)
		assert.Equal(t, fs.ModeDir|0o700, info.Mode(), p)
	}
}

// mirrorPath gives the path of the mirror of source in the data folder of s.
func mirrorPath(s *servo, source string) string {
	key := sha256.Sum256([]byte(source))
	return s.extensionsPath("sources", hex.EncodeToString(key[:])+".git")
}

// packsOf gives the count of the packs in the mirror of source: the clone
// makes one, and each fetch of blobs makes one more, also a fetch that git
// starts by itself for one missing blob.
func packsOf(t *testing.T, s *servo, source string) int {
	t.Helper()
	packs, err := filepath.Glob(filepath.Join(mirrorPath(s, source), "objects", "pack", "*.pack"))
	require.NoError(t, err)
	return len(packs)
}

// missingIn gives the count of the blobs of commit that the mirror of source
// lacks.
func missingIn(t *testing.T, s *servo, source, commit string) int {
	t.Helper()
	out, err := s.git.output(t.Context(), mirrorPath(s, source), "rev-list", "--objects", "--missing=print", "--no-walk", commit)
	require.NoError(t, err)
	return strings.Count("\n"+out, "\n?")
}

// goAway takes the source out of reach.
func (r *testRepo) goAway() {
	r.t.Helper()
	require.NoError(r.t, os.Rename(r.dir, r.dir+"-gone"))
}

// A new mirror holds no blob. The read of a tree brings its blobs in one
// fetch, and only the ones of its folder; the next read of the same commit
// makes no fetch, so it works with the source out of reach. The source has a
// bitmap of its pack, as the servers of git hosts: such a server takes a
// commit that the mirror names as one with all its blobs, and leaves them
// out.
func TestTreeFetchesItsBlobsOnce(t *testing.T) {
	repo := gitRepo(t)
	commit := repo.commit(map[string]string{
		"plugin/a.txt": "a\n", "plugin/b.txt": "b\n", "plugin/c/d.txt": "d\n",
		"other/e.txt": "e\n", "f.txt": "f\n",
	})
	repo.git("repack", "-adbq")
	s := gitServo(t, repo.allowFile)
	_, err := s.mirror(t.Context(), repo.url, false)
	require.NoError(t, err)
	assert.Equal(t, 5, missingIn(t, s, repo.url, commit), "the blobs that a new mirror lacks")
	assert.Equal(t, 1, packsOf(t, s, repo.url))

	_, err = repo.treeOf(s, commit, "plugin")
	require.NoError(t, err)
	assert.Equal(t, 2, missingIn(t, s, repo.url, commit), "the blobs out of the folder")
	assert.Equal(t, 2, packsOf(t, s, repo.url), "one fetch for the three blobs")

	_, err = repo.treeOf(s, commit, "")
	require.NoError(t, err)
	assert.Equal(t, 3, packsOf(t, s, repo.url), "one fetch for the two others")

	repo.goAway()
	for path, file := range map[string]string{"plugin": "a.txt", "": "plugin/a.txt"} {
		dir, err := repo.treeOf(s, commit, path)
		require.NoError(t, err)
		assert.FileExists(t, filepath.Join(dir, file))
	}
	assert.Equal(t, 3, packsOf(t, s, repo.url))
}

// A mirror that holds each blob needs no fetch of blobs: the one of a source
// that serves no filter, and one that a Servo of before the filter cloned,
// which also takes a new commit with its blobs.
func TestTreeOfAFullMirror(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*testRepo, *servo)
	}{
		{"a source with no filter", func(r *testRepo, _ *servo) { r.git("config", "uploadpack.allowFilter", "false") }},
		{"a mirror from before the filter", func(r *testRepo, s *servo) {
			r.git("clone", "-q", "--mirror", "--config", "gc.auto=0", "--", r.url, mirrorPath(s, r.url))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := gitRepo(t)
			first := repo.commit(map[string]string{"plugin/a.txt": "one\n", "b.txt": "b\n"})
			s := gitServo(t, repo.allowFile)
			tc.setup(repo, s)
			_, err := repo.treeOf(s, first, "plugin")
			require.NoError(t, err)
			assert.Equal(t, 0, missingIn(t, s, repo.url, first))
			assert.Equal(t, 1, packsOf(t, s, repo.url), "the clone alone")

			second := repo.commit(map[string]string{"plugin/a.txt": "two\n"})
			_, err = s.mirror(t.Context(), repo.url, true)
			require.NoError(t, err)
			assert.Equal(t, 0, missingIn(t, s, repo.url, second))
			repo.goAway()
			for commit, want := range map[string]string{first: "one\n", second: "two\n"} {
				dir, err := repo.treeOf(s, commit, "")
				require.NoError(t, err)
				b, err := os.ReadFile(filepath.Join(dir, "plugin", "a.txt"))
				require.NoError(t, err)
				assert.Equal(t, want, string(b))
			}
		})
	}
}

// A submodule is a commit of another repository: it makes an empty folder,
// and the fetch of the blobs does not ask the source for it.
func TestTreeWithASubmodule(t *testing.T) {
	repo := gitRepo(t)
	blob := repo.gitIn("a\n", "hash-object", "-w", "--stdin")
	commit := repo.commitTree(repo.mktree("100644 blob "+blob+"\ta.txt", "160000 commit "+strings.Repeat("ab", 20)+"\tsub"))
	s := gitServo(t, repo.allowFile)
	dir, err := repo.treeOf(s, commit, "")
	require.NoError(t, err)
	assert.Equal(t, map[string]os.FileMode{".": fs.ModeDir | 0o700, "a.txt": 0o600, "sub": fs.ModeDir | 0o700}, modesIn(t, dir))
	assert.Equal(t, 2, packsOf(t, s, repo.url))
}

// A commit that no ref of the source reaches is no commit of the source,
// though a server gives it by its id: git does not fetch it by itself.
func TestTreeOfACommitWithNoRef(t *testing.T) {
	repo := gitRepo(t)
	first := repo.commit(map[string]string{"a.txt": "a\n"})
	lost := repo.commit(map[string]string{"a.txt": "b\n"})
	repo.git("reset", "-q", "--hard", first)
	_, err := repo.treeOf(gitServo(t, repo.allowFile), lost, "")
	require.EqualError(t, err, "the source has no commit "+lost)
}

// An entry of a folder that names a commit is no folder: the list of the
// tree would hold the files of that commit alone, and the fetch of its blobs
// would bring the ones of its whole history.
func TestTreeOfAFolderThatIsACommit(t *testing.T) {
	repo := gitRepo(t)
	repo.commit(map[string]string{"SKILL.md": demoSkill})
	inner := repo.commit(map[string]string{"SKILL.md": demoSkill + "two\n"})
	s := gitServo(t, repo.allowFile)
	_, err := s.mirror(t.Context(), repo.url, false)
	require.NoError(t, err)
	// The git of a source gives no such tree, but another server can: it goes
	// into the mirror itself.
	mirror := "--git-dir=" + mirrorPath(s, repo.url)
	id, err := hex.DecodeString(inner)
	require.NoError(t, err)
	tree := repo.gitIn("40000 skill\x00"+string(id), mirror, "hash-object", "-t", "tree", "--literally", "-w", "--stdin")
	commit := repo.git(mirror, "commit-tree", "-m", "a commit", tree)
	dir, err := repo.treeOf(s, commit, "skill")
	require.EqualError(t, err, "the commit has no folder skill")
	assert.NoDirExists(t, dir)
	assert.Equal(t, 1, packsOf(t, s, repo.url), "the clone alone")
}

// A fetch into a mirror that stops in the middle of a pack leaves no part of
// it: nothing else would ever remove it. So do the fetch of blobs, the one
// of a mirror, and the one that git makes by itself for a diff.
func TestStoppedFetchLeavesNoPart(t *testing.T) {
	// A pack of one blob of 1 MiB, cut after 256 KiB: git sends a shorter
	// start only some seconds later.
	var pack bytes.Buffer
	pack.WriteString("PACK\x00\x00\x00\x02\x00\x00\x00\x01\xb0\x80\x80\x04")
	w, err := zlib.NewWriterLevel(&pack, zlib.NoCompression)
	require.NoError(t, err)
	_, err = w.Write(make([]byte, 1<<20))
	require.NoError(t, err)
	part := filepath.Join(t.TempDir(), "part")
	require.NoError(t, os.WriteFile(part, pack.Bytes()[:256<<10], 0o600))
	for _, tc := range []struct {
		name string
		run  func(ctx context.Context, s *servo, m string, repo *testRepo, first, last string) error
	}{
		{"the blobs of a tree", func(ctx context.Context, s *servo, m string, repo *testRepo, first, _ string) error {
			return s.writeTree(ctx, m, protocol.Extension{Source: repo.url, Commit: first}, filepath.Join(repo.t.TempDir(), "tree"))
		}},
		{"the mirror", func(ctx context.Context, s *servo, _ string, repo *testRepo, _, _ string) error {
			repo.commit(map[string]string{"a.txt": "three\n"})
			_, err := s.mirror(ctx, repo.url, true)
			return err
		}},
		{"a diff", func(ctx context.Context, s *servo, m string, repo *testRepo, first, last string) error {
			_, _, err := s.diff(ctx, m, protocol.Inspect{Source: repo.url, From: &first}, last)
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := gitRepo(t)
			first := repo.commit(map[string]string{"a.txt": "one\n"})
			last := repo.commit(map[string]string{"a.txt": "two\n"})
			s := gitServo(t, repo.allowFile)
			m, err := s.mirror(t.Context(), repo.url, false)
			require.NoError(t, err)
			// From now on, the source sends the start of a pack, and then
			// nothing.
			hook := fakeShell(t, "cat "+part+"\nexec sleep 30")
			require.NoError(t, os.WriteFile(os.Getenv("GIT_CONFIG_GLOBAL"), []byte("[uploadpack]\n\tpackObjectsHook = "+hook+"\n"), 0o600))
			parts := func() []string {
				got, err := filepath.Glob(filepath.Join(m, "objects", "pack", "tmp_*"))
				require.NoError(t, err)
				return got
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- tc.run(ctx, s, m, repo, first, last) }()
			require.Eventually(t, func() bool { return len(parts()) > 0 }, waitLimit, 10*time.Millisecond, "the pack comes")
			cancel()
			require.ErrorIs(t, <-done, context.Canceled)
			assert.Empty(t, parts())
		})
	}
}

// With the source out of reach, what the mirror lacks gives the error of
// git, not a wrong commit or a missing folder.
func TestTreeWithTheSourceOutOfReach(t *testing.T) {
	repo := gitRepo(t)
	commit := repo.commit(map[string]string{"plugin/a.txt": "a\n"})
	s := gitServo(t, repo.allowFile)
	_, err := s.mirror(t.Context(), repo.url, false)
	require.NoError(t, err)
	repo.goAway()
	for _, tc := range []struct{ name, commit, path, want string }{
		{"a commit that the mirror lacks", strings.Repeat("ab", 20), "", "git ls-remote: "},
		{"blobs that the mirror lacks", commit, "plugin", "git fetch: "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, err := repo.treeOf(s, tc.commit, tc.path)
			require.ErrorContains(t, err, tc.want)
			assert.NoDirExists(t, dir)
		})
	}
}
