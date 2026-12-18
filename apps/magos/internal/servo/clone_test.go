package servo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// needGit skips the test when git is not on the PATH.
func needGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not on the PATH")
	}
}

// gitSource makes a repository with one commit in a new folder, and gives
// the folder and its file address.
func gitSource(t *testing.T) (string, string) {
	t.Helper()
	needGit(t)
	dir := filepath.Join(t.TempDir(), "src")
	for _, args := range [][]string{
		{"init", "-q", dir},
		{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false",
			"-c", "core.hooksPath=/dev/null", "commit", "-q", "--allow-empty", "-m", "first"},
	} {
		out, err := exec.Command("git", args...).CombinedOutput()
		require.NoError(t, err, "git %v: %s", args, out)
	}
	return dir, "file://" + dir
}

// cloneServo gives a Servo in a new folder whose login shell gives the PATH
// of the test, and whose git takes file addresses.
func cloneServo(t *testing.T) *servo {
	t.Helper()
	s, err := newServo(Config{Dir: t.TempDir()})
	require.NoError(t, err)
	loginOn(t, os.Getenv("PATH"))(s)
	s.gitProtocols = "https:file"
	return s
}

// noTemp checks that the folder repos holds no clone that did not end.
func noTemp(t *testing.T, s *servo) {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(s.cfg.Dir, "repos", ".clone-*"))
	require.NoError(t, err)
	assert.Empty(t, left, "the clones left in repos")
}

func TestCloneDir(t *testing.T) {
	src, address := gitSource(t)
	s := cloneServo(t)
	want := filepath.Join(s.cfg.Dir, "repos", "acme-git", "acme", "shop")
	dir, err := s.cloneDir(t.Context(), "acme-git", "acme/shop", address)
	require.NoError(t, err)
	assert.Equal(t, want, dir)
	assert.DirExists(t, filepath.Join(want, ".git"))

	require.NoError(t, os.RemoveAll(src))
	dir, err = s.cloneDir(t.Context(), "acme-git", "acme/shop", address)
	require.NoError(t, err, "the second start uses the clone, with no git")
	assert.Equal(t, want, dir)
	noTemp(t, s)
}

// Two sessions of one repository that start at once both get its clone.
func TestCloneDirAtOnce(t *testing.T) {
	_, address := gitSource(t)
	s := cloneServo(t)
	var wg sync.WaitGroup
	dirs, errs := make([]string, 2), make([]error, 2)
	for i := range dirs {
		wg.Go(func() { dirs[i], errs[i] = s.cloneDir(t.Context(), "acme-git", "acme/shop", address) })
	}
	wg.Wait()
	for i := range dirs {
		require.NoError(t, errs[i])
		assert.Equal(t, filepath.Join(s.cfg.Dir, "repos", "acme-git", "acme", "shop"), dirs[i])
	}
	noTemp(t, s)
}

func TestCloneDirRefuses(t *testing.T) {
	_, address := gitSource(t)
	s := cloneServo(t)
	repos := filepath.Join(s.cfg.Dir, "repos")
	outside := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repos, "acme-git", "acme", "half"), 0o700))
	require.NoError(t, os.Symlink(outside, filepath.Join(repos, "acme-git", "out")))
	// A link that a repository commits, to the clone of another repository.
	require.NoError(t, os.MkdirAll(filepath.Join(repos, "acme-git", "other", "private", ".git"), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(repos, "acme-git", "acme", "shop", ".git"), 0o700))
	require.NoError(t, os.Symlink("../../other/private", filepath.Join(repos, "acme-git", "acme", "shop", "x")))
	pwned := filepath.Join(t.TempDir(), "pwned")
	for _, tc := range []struct{ name, connector, repository, address, want string }{
		{"a connector with a space", "Acme Git", "acme/shop", address, `the connector "Acme Git" is no folder name`},
		{"a connector up", "..", "acme/shop", address, `the connector ".." is no folder name`},
		{"a part up", "acme-git", "acme/..", address, `the repository "acme/.." is no path of folders`},
		{"a part .git", "acme-git", "acme/.git", address, `the repository "acme/.git" is no path of folders`},
		{"a part .git with a code point that HFS+ drops", "acme-git", "acme/.g\u200cit", address,
			`the repository "acme/.g\u200cit" is no path of folders`},
		{"an empty part", "acme-git", "acme//shop", address, `the repository "acme//shop" is no path of folders`},
		{"a folder with no clone", "acme-git", "acme/half", address,
			"the folder " + filepath.Join(repos, "acme-git", "acme", "half") + " is not a clone"},
		{"a folder that holds a folder", "acme-git", "acme", address,
			"the folder " + filepath.Join(repos, "acme-git", "acme") + " is not a clone"},
		{"a link out of repos", "acme-git", "out/x", address, ""},
		{"a link to another clone", "acme-git", "acme/shop/x", address,
			"the folder " + filepath.Join(repos, "acme-git", "acme", "shop", "x") + " is a link"},
		{"an ext address", "acme-git", "acme/ext", "ext::sh -c touch% " + pwned, "fatal: transport 'ext' not allowed"},
		{"a missing source", "acme-git", "acme/missing", "file://" + filepath.Join(outside, "none"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := s.cloneDir(t.Context(), tc.connector, tc.repository, tc.address)
			require.Error(t, err)
			if tc.want != "" {
				require.EqualError(t, err, tc.want)
			}
			assert.NotContains(t, err.Error(), "exit status", "the reason is the line of git")
		})
	}
	assert.NoFileExists(t, pwned)
	left, err := os.ReadDir(outside)
	require.NoError(t, err)
	assert.Empty(t, left, "the folder out of repos")
	noTemp(t, s)
}

// A stop during the clone ends git and its children.
func TestCloneStop(t *testing.T) {
	needGit(t)
	s := cloneServo(t)
	s.gitProtocols = "ext"
	ready := filepath.Join(t.TempDir(), "ready")
	ctx, cancel := context.WithCancel(t.Context())
	go cancelAtFile(ctx, cancel, ready)
	start := time.Now()
	_, err := s.cloneDir(ctx, "acme-git", "acme/slow", "ext::sh -c touch% "+ready+";% sleep% 30")
	require.ErrorIs(t, err, context.Canceled)
	assert.Less(t, time.Since(start), 3*time.Second, "the wait")
	noTemp(t, s)
}

// The first clone takes the PATH of the login shell, with no harness started
// before it.
func TestCloneUsesLoginPath(t *testing.T) {
	bin := t.TempDir()
	mark := filepath.Join(t.TempDir(), "ran")
	git := fakeShell(t, "echo ran > '"+mark+"'\necho 'fake git failed' >&2\nexit 1")
	require.NoError(t, os.Symlink(git, filepath.Join(bin, "git")))
	s, err := newServo(Config{Dir: t.TempDir()})
	require.NoError(t, err)
	loginOn(t, bin+":/usr/bin:/bin")(s)
	_, err = s.cloneDir(t.Context(), "acme-git", "acme/shop", "https://example.com/acme/shop.git")
	require.EqualError(t, err, "fake git failed")
	assert.FileExists(t, mark)
}

// A session of a repository runs in its clone.
func TestSessionDirClones(t *testing.T) {
	_, address := gitSource(t)
	s := cloneServo(t)
	dir, err := s.sessionDir(t.Context(), uuid.NewV7(), protocol.Start{Repository: new("acme/shop"),
		Connector: new("acme-git"), Clone: &address})
	require.NoError(t, err)
	assert.DirExists(t, filepath.Join(dir, ".git"))
	_, err = s.sessionDir(t.Context(), uuid.NewV7(), protocol.Start{Repository: new("acme/shop")})
	require.EqualError(t, err, "the core sent no clone address: update the core")
}

func TestNewServoRemovesOldClones(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "repos", ".clone-x")
	require.NoError(t, os.MkdirAll(filepath.Join(old, "a"), 0o700))
	_, err := newServo(Config{Dir: dir})
	require.NoError(t, err)
	assert.NoDirExists(t, old)
	assert.DirExists(t, filepath.Join(dir, "repos"))
}

// A data folder whose name holds the characters of a pattern starts, and
// removes no clone of another folder.
func TestNewServoKeepsOtherClones(t *testing.T) {
	parent := t.TempDir()
	other := filepath.Join(parent, "dz", "repos", ".clone-x")
	require.NoError(t, os.MkdirAll(other, 0o700))
	for _, name := range []string{"d?", "d[x"} {
		dir := filepath.Join(parent, name)
		require.NoError(t, os.Mkdir(dir, 0o700))
		_, err := newServo(Config{Dir: dir})
		require.NoError(t, err, name)
	}
	assert.DirExists(t, other)
}
