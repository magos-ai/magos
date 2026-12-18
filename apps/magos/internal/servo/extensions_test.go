package servo

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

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
	for _, tc := range []struct{ name, path string }{
		{"a .git at the root", ".git"},
		{"a .GIT in a folder", "a/.GIT"},
		{"a .git with a code point that HFS+ drops", ".g\u200cit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := gitRepo(t)
			blob := repo.gitIn("[core]\n\tbare = false\n", "hash-object", "-w", "--stdin")
			tree := repo.mktree("100644 blob " + blob + "\tconfig")
			for _, part := range slices.Backward(strings.Split(tc.path, "/")) {
				tree = repo.mktree("040000 tree " + tree + "\t" + part)
			}
			dir, err := repo.treeOf(gitServo(t, repo.allowFile), repo.commitTree(tree), "")
			require.ErrorContains(t, err, "the tree holds .git at "+tc.path)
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
// leaves no tree; a tree at its limits is written.
func TestTreeLimits(t *testing.T) {
	for _, tc := range []struct {
		name         string
		blob         string
		width, depth int
		entries      int // the limit of entries of the Servo, 0 for its own
		want         string
	}{
		{"more entries than the limit", "x\n", 10, 3, 1109, "the tree has more than 1109 entries"},
		{"more bytes than the limit", strings.Repeat("x", 1<<20), 33, 2, 0, "the tree has more than 1 GiB of files"},
		{"a tree at its limits", "x\n", 10, 3, 1110, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := gitRepo(t)
			commit := repo.bomb(tc.blob, tc.width, tc.depth)
			s := gitServo(t, repo.allowFile)
			if tc.entries != 0 {
				s.treeEntries = tc.entries
			}
			dir, err := repo.treeOf(s, commit, "")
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
			// The list of ls-tree and the blobs of cat-file --batch, as git
			// would give them for the entries.
			var list, blobs strings.Builder
			for i, e := range tc.entries {
				id := fmt.Sprintf("%040x", i)
				kind, size := "tree", "-"
				if e.mode != modeFolder {
					kind, size = "blob", strconv.Itoa(len(e.id))
					fmt.Fprintf(&blobs, "%s blob %d\n%s\n", id, len(e.id), e.id)
				}
				fmt.Fprintf(&list, "%s %s %s %7s\t%s\x00", e.mode, kind, id, size, e.name)
			}
			parent := t.TempDir()
			dir := filepath.Join(parent, "tree")
			require.NoError(t, os.Mkdir(dir, 0o700))
			root, err := os.OpenRoot(dir)
			require.NoError(t, err)
			defer root.Close()
			entries, err := listTree(strings.NewReader(list.String()), maxTreeEntries)
			var got []treeEntry
			if err == nil {
				got, err = makeFolders(root, entries)
			}
			if err == nil {
				err = writeBlobs(root, got, strings.NewReader(blobs.String()))
			}
			require.ErrorContains(t, err, tc.want)
			assert.Equal(t, []string{"tree"}, namesIn(t, parent), "a name out of the tree")
		})
	}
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

// A start removes the trees that a Servo that was killed left, also a folder
// in them that the person cannot write, and keeps the mirrors.
func TestSweepAtStart(t *testing.T) {
	dir := t.TempDir()
	ext := filepath.Join(dir, "extensions")
	for _, p := range []string{"sessions/x/ro", "inspect/y", "sources/z"} {
		require.NoError(t, os.MkdirAll(filepath.Join(ext, p), 0o700))
	}
	readOnlyFolder(t, filepath.Join(ext, "sessions", "x", "ro"))
	_, err := newServo(Config{Dir: dir})
	require.NoError(t, err)
	assert.NoDirExists(t, filepath.Join(ext, "sessions", "x"))
	assert.NoDirExists(t, filepath.Join(ext, "inspect", "y"))
	assert.DirExists(t, filepath.Join(ext, "sources", "z"))
	for _, p := range []string{"sources", "sessions", "inspect"} {
		info, err := os.Stat(filepath.Join(ext, p))
		require.NoError(t, err)
		assert.Equal(t, fs.ModeDir|0o700, info.Mode(), p)
	}
}
