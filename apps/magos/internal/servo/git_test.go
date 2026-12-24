package servo

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// testRepo is a git repository of a test.
type testRepo struct {
	t   *testing.T
	dir string
	// url is the file:// URL of dir.
	url string
}

// gitRepo makes a new repository with the branch main, and skips the test
// when git is not on the PATH. As the servers of git hosts, it serves a filter
// and an object by its id. From then on, git in the test reads no config
// of the person, nor does the git of a Servo of the test. Nor does it act on
// the repository of a git hook that runs the tests.
func gitRepo(t *testing.T) *testRepo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git on the PATH")
	}
	global := filepath.Join(t.TempDir(), "gitconfig")
	require.NoError(t, os.WriteFile(global, nil, 0o600))
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_CONFIG_PARAMETERS"} {
		// t.Setenv gives the value back when the test ends.
		t.Setenv(name, "")
		require.NoError(t, os.Unsetenv(name))
	}
	dir := t.TempDir()
	r := &testRepo{t: t, dir: dir, url: "file://" + dir}
	r.git("init", "-q", "-b", "main")
	r.git("config", "uploadpack.allowFilter", "true")
	r.git("config", "uploadpack.allowAnySHA1InWant", "true")
	return r
}

// git runs git with args in the repository, and gives its output with no
// white space at its ends.
func (r *testRepo) git(args ...string) string {
	r.t.Helper()
	return r.gitIn("", args...)
}

// gitIn runs git as git does, with in as its stdin.
func (r *testRepo) gitIn(in string, args ...string) string {
	r.t.Helper()
	args = append([]string{"-c", "commit.gpgsign=false", "-c", "user.name=Test", "-c", "user.email=test@example.com"}, args...)
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	cmd.Stdin = strings.NewReader(in)
	out, err := cmd.CombinedOutput()
	require.NoError(r.t, err, "git %v: %s", args, out)
	return strings.TrimSpace(string(out))
}

// mktree writes a tree of lines, each "<mode> <type> <id>\t<name>", and
// gives its id. Git mktree checks no name, as a source need not.
func (r *testRepo) mktree(lines ...string) string {
	r.t.Helper()
	return r.gitIn(strings.Join(lines, "\n")+"\n", "mktree")
}

// commitTree commits tree on main, and gives the id of the commit.
func (r *testRepo) commitTree(tree string) string {
	r.t.Helper()
	commit := r.git("commit-tree", "-m", "a commit", tree)
	r.git("update-ref", "refs/heads/main", commit)
	return commit
}

// commit writes files, by their paths in the repository, and commits them,
// and gives the id of the commit. A value link:<target> makes a symbolic
// link, and each path in execs is executable.
func (r *testRepo) commit(files map[string]string, execs ...string) string {
	r.t.Helper()
	for name, content := range files {
		path := filepath.Join(r.dir, name)
		require.NoError(r.t, os.MkdirAll(filepath.Dir(path), 0o700))
		if target, ok := strings.CutPrefix(content, "link:"); ok {
			require.NoError(r.t, os.Symlink(target, path))
			continue
		}
		mode := os.FileMode(0o600)
		if slices.Contains(execs, name) {
			mode = 0o700
		}
		require.NoError(r.t, os.WriteFile(path, []byte(content), mode))
	}
	r.git("add", "-A")
	r.git("commit", "-q", "-m", "a commit")
	return r.git("rev-parse", "HEAD")
}

// allowFile lets the git of s read a file:// URL, as the URL of the
// repository.
func (*testRepo) allowFile(s *servo) {
	s.git.allow = "file:https:ssh"
}

// gitServo gives a Servo in a new data folder whose login shell gives the
// PATH of the test, so its git is the git of the test. Each of sets changes
// it.
func gitServo(t *testing.T, sets ...func(*servo)) *servo {
	t.Helper()
	s := newTestServo(t, Config{Dir: t.TempDir()})
	loginOn(t, os.Getenv("PATH"))(s)
	for _, set := range sets {
		set(s)
	}
	return s
}

// Git reads no source of the transport file, as a local path, and runs no
// command from a link.
func TestGitRefusesProtocols(t *testing.T) {
	repo := gitRepo(t)
	repo.commit(map[string]string{"README.md": "# demo\n"})
	s := gitServo(t)
	tmp := t.TempDir()
	for _, tc := range []struct{ name, source, want string }{
		{"a file URL", repo.url, "not allowed"},
		{"a local path", repo.dir, "not allowed"},
		{"a command of ext", "ext::sh -c touch% " + filepath.Join(tmp, "ran"), "not allowed"},
		{"an option in place of the source", "-uploadpack=touch " + filepath.Join(tmp, "ran2"), "does not exist"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := s.mirror(t.Context(), tc.source, false)
			require.ErrorContains(t, err, tc.want)
		})
	}
	assert.NoFileExists(t, filepath.Join(tmp, "ran"))
	assert.NoFileExists(t, filepath.Join(tmp, "ran2"))
}

// A run of git ends at its limit, with a git that waits on a silent server
// too, and the error names the limit: also for the tree of a folder, which
// the limit does not make a missing folder.
func TestGitLimit(t *testing.T) {
	repo := gitRepo(t)
	commit := repo.commit(map[string]string{"plugin/a.txt": "a\n"})
	t.Run("the tree of a folder", func(t *testing.T) {
		s := gitServo(t, repo.allowFile)
		m, err := s.commitIn(t.Context(), repo.url, commit)
		require.NoError(t, err)
		s.git.limit = time.Nanosecond
		item := protocol.Extension{Source: repo.url, Commit: commit, Path: new("plugin")}
		err = s.writeTree(t.Context(), m, item, filepath.Join(t.TempDir(), "tree"))
		require.ErrorContains(t, err, "git ran longer than 1ns")
	})
	for _, tc := range []struct {
		name, source, allow string
		limit               time.Duration
		want                string
	}{
		{"a limit that ends before the start", repo.url, "file", time.Nanosecond, "git ran longer than 1ns"},
		{"a silent server", "ext::sh -c sleep% 60", "ext", 300 * time.Millisecond, "git ran longer than 300ms"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := gitServo(t)
			s.git.allow, s.git.limit = tc.allow, tc.limit
			start := time.Now()
			_, err := s.mirror(t.Context(), tc.source, false)
			require.ErrorContains(t, err, tc.want)
			// The silent server sleeps 60 s.
			assert.Less(t, time.Since(start), 30*time.Second, "the wait for git")
		})
	}
}

// A stop of git ends its whole group: an ssh of git that ignores SIGTERM
// gets SIGKILL after the grace.
func TestGitStopEndsItsGroup(t *testing.T) {
	gitRepo(t)
	pidFile := filepath.Join(t.TempDir(), "pid")
	t.Setenv("GIT_SSH_COMMAND", fakeShell(t, "trap '' TERM\necho $$ > "+pidFile+".new\nmv "+pidFile+".new "+pidFile+"\nexec sleep 30"))
	t.Setenv("GIT_SSH_VARIANT", "simple")
	s := gitServo(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := s.mirror(ctx, "ssh://example.com/demo.git", false)
		done <- err
	}()
	var pid int
	require.Eventually(t, func() bool {
		b, err := os.ReadFile(pidFile)
		if err == nil {
			pid, err = strconv.Atoi(strings.TrimSpace(string(b)))
		}
		return err == nil
	}, 10*time.Second, 10*time.Millisecond, "the ssh of git starts")
	cancel()
	require.ErrorIs(t, <-done, context.Canceled)
	assert.Eventually(t, func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) },
		10*time.Second, 10*time.Millisecond, "the ssh of git outlives the stop")
}
