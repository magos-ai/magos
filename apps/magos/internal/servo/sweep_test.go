package servo

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// finishedShop is a Servo that keeps a task for 7 days, with one task of a
// repository whose last session ended 8 days ago, and its folder.
func finishedShop(t *testing.T) (*testRepo, *servo, protocol.Start) {
	t.Helper()
	repo := gitRepo(t)
	repo.commit(map[string]string{"README.md": "# shop\n", ".gitignore": "cache/\n"})
	s := cloneServo(t)
	s.keepDays = new(int64(7))
	m := stepIn(uuid.NewV7(), repo.url)
	folderOf(t, s, m)
	endedAgo(t, s, *m.Task, 8*24*time.Hour)
	return repo, s, m
}

// endedAgo sets the end of the last session of the task to ago before now.
func endedAgo(t *testing.T, s *servo, task uuid.UUID, ago time.Duration) {
	t.Helper()
	row, ok, err := s.store.task(task)
	require.NoError(t, err)
	require.True(t, ok)
	row.Ended = time.Now().Add(-ago).UnixMilli()
	require.NoError(t, s.store.saveTask(row))
}

func TestServo_sweep_removes(t *testing.T) {
	_, s, m := finishedShop(t)
	dir := s.taskPath(*m.Task)
	in := gitOf(t, dir)
	in.git("switch", "-q", "-c", "work")
	commit := in.commit(map[string]string{"a.txt": "a"})
	require.NoError(t, os.Mkdir(filepath.Join(dir, "cache"), 0o700))
	write(t, filepath.Join(dir, "cache", "x"), "an ignored file goes too")
	s.sweep(t.Context())
	assert.NoDirExists(t, dir)
	clone := gitOf(t, filepath.Join(s.cfg.Dir, "repos", "acme-git", "acme", "shop"))
	assert.Equal(t, commit, clone.git("rev-parse", "work"), "the branch stays in the clone")
	next := stepIn(*m.Task, *m.Clone)
	_, err := s.sessionDir(t.Context(), next.Session, next)
	require.EqualError(t, err, removedText(7))
	s.sweep(t.Context())
}

func TestServo_sweep_keeps(t *testing.T) {
	// nested adds a worktree of the repository at from under the ignored folder.
	nested := func(t *testing.T, from, dir string) {
		gitOf(t, from).git("worktree", "add", "-q", "--detach", filepath.Join(dir, "cache", "nested"))
	}
	// cutNested adds one of the repository of the task, whose file .git is text.
	cutNested := func(text string) func(*testing.T, *servo, protocol.Start, string) {
		return func(t *testing.T, s *servo, _ protocol.Start, dir string) {
			nested(t, dir, dir)
			clone := filepath.Join(s.cfg.Dir, "repos", "acme-git", "acme", "shop")
			write(t, filepath.Join(dir, "cache", "nested", ".git"), strings.Replace(text, "%clone", clone, 1))
		}
	}
	for _, row := range []struct {
		name string
		do   func(t *testing.T, s *servo, m protocol.Start, dir string)
	}{
		{"a run that waits", func(t *testing.T, s *servo, m protocol.Start, _ string) { addRun(t, s, run{start: m}) }},
		{"a minute less than the days", func(t *testing.T, s *servo, m protocol.Start, _ string) {
			endedAgo(t, s, *m.Task, 7*24*time.Hour-time.Minute)
		}},
		{"a paused task", func(_ *testing.T, s *servo, m protocol.Start, _ string) { s.pausedTasks = []uuid.UUID{*m.Task} }},
		{"no repository", func(t *testing.T, s *servo, m protocol.Start, _ string) {
			require.NoError(t, s.store.saveTask(taskRow{Task: *m.Task, Ended: 1}))
		}},
		{"a changed file", func(t *testing.T, _ *servo, _ protocol.Start, dir string) {
			write(t, filepath.Join(dir, "README.md"), "# new\n")
		}},
		{"an untracked file that the config hides", func(t *testing.T, _ *servo, _ protocol.Start, dir string) {
			gitOf(t, dir).git("config", "status.showUntrackedFiles", "no")
			write(t, filepath.Join(dir, "new.txt"), "a")
		}},
		{"a nested worktree of its repository", func(t *testing.T, _ *servo, _ protocol.Start, dir string) { nested(t, dir, dir) }},
		{"a nested worktree of another repository", func(t *testing.T, _ *servo, _ protocol.Start, dir string) {
			other := &testRepo{t: t, dir: t.TempDir()}
			other.git("init", "-q", "-b", "main")
			other.commit(map[string]string{"b": "b"})
			nested(t, other.dir, dir)
		}},
		{"a nested worktree whose repository is gone", func(t *testing.T, _ *servo, _ protocol.Start, dir string) {
			require.NoError(t, os.Mkdir(filepath.Join(dir, "cache"), 0o700))
			write(t, filepath.Join(dir, "cache", ".git"), "gitdir: "+filepath.Join(dir, "none")+"\n")
		}},
		{"a nested worktree whose file .git is a link", func(t *testing.T, _ *servo, _ protocol.Start, dir string) {
			nested(t, dir, dir)
			in := filepath.Join(dir, "cache", "nested")
			gitDir := gitOf(t, in).git("rev-parse", "--absolute-git-dir")
			require.NoError(t, os.Remove(filepath.Join(in, ".git")))
			require.NoError(t, os.Symlink(gitDir, filepath.Join(in, ".git")))
		}},
		{"a nested worktree whose git folder nobody can read", func(t *testing.T, _ *servo, _ protocol.Start, dir string) {
			nested(t, dir, dir)
			gitDir := gitOf(t, filepath.Join(dir, "cache", "nested")).git("rev-parse", "--absolute-git-dir")
			require.NoError(t, exec.Command("chmod", "000", gitDir).Run())
			t.Cleanup(func() { assert.NoError(t, exec.Command("chmod", "700", gitDir).Run()) })
		}},
		{"a nested worktree whose file .git is empty", cutNested("")},
		{"a nested worktree whose file .git is cut after the clone", cutNested("gitdir: %clone")},
		{"a nested worktree whose file .git is cut after its .git", cutNested("gitdir: %clone/.git")},
		{"a nested worktree whose file .git is cut to a relative path", cutNested("gitdir: ..")},
		{"a nested worktree of a bare repository whose file .git is cut", func(t *testing.T, s *servo, _ protocol.Start, dir string) {
			bare := filepath.Join(t.TempDir(), "lib.git")
			gitOf(t, dir).git("clone", "-q", "--bare", filepath.Join(s.cfg.Dir, "repos", "acme-git", "acme", "shop"), bare)
			nested(t, bare, dir)
			write(t, filepath.Join(dir, "cache", "nested", ".git"), "gitdir: "+bare)
		}},
		{"a nested worktree of a submodule with its name whose file .git is cut", func(t *testing.T, s *servo, _ protocol.Start, dir string) {
			bare := filepath.Join(t.TempDir(), "lib.git")
			gitOf(t, dir).git("clone", "-q", "--bare", filepath.Join(s.cfg.Dir, "repos", "acme-git", "acme", "shop"), bare)
			nested(t, bare, dir)
			gitOf(t, dir).git("config", "--file", filepath.Join(bare, "config"), "core.worktree", "/x/nested")
			write(t, filepath.Join(dir, "cache", "nested", ".git"), "gitdir: "+bare)
		}},
		{"a changed file that git is told to take as unchanged", func(t *testing.T, _ *servo, _ protocol.Start, dir string) {
			gitOf(t, dir).git("update-index", "--assume-unchanged", "README.md")
			write(t, filepath.Join(dir, "README.md"), "# new\n")
		}},
		{"a changed file that git is told to skip", func(t *testing.T, _ *servo, _ protocol.Start, dir string) {
			gitOf(t, dir).git("update-index", "--skip-worktree", "README.md")
			write(t, filepath.Join(dir, "README.md"), "# new\n")
		}},
		{"a commit on no branch", func(t *testing.T, _ *servo, _ protocol.Start, dir string) {
			gitOf(t, dir).commit(map[string]string{"a.txt": "a"})
		}},
		{"always", func(_ *testing.T, s *servo, _ protocol.Start, _ string) { s.keepDays = new(int64(0)) }},
		{"no setting yet", func(_ *testing.T, s *servo, _ protocol.Start, _ string) { s.keepDays = nil }},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, s, m := finishedShop(t)
			dir := s.taskPath(*m.Task)
			row.do(t, s, m, dir)
			s.sweep(t.Context())
			assert.DirExists(t, dir)
			got, _, err := s.store.task(*m.Task)
			require.NoError(t, err)
			assert.Zero(t, got.Removed, "the mark of the row")
		})
	}
}

// A clone and a submodule hold no work of a worktree: git keeps their folders
// apart from the worktrees.
func TestServo_sweep_ignoresClones(t *testing.T) {
	repo, s, m := finishedShop(t)
	dir := s.taskPath(*m.Task)
	in := gitOf(t, dir)
	in.git("clone", "-q", repo.url, "cache/clone")
	in.git("clone", "-q", "--separate-git-dir", filepath.Join(dir, "cache", "git"), repo.url, "cache/module")
	// JGit and an old libgit2 end the file with no new line, and name the
	// folder in the config.
	require.NoError(t, os.Symlink(".", filepath.Join(dir, "cache", "link")))
	in.git("-C", "cache/module", "config", "core.worktree", filepath.Join(dir, "cache", "link", "module"))
	module := filepath.Join(dir, "cache", "module", ".git")
	b, err := os.ReadFile(module)
	require.NoError(t, err)
	write(t, module, strings.TrimSpace(string(b)))
	// A pipe holds no text, and a read of it would never end.
	require.NoError(t, os.Mkdir(filepath.Join(dir, "cache", "pipe"), 0o700))
	require.NoError(t, syscall.Mkfifo(filepath.Join(dir, "cache", "pipe", ".git"), 0o600))
	s.sweep(t.Context())
	assert.NoDirExists(t, dir)
}

// A start holds the lock of its task first, and its run keeps the folder. A
// start that comes after the removal fails.
func TestServo_sweep_andAStart(t *testing.T) {
	_, s, m := finishedShop(t)
	unlock, err := s.lockKey(t.Context(), "task:"+m.Task.String())
	require.NoError(t, err)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.sweep(t.Context())
	}()
	next := stepIn(*m.Task, *m.Clone)
	ses := addRun(t, s, run{start: next})
	unlock()
	<-done
	assert.DirExists(t, folderOf(t, s, next))
	s.mu.Lock()
	s.number(next.Session, failed("x"))
	s.mu.Unlock()
	require.True(t, ses.ended)
	endedAgo(t, s, *m.Task, 8*24*time.Hour)
	s.sweep(t.Context())
	_, err = s.sessionDir(t.Context(), next.Session, next)
	require.EqualError(t, err, removedText(7))
}

func TestServo_sweep_refusedRemoval(t *testing.T) {
	_, s, m := finishedShop(t)
	dir := s.taskPath(*m.Task)
	gitOf(t, dir).git("worktree", "lock", dir)
	logs := captureLog(t)
	s.sweep(t.Context())
	assert.DirExists(t, dir)
	assert.Equal(t, 1, logs.count("[WARN] the folder of the task "+m.Task.String()+" stays: "))
	assert.Equal(t, dir, folderOf(t, s, stepIn(*m.Task, *m.Clone)), "the next step")
}

// The Servo removes nothing while it is away from the core, and takes each new
// setting and each list of paused tasks on a live connection.
func TestServo_sweeper(t *testing.T) {
	_, made, m := finishedShop(t)
	dir := made.taskPath(*m.Task)
	require.NoError(t, made.store.Close())
	f := listen(t)
	s, _ := startServo(t, Config{Dir: made.cfg.Dir, Core: f.sock}, loginOn(t, os.Getenv("PATH")))
	away, _ := f.accept()
	assert.DirExists(t, dir, "before the welcome")
	send := func(p *peer, ms ...protocol.Message) {
		for _, m := range ms {
			p.send(m)
		}
	}
	// The welcome says always.
	send(away, protocol.Welcome{Version: protocol.Version, Core: f.core, Settings: &protocol.Settings{}, PausedTasks: &[]uuid.UUID{*m.Task}})
	send(away, protocol.SettingsChanged{Settings: protocol.Settings{KeepTaskDays: 7}})
	kept := func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.keepDays != nil && *s.keepDays == 7
	}
	require.Eventually(t, kept, waitLimit, time.Millisecond, "the setting")
	assert.DirExists(t, dir, "a paused task")
	// The days count again from the end of the pause.
	send(away, protocol.PausedTasks{Tasks: []uuid.UUID{}})
	require.Eventually(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		row, _, err := s.store.task(*m.Task)
		return err == nil && time.Since(time.UnixMilli(row.Ended)) < 24*time.Hour
	}, waitLimit, time.Millisecond, "the end of the pause")
	assert.DirExists(t, dir, "a task that goes on")
	s.mu.Lock()
	endedAgo(t, s, *m.Task, 8*24*time.Hour)
	s.mu.Unlock()
	send(away, protocol.SettingsChanged{Settings: protocol.Settings{KeepTaskDays: 7}})
	require.Eventually(t, func() bool {
		_, err := os.Stat(dir)
		return os.IsNotExist(err)
	}, waitLimit, 10*time.Millisecond, "the folder goes with no wait for the hour")
}

// A pause that ends while the Servo is away counts too: servo.db holds it.
func TestServo_sweep_afterAPause(t *testing.T) {
	_, s, m := finishedShop(t)
	dir := s.taskPath(*m.Task)
	s.pausedTasks = []uuid.UUID{*m.Task}
	s.sweep(t.Context())
	require.NoError(t, s.store.Close())
	next := newTestServo(t, Config{Dir: s.cfg.Dir})
	loginOn(t, os.Getenv("PATH"))(next)
	next.keepDays = s.keepDays
	next.sweep(t.Context())
	assert.DirExists(t, dir)
}

// A folder that nobody can write, as of a Go module cache, goes too, and
// nothing of the task keeps its branch.
func TestServo_sweep_readOnlyFolder(t *testing.T) {
	_, s, m := finishedShop(t)
	dir := s.taskPath(*m.Task)
	gitOf(t, dir).git("switch", "-q", "-c", "work")
	locked := filepath.Join(dir, "cache", "mod")
	require.NoError(t, os.MkdirAll(locked, 0o700))
	write(t, filepath.Join(locked, "x"), "x")
	require.NoError(t, exec.Command("chmod", "500", locked).Run())
	s.sweep(t.Context())
	left, err := os.ReadDir(filepath.Dir(dir))
	require.NoError(t, err)
	assert.Empty(t, left)
	gitOf(t, folderOf(t, s, stepIn(uuid.NewV7(), *m.Clone))).git("switch", "-q", "work")
}

// A pause that starts and ends between two sweeps moves the days too.
func TestServo_setPausedTasks_shortPause(t *testing.T) {
	_, s, m := finishedShop(t)
	s.mu.Lock()
	s.setPausedTasks([]uuid.UUID{*m.Task})
	s.setPausedTasks([]uuid.UUID{})
	s.mu.Unlock()
	s.sweep(t.Context())
	assert.DirExists(t, s.taskPath(*m.Task))
}

// A person can move the folder of a task to keep it: a new task and a sweep in
// the same repository leave its git data.
func TestServo_sweep_keepsAMovedFolder(t *testing.T) {
	repo, s, m := finishedShop(t)
	kept := stepIn(uuid.NewV7(), repo.url)
	moved := filepath.Join(t.TempDir(), "kept")
	require.NoError(t, os.Rename(folderOf(t, s, kept), moved))
	folderOf(t, s, stepIn(uuid.NewV7(), repo.url))
	s.sweep(t.Context())
	assert.NoDirExists(t, s.taskPath(*m.Task))
	assert.Empty(t, gitOf(t, moved).git("status", "--porcelain"))
}

// beforeGit puts a git first on the PATH that runs the shell script once, before
// the first git whose "<folder> <arguments>" matches the pattern when.
func beforeGit(t *testing.T, when, script string) {
	t.Helper()
	git, err := exec.LookPath("git")
	require.NoError(t, err)
	bin := t.TempDir()
	text := "#!/bin/sh\ncase \"$PWD $*\" in " + when + ") if mkdir '" + bin + "/ran' 2>/dev/null; then\n" + script +
		"\nfi;; esac\nexec '" + git + "' \"$@\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "git"), []byte(text), 0o600))
	require.NoError(t, exec.Command("chmod", "700", filepath.Join(bin, "git")).Run())
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Cleanup(func() { assert.DirExists(t, filepath.Join(bin, "ran"), "the script ran") })
}

// Work or a word of the person that comes while a removal runs keeps the
// folder, whole and in its place.
func TestServo_sweep_changeMeanwhile(t *testing.T) {
	const (
		move   = "*'worktree move'*"
		status = "*/.remove-*' status '*"
		commit = "echo new > README.md && '%s' -c user.name=T -c user.email=t@example.com commit -qam new"
	)
	for _, row := range []struct {
		name, when string
		do         func(t *testing.T, s *servo, m protocol.Start)
		away       bool // the connection ends too
		script     string
		file       string
	}{
		{"a saved file", move, nil, false, "echo new > '%dir/README.md'", "new\n"},
		{"a commit", move, nil, false, "(cd '%dir' && " + commit + ")", "new\n"},
		{"a nested worktree", move, nil, false, "(cd '%dir' && '%s' worktree add -q --detach cache/nested)", "# shop\n"},
		{"a nested worktree with a cut file .git", move, nil, false, "(cd '%dir' && '%s' worktree add -q --detach cache/nested) && " +
			"printf 'gitdir: %clone/.git' > '%dir/cache/nested/.git'", "# shop\n"},
		{"an empty folder in its place", status, nil, false, "echo new > README.md; mkdir '%dir'", "new\n"},
		{"a commit between the last checks", status, nil, false, commit, "new\n"},
		{"a pause", move, func(_ *testing.T, s *servo, m protocol.Start) { s.setPausedTasks([]uuid.UUID{*m.Task}) }, false, "", "# shop\n"},
		{"always", move, func(_ *testing.T, s *servo, _ protocol.Start) { s.settings(&protocol.Settings{}) }, false, "", "# shop\n"},
		{"the end of the connection", move, func(*testing.T, *servo, protocol.Start) {}, true, "", "# shop\n"},
		{"a new step", move, func(t *testing.T, s *servo, m protocol.Start) {
			ses := newSession(run{start: stepIn(*m.Task, *m.Clone)})
			ses.dirty = true
			s.sessions[ses.run.start.Session] = ses
			require.True(t, s.record(ses))
		}, false, "", "# shop\n"},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, s, m := finishedShop(t)
			dir := s.taskPath(*m.Task)
			git, err := exec.LookPath("git")
			require.NoError(t, err)
			clone := filepath.Join(s.cfg.Dir, "repos", "acme-git", "acme", "shop")
			script := strings.NewReplacer("%dir", dir, "%s", git, "%clone", clone).Replace(row.script)
			wait := filepath.Join(t.TempDir(), "wait")
			if row.do != nil {
				script = "mkdir '" + wait + "'; while [ -d '" + wait + "' ]; do sleep 0.01; done"
			}
			beforeGit(t, row.when, script)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan struct{})
			go func() {
				defer close(done)
				s.sweep(ctx)
			}()
			if row.do != nil {
				require.Eventually(t, func() bool { return dirThere(wait) }, waitLimit, time.Millisecond)
				s.mu.Lock()
				row.do(t, s, m)
				s.mu.Unlock()
				if row.away {
					cancel()
				}
				require.NoError(t, os.Remove(wait))
			}
			<-done
			b, err := os.ReadFile(filepath.Join(dir, "README.md"))
			require.NoError(t, err)
			assert.Equal(t, row.file, string(b))
			gitOf(t, dir).git("status")
			s.unlink(*m.Task) // Only the link of a folder that came back.
			left, err := os.ReadDir(filepath.Dir(dir))
			require.NoError(t, err)
			assert.Len(t, left, 1, "the folders of sessions")
			got, _, err := s.store.task(*m.Task)
			require.NoError(t, err)
			assert.Zero(t, got.Removed, "the mark of the row")
		})
	}
}

func dirThere(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// stoppedRemoval gives a finished task on the branch work whose Servo was
// killed after the move of its folder, and the temporary place of the folder.
func stoppedRemoval(t *testing.T) (*servo, protocol.Start, string) {
	t.Helper()
	_, s, m := finishedShop(t)
	dir := s.taskPath(*m.Task)
	gitOf(t, dir).git("switch", "-q", "-c", "work")
	temp := filepath.Join(filepath.Dir(dir), ".remove-"+m.Task.String())
	gitOf(t, filepath.Join(s.cfg.Dir, "repos", "acme-git", "acme", "shop")).git("worktree", "move", dir, temp)
	require.NoError(t, makeDataFolders(s.cfg.Dir))
	return s, m, temp
}

// A Servo that was killed in a removal leaves the folder at its temporary name.
// Before the mark of the row, the folder comes back; after it, the rest goes.
func TestServo_sweep_afterAKill(t *testing.T) {
	t.Run("the next step", func(t *testing.T) {
		s, m, _ := stoppedRemoval(t)
		assert.Equal(t, "work", gitOf(t, folderOf(t, s, stepIn(*m.Task, *m.Clone))).git("branch", "--show-current"))
	})
	t.Run("the next sweep", func(t *testing.T) {
		s, m, temp := stoppedRemoval(t)
		s.keepDays = new(int64(0))
		s.sweep(t.Context())
		assert.NoDirExists(t, temp)
		gitOf(t, s.taskPath(*m.Task)).git("status")
	})
	for _, half := range []bool{false, true} {
		t.Run(fmt.Sprintf("after the mark, half gone %v", half), func(t *testing.T) {
			s, m, temp := stoppedRemoval(t)
			row, _, err := s.store.task(*m.Task)
			require.NoError(t, err)
			row.Removed = 7
			require.NoError(t, s.store.saveTask(row))
			if half {
				gitOf(t, temp).git("update-ref", "--no-deref", "HEAD", "HEAD")
				require.NoError(t, os.Remove(filepath.Join(temp, ".git")))
			}
			s.sweep(t.Context())
			assert.NoDirExists(t, temp)
			gitOf(t, folderOf(t, s, stepIn(uuid.NewV7(), *m.Clone))).git("switch", "-q", "work")
		})
	}
}

// A step that came after the list of the finished tasks works in its folder:
// the sweep never moves it.
func TestServo_sweepTask_afterAStart(t *testing.T) {
	_, s, m := finishedShop(t)
	row, _, err := s.store.task(*m.Task)
	require.NoError(t, err)
	addRun(t, s, run{start: stepIn(*m.Task, *m.Clone)})
	beforeAnyGit := captureGit(t)
	require.NoError(t, s.sweepTask(t.Context(), row))
	assert.NoFileExists(t, beforeAnyGit, "a git of the sweep")
}

// captureGit puts a git first on the PATH that makes the file it gives.
func captureGit(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	ran := filepath.Join(bin, "ran")
	require.NoError(t, os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\ntouch '"+ran+"'\n"), 0o600))
	require.NoError(t, exec.Command("chmod", "700", filepath.Join(bin, "git")).Run())
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	return ran
}

// A process of an old step can make the folder again at its path while the
// removal holds it. No step runs in that one, and the real one stays whole.
func TestServo_sweep_folderInTheWay(t *testing.T) {
	s, m, temp := stoppedRemoval(t)
	dir := s.taskPath(*m.Task)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "cache"), 0o700))
	next := stepIn(*m.Task, *m.Clone)
	_, err := s.sessionDir(t.Context(), next.Session, next)
	require.ErrorContains(t, err, "move it back from "+temp)
	s.sweep(t.Context())
	assert.FileExists(t, filepath.Join(temp, "README.md"))
	pruneClone(t, s, m)
	require.NoError(t, os.RemoveAll(dir))
	assert.Equal(t, "work", gitOf(t, folderOf(t, s, next)).git("branch", "--show-current"))
}

// pruneClone lets git drop the git data of each folder that is not at its note.
func pruneClone(t *testing.T, s *servo, m protocol.Start) {
	t.Helper()
	row, _, err := s.store.task(*m.Task)
	require.NoError(t, err)
	gitOf(t, s.clonePath(row)).git("worktree", "prune", "--expire=now")
}

// The note of git names the folder where it is, also when its move fails.
func TestServo_settle_moveFails(t *testing.T) {
	s, m, temp := stoppedRemoval(t)
	sessions := filepath.Dir(temp)
	require.NoError(t, exec.Command("chmod", "500", sessions).Run())
	t.Cleanup(func() { assert.NoError(t, exec.Command("chmod", "700", sessions).Run()) })
	require.ErrorContains(t, s.settleTask(t.Context(), *m.Task), "move it back from "+temp)
	pruneClone(t, s, m)
	require.NoError(t, exec.Command("chmod", "700", sessions).Run())
	assert.Equal(t, "work", gitOf(t, folderOf(t, s, stepIn(*m.Task, *m.Clone))).git("branch", "--show-current"))
}

// A kill in the move of git, or in the move back, leaves a note that names the
// place of the folder while the folder is not there.
func TestServo_settle_correctsTheNote(t *testing.T) {
	_, s, m := finishedShop(t)
	dir, temp := s.taskPath(*m.Task), s.removing(*m.Task)
	gitOf(t, dir).git("switch", "-q", "-c", "work")
	require.NoError(t, os.Rename(dir, temp))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "cache"), 0o700))
	require.ErrorContains(t, s.settleTask(t.Context(), *m.Task), "something else is at "+dir)
	pruneClone(t, s, m)
	require.NoError(t, os.RemoveAll(dir))
	assert.Equal(t, "work", gitOf(t, folderOf(t, s, stepIn(*m.Task, *m.Clone))).git("branch", "--show-current"))
}

// A broken file .git does not show that the git folder is gone: the folder
// stays, and git keeps its data.
func TestServo_settle_brokenGitFile(t *testing.T) {
	for _, row := range []struct {
		name string
		text func(whole string) string
	}{
		{"an empty file", func(string) string { return "" }},
		{"a file that names nothing", func(string) string { return "gitdir: \n" }},
		{"a file cut in the path", func(whole string) string { return whole[:len(whole)-5] }},
		{"the name of another task", func(whole string) string {
			return filepath.Dir(whole) + "/-clone-" + uuid.NewV7().String() + "-" + uuid.NewV7().String() + "\n"
		}},
		{"a file cut after the id of the task", func(whole string) string { return whole[:len(whole)-len("-\n")-36] }},
	} {
		t.Run(row.name, func(t *testing.T) {
			s, m, temp := stoppedRemoval(t)
			file, own := filepath.Join(temp, ".git"), filepath.Join(temp, "gitdir")
			whole, err := os.ReadFile(file)
			require.NoError(t, err)
			write(t, file, row.text(string(whole)))
			write(t, own, "a file of the person")
			require.ErrorContains(t, s.settleTask(t.Context(), *m.Task), "move it back from "+temp)
			b, err := os.ReadFile(own)
			require.NoError(t, err)
			assert.Equal(t, "a file of the person", string(b))
			pruneClone(t, s, m)
			write(t, file, string(whole))
			assert.Equal(t, "work", gitOf(t, folderOf(t, s, stepIn(*m.Task, *m.Clone))).git("branch", "--show-current"))
		})
	}
}

// Git drops the git data of a folder with no note, so a lost note comes back.
func TestServo_settle_lostNote(t *testing.T) {
	s, m, temp := stoppedRemoval(t)
	require.NoError(t, os.Remove(filepath.Join(gitOf(t, temp).git("rev-parse", "--absolute-git-dir"), "gitdir")))
	require.NoError(t, s.settleTask(t.Context(), *m.Task))
	pruneClone(t, s, m)
	assert.Equal(t, "work", gitOf(t, folderOf(t, s, stepIn(*m.Task, *m.Clone))).git("branch", "--show-current"))
}

// A person can delete the clone: the files of the task still come back.
func TestServo_sweep_movesBackWithNoClone(t *testing.T) {
	s, m, temp := stoppedRemoval(t)
	row, _, err := s.store.task(*m.Task)
	require.NoError(t, err)
	require.NoError(t, os.RemoveAll(s.clonePath(row)))
	logs := captureLog(t)
	s.sweep(t.Context())
	assert.NoDirExists(t, temp)
	assert.FileExists(t, filepath.Join(s.taskPath(*m.Task), "README.md"))
	assert.Equal(t, 1, logs.count("[WARN] the git folder of "+temp+" is gone"))
	assert.Equal(t, s.taskPath(*m.Task), folderOf(t, s, stepIn(*m.Task, *m.Clone)), "the next step")
	s.sweep(t.Context())
	assert.FileExists(t, filepath.Join(s.taskPath(*m.Task), "README.md"), "after one more sweep")
	assert.Equal(t, 1, logs.count("[WARN] the git folder of "+temp+" is gone"), "no more lines on the way back")
	assert.Equal(t, 0, logs.count("[WARN] the removal of the folder"), "the removal ended")
}

// A clone that a person moved looks the same as a deleted one. A prune in it
// keeps the git data of the folder that came back, so a repair joins them again.
func TestServo_settle_movedClone(t *testing.T) {
	for _, row := range []struct {
		name   string
		again  bool // a plain clone is in the place of the moved one
		path   bool // the repair names the folder
		killed bool // a kill came right after the folder was back
	}{
		{"nothing in its place", false, true, false},
		{"a plain clone in its place", true, true, false},
		{"a repair of all folders", true, false, false},
		{"a kill before the link", true, true, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			s, m, temp := stoppedRemoval(t)
			s.keepDays = new(int64(0))
			clone, moved := moveClone(t, s, m)
			if row.again {
				gitOf(t, s.cfg.Dir).git("clone", "-q", *m.Clone, clone)
			}
			if row.killed {
				require.NoError(t, os.Rename(temp, s.taskPath(*m.Task)))
			}
			require.NoError(t, s.settleTask(t.Context(), *m.Task))
			dir := folderOf(t, s, stepIn(*m.Task, *m.Clone))
			s.sweep(t.Context())
			gitOf(t, moved).git("worktree", "prune", "--expire=now")
			if row.path {
				gitOf(t, moved).git("worktree", "repair", dir)
			} else {
				gitOf(t, moved).git("worktree", "repair")
			}
			assert.Equal(t, "work", gitOf(t, dir).git("branch", "--show-current"))
			s.sweep(t.Context())
			gitOf(t, moved).git("worktree", "prune", "--expire=now")
			assert.Equal(t, "work", gitOf(t, dir).git("branch", "--show-current"))
		})
	}
}

// moveClone moves the clone of the task of m away, and gives its old place and
// the new one.
func moveClone(t *testing.T, s *servo, m protocol.Start) (clone, moved string) {
	t.Helper()
	row, _, err := s.store.task(*m.Task)
	require.NoError(t, err)
	clone, moved = s.clonePath(row), filepath.Join(t.TempDir(), "moved")
	require.NoError(t, os.Rename(clone, moved))
	return clone, moved
}

// The link of a clone that was away is not in the way of the next removal.
func TestServo_sweepTask_afterAMovedClone(t *testing.T) {
	for _, row := range []struct {
		name string
		do   func(t *testing.T, dir, clone, moved string) // brings a clone back
	}{
		{"the clone comes back", func(t *testing.T, _, clone, moved string) {
			require.NoError(t, os.Rename(moved, clone))
		}},
		{"a worktree of the person in the place of the task", putWorktree},
	} {
		t.Run(row.name, func(t *testing.T) {
			s, m, temp := stoppedRemoval(t)
			clone, moved := moveClone(t, s, m)
			require.NoError(t, s.settleTask(t.Context(), *m.Task))
			require.True(t, s.linked(*m.Task))
			row.do(t, s.taskPath(*m.Task), clone, moved)
			task, _, err := s.store.task(*m.Task)
			require.NoError(t, err)
			require.NoError(t, s.sweepTask(t.Context(), task))
			assert.NoDirExists(t, s.taskPath(*m.Task))
			_, err = os.Lstat(temp)
			require.ErrorIs(t, err, fs.ErrNotExist)
		})
	}
}

// Git would move the folder of a task into one that is at its temporary place.
func TestServo_sweepTask_folderAtTheTemporaryPlace(t *testing.T) {
	s, m, temp := stoppedRemoval(t)
	task, _, err := s.store.task(*m.Task)
	require.NoError(t, err)
	dir := s.taskPath(*m.Task)
	gitOf(t, s.clonePath(task)).git("worktree", "add", "-q", "-b", "own", dir)
	require.ErrorContains(t, s.sweepTask(t.Context(), task), "something is in the way at "+temp)
	pruneClone(t, s, m)
	assert.Equal(t, "own", gitOf(t, dir).git("branch", "--show-current"))
	assert.Equal(t, "work", gitOf(t, temp).git("branch", "--show-current"))
}

// The link stays while the moved clone can need it, also when nothing shows that.
func TestServo_sweep_keepsTheLink(t *testing.T) {
	for _, row := range []struct {
		name string
		do   func(t *testing.T, s *servo, dir, clone, moved string)
	}{
		{"the folder is away for a time", func(t *testing.T, s *servo, dir, _, _ string) {
			away := filepath.Join(t.TempDir(), "away")
			require.NoError(t, os.Rename(dir, away))
			s.sweep(t.Context())
			require.NoError(t, os.Rename(away, dir))
		}},
		{"a backup of the clone comes to its place", func(t *testing.T, s *servo, _, clone, moved string) {
			require.NoError(t, os.CopyFS(clone, os.DirFS(moved)))
			s.sweep(t.Context())
			s.sweep(t.Context())
		}},
		{"a removal that git refuses", func(t *testing.T, s *servo, dir, clone, moved string) {
			require.NoError(t, os.CopyFS(clone, os.DirFS(moved)))
			gitOf(t, clone).git("worktree", "lock", dir)
			s.keepDays = new(int64(7))
			s.sweep(t.Context())
			assert.DirExists(t, dir)
		}},
		{"a kill in a removal", func(t *testing.T, s *servo, dir, clone, moved string) {
			require.NoError(t, os.CopyFS(clone, os.DirFS(moved)))
			s.sweep(t.Context())
			temp := filepath.Join(filepath.Dir(dir), removePrefix+filepath.Base(dir))
			require.NoError(t, os.Remove(temp))
			gitOf(t, clone).git("worktree", "move", dir, temp)
			s.sweep(t.Context())
			assert.DirExists(t, dir)
		}},
		{"a repository of its own in the folder", func(t *testing.T, s *servo, dir, _, _ string) {
			require.NoError(t, os.Remove(filepath.Join(dir, ".git")))
			gitOf(t, dir).git("init", "-q")
			s.sweep(t.Context())
		}},
		{"a cut file .git", func(t *testing.T, s *servo, dir, _, _ string) {
			b, err := os.ReadFile(filepath.Join(dir, ".git"))
			require.NoError(t, err)
			write(t, filepath.Join(dir, ".git"), string(b[:len(b)-60]))
			s.sweep(t.Context())
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			s, m, _ := stoppedRemoval(t)
			s.keepDays = new(int64(0))
			clone, moved := moveClone(t, s, m)
			s.sweep(t.Context())
			dir := s.taskPath(*m.Task)
			row.do(t, s, dir, clone, moved)
			gitOf(t, moved).git("worktree", "prune", "--expire=now")
			kept, err := filepath.Glob(filepath.Join(moved, ".git", "worktrees", "*"))
			require.NoError(t, err)
			require.Len(t, kept, 1, "the git data in the moved clone")
		})
	}
}

// A repair in the moved clone leaves the worktree that a person put in the place
// of the task as it is, once a sweep saw it.
func TestServo_sweep_unlinksAnotherWorktree(t *testing.T) {
	s, m, _ := stoppedRemoval(t)
	s.keepDays = new(int64(0))
	clone, moved := moveClone(t, s, m)
	s.sweep(t.Context())
	dir := s.taskPath(*m.Task)
	putWorktree(t, dir, clone, moved)
	s.sweep(t.Context())
	gitOf(t, moved).git("worktree", "repair")
	assert.Equal(t, "own", gitOf(t, dir).git("branch", "--show-current"))
}

// putWorktree puts a worktree of a new clone, on the branch own, at dir.
func putWorktree(t *testing.T, dir, clone, moved string) {
	t.Helper()
	gitOf(t, filepath.Dir(clone)).git("clone", "-q", moved, clone)
	require.NoError(t, os.RemoveAll(dir))
	own := filepath.Join(t.TempDir(), "own")
	gitOf(t, clone).git("worktree", "add", "-q", "-b", "own", own)
	gitOf(t, clone).git("worktree", "move", own, dir)
}

// A link that nobody can remove stops no step, and no removal moves it.
func TestServo_unlink_fails(t *testing.T) {
	s, m, temp := stoppedRemoval(t)
	clone, moved := moveClone(t, s, m)
	require.NoError(t, s.settleTask(t.Context(), *m.Task))
	require.NoError(t, os.Rename(moved, clone))
	sessions := filepath.Dir(temp)
	require.NoError(t, exec.Command("chmod", "500", sessions).Run())
	t.Cleanup(func() { assert.NoError(t, exec.Command("chmod", "700", sessions).Run()) })
	task, _, err := s.store.task(*m.Task)
	require.NoError(t, err)
	require.ErrorContains(t, s.sweepTask(t.Context(), task), "something is in the way at "+temp)
	dir := folderOf(t, s, stepIn(*m.Task, *m.Clone))
	assert.Empty(t, gitOf(t, dir).git("status", "--porcelain"))
}

// A sweep corrects the note of git on the folder of each task, also of one that
// stays for good, and a step that of its own, so that a prune drops no git data.
func TestServo_correctNote(t *testing.T) {
	for _, row := range []struct {
		name string
		do   func(t *testing.T, s *servo, m protocol.Start, note string) // brings the folder back with a wrong note
	}{
		{"a clone that was away", func(t *testing.T, s *servo, m protocol.Start, _ string) {
			clone, away := moveClone(t, s, m)
			require.NoError(t, s.settleTask(t.Context(), *m.Task))
			s.sweep(t.Context())
			require.NoError(t, os.Rename(away, clone))
		}},
		{"a git killed in the move of a new folder", func(t *testing.T, s *servo, m protocol.Start, note string) {
			require.NoError(t, s.settleTask(t.Context(), *m.Task))
			write(t, note, filepath.Join(s.cfg.Dir, "sessions", tempPrefix+"1", ".git")+"\n")
		}},
		{"an empty note", func(t *testing.T, s *servo, m protocol.Start, note string) {
			require.NoError(t, s.settleTask(t.Context(), *m.Task))
			write(t, note, "")
		}},
		{"a lost note", func(t *testing.T, s *servo, m protocol.Start, note string) {
			require.NoError(t, s.settleTask(t.Context(), *m.Task))
			require.NoError(t, os.Remove(note))
		}},
		{"a cut note", func(t *testing.T, s *servo, m protocol.Start, note string) {
			require.NoError(t, s.settleTask(t.Context(), *m.Task))
			write(t, note, filepath.Join(s.cfg.Dir, "sess"))
		}},
	} {
		for _, step := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, a step %v", row.name, step), func(t *testing.T) {
				s, m, temp := stoppedRemoval(t)
				s.keepDays = new(int64(0))
				note := filepath.Join(gitOf(t, temp).git("rev-parse", "--absolute-git-dir"), "gitdir")
				row.do(t, s, m, note)
				if step {
					folderOf(t, s, stepIn(*m.Task, *m.Clone))
				} else {
					s.sweep(t.Context())
				}
				pruneClone(t, s, m)
				assert.Equal(t, "work", gitOf(t, s.taskPath(*m.Task)).git("branch", "--show-current"))
			})
		}
	}
}

// A step can copy the folder of another task into its own, with its file .git.
// A broken note never gets the place of the copy, and still gets the right one.
func TestServo_correctNote_copyInAnotherTask(t *testing.T) {
	s, m, temp := stoppedRemoval(t)
	s.keepDays = new(int64(0))
	note := filepath.Join(gitOf(t, temp).git("rev-parse", "--absolute-git-dir"), "gitdir")
	other := uuid.NewV7()
	require.NoError(t, exec.Command("cp", "-R", temp, s.taskPath(other)).Run())
	for _, text := range []string{"", "/x", filepath.Join(s.cfg.Dir, "sessions", tempPrefix+"1", ".git") + "\n"} {
		write(t, note, text)
		require.NoError(t, s.correctNote(other))
		b, err := os.ReadFile(note)
		require.NoError(t, err)
		assert.Equal(t, text, string(b), "the note after a look at the copy")
	}
	require.NoError(t, s.settleTask(t.Context(), *m.Task))
	write(t, note, "")
	s.sweep(t.Context())
	pruneClone(t, s, m)
	assert.Equal(t, "work", gitOf(t, s.taskPath(*m.Task)).git("branch", "--show-current"))
	b, err := os.ReadFile(note)
	require.NoError(t, err)
	assert.Contains(t, string(b), filepath.Join("sessions", m.Task.String(), ".git"))
}

// The git folder of the worktree has another name when an older build made it,
// or when a step made it again at the place of the task.
func TestServo_settle_otherNames(t *testing.T) {
	for _, row := range []struct {
		name string
		of   func(task uuid.UUID) string
	}{
		{"an older build", func(uuid.UUID) string { return "-clone-" + uuid.NewV7().String() }},
		{"a step", func(task uuid.UUID) string { return task.String() }},
	} {
		// rename gives a stopped removal whose git folder has the name of row.
		rename := func(t *testing.T) (*servo, protocol.Start, string) {
			s, m, temp := stoppedRemoval(t)
			old := gitOf(t, temp).git("rev-parse", "--absolute-git-dir")
			gitDir := filepath.Join(filepath.Dir(old), row.of(*m.Task))
			require.NoError(t, os.Rename(old, gitDir))
			write(t, filepath.Join(temp, ".git"), "gitdir: "+gitDir+"\n")
			return s, m, gitDir
		}
		t.Run(row.name+", an empty note", func(t *testing.T) {
			s, m, gitDir := rename(t)
			require.NoError(t, s.settleTask(t.Context(), *m.Task))
			write(t, filepath.Join(gitDir, "gitdir"), "")
			dir := folderOf(t, s, stepIn(*m.Task, *m.Clone))
			pruneClone(t, s, m)
			assert.Equal(t, "work", gitOf(t, dir).git("branch", "--show-current"))
		})
		t.Run(row.name+", no clone", func(t *testing.T) {
			s, m, gitDir := rename(t)
			require.NoError(t, os.RemoveAll(gitDir))
			require.NoError(t, s.settleTask(t.Context(), *m.Task))
			assert.FileExists(t, filepath.Join(s.taskPath(*m.Task), "README.md"))
		})
	}
}

// A process can copy the folder of another task over the one that waits. The
// note of the other task stays as it is.
func TestServo_settle_gitFileOfAnotherTask(t *testing.T) {
	s, m, temp := stoppedRemoval(t)
	other := stepIn(uuid.NewV7(), *m.Clone)
	dir := folderOf(t, s, other)
	b, err := os.ReadFile(filepath.Join(dir, ".git"))
	require.NoError(t, err)
	write(t, filepath.Join(temp, ".git"), string(b))
	require.ErrorContains(t, s.settleTask(t.Context(), *m.Task), "is that of the folder "+other.Task.String())
	pruneClone(t, s, m)
	gitOf(t, dir).git("status")
}

// unusualClones are the clones that a person can leave in place of the one that
// the Servo made. Each do changes the one at clone, and gives its git folder.
var unusualClones = []struct {
	name string
	do   func(t *testing.T, clone string) string
}{
	{"a separate git folder", func(t *testing.T, clone string) string {
		gitDir := filepath.Join(t.TempDir(), "shop.git")
		gitOf(t, clone).git("init", "-q", "--separate-git-dir", gitDir)
		return gitDir
	}},
	{"a worktree", func(t *testing.T, clone string) string {
		return filepath.Join(worktreeInstead(t, clone), ".git")
	}},
	{"a clone that is elsewhere", func(t *testing.T, clone string) string {
		moved := filepath.Join(t.TempDir(), "moved")
		require.NoError(t, os.Rename(clone, moved))
		return filepath.Join(moved, ".git")
	}},
}

// worktreeInstead moves the clone away, puts a worktree of it in its place, and
// gives the new path of the clone.
func worktreeInstead(t *testing.T, clone string) string {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "repo")
	require.NoError(t, os.Rename(clone, repo))
	gitOf(t, repo).git("worktree", "add", "-q", "--detach", clone)
	return repo
}

// unusualRemoval is stoppedRemoval with a clone that do of unusualClones
// changed, and a repair of the folder of the task. It gives the note of git too.
func unusualRemoval(t *testing.T, do func(t *testing.T, clone string) string) (*servo, protocol.Start, string) {
	t.Helper()
	s, m, temp := stoppedRemoval(t)
	row, _, err := s.store.task(*m.Task)
	require.NoError(t, err)
	gitOf(t, filepath.Dir(temp)).git("--git-dir="+do(t, s.clonePath(row)), "worktree", "repair", temp)
	return s, m, filepath.Join(gitOf(t, temp).git("rev-parse", "--absolute-git-dir"), "gitdir")
}

// The folder comes back also when its git folder is not in the clone that the
// Servo made: the note of git says whose folder it is.
func TestServo_settle_unusualClone(t *testing.T) {
	for _, clone := range unusualClones {
		for _, row := range []struct {
			name    string
			unknown bool // nobody can tell whose the note is: only the person can give it to the folder
			do      func(t *testing.T, s *servo, m protocol.Start, note string)
		}{
			{"a removal that stopped", false, func(*testing.T, *servo, protocol.Start, string) {}},
			{"a kill before the move back", false, func(t *testing.T, s *servo, m protocol.Start, note string) {
				write(t, note, filepath.Join(s.taskPath(*m.Task), ".git")+"\n")
			}},
			{"a relative note", false, func(t *testing.T, s *servo, m protocol.Start, note string) {
				// Git writes a path with no link in it.
				from, err := filepath.EvalSymlinks(filepath.Dir(note))
				require.NoError(t, err)
				to, err := filepath.EvalSymlinks(s.removing(*m.Task))
				require.NoError(t, err)
				rel, err := filepath.Rel(from, to)
				require.NoError(t, err)
				write(t, note, rel+"/.git\n")
			}},
			{"an empty note", true, func(t *testing.T, _ *servo, _ protocol.Start, note string) { write(t, note, "") }},
			// A copy looks the same while the first data folder is away.
			{"a data folder that a person moved", true, func(t *testing.T, s *servo, _ protocol.Start, _ string) {
				away := t.TempDir() + `/a person's \new data`
				require.NoError(t, os.Rename(s.cfg.Dir, away))
				s.cfg.Dir = away
			}},
		} {
			t.Run(clone.name+", "+row.name, func(t *testing.T) {
				s, m, note := unusualRemoval(t, clone.do)
				row.do(t, s, m, note)
				if row.unknown {
					giveNote(t, keepsNote(t, s, m, note))
				}
				dir := folderOf(t, s, stepIn(*m.Task, *m.Clone))
				gitOf(t, dir).git("worktree", "prune", "--expire=now")
				assert.Equal(t, "work", gitOf(t, dir).git("branch", "--show-current"))
			})
		}
		t.Run(clone.name+", a copy of the data folder", func(t *testing.T) {
			s, m, note := unusualRemoval(t, clone.do)
			copied(t, s, m, note)
		})
	}
}

// A step does not run on a wrong note that nobody can correct: a prune in it
// would drop the git data of its folder.
func TestServo_taskDir_unknownNote(t *testing.T) {
	for _, clone := range unusualClones {
		for _, prefix := range []string{"", removePrefix} {
			t.Run(clone.name+", a note of "+prefix+"<task>", func(t *testing.T) {
				s, m, note := unusualRemoval(t, clone.do)
				require.NoError(t, s.settleTask(t.Context(), *m.Task))
				write(t, note, "/old/sessions/"+prefix+m.Task.String()+"/.git\n")
				_, err := s.taskDir(t.Context(), stepIn(*m.Task, *m.Clone))
				require.Error(t, err)
				giveNote(t, err)
				dir := folderOf(t, s, stepIn(*m.Task, *m.Clone))
				gitOf(t, dir).git("worktree", "prune", "--expire=now")
				assert.Equal(t, "work", gitOf(t, dir).git("branch", "--show-current"))
			})
		}
	}
}

// The note on a folder that is there is right, also for a step on a copy of the
// data folder: a prune drops nothing.
func TestServo_taskDir_copiedDataFolder(t *testing.T) {
	_, s, m := finishedShop(t)
	note := filepath.Join(gitOf(t, s.taskPath(*m.Task)).git("rev-parse", "--absolute-git-dir"), "gitdir")
	before, err := os.ReadFile(note)
	require.NoError(t, err)
	away := filepath.Join(t.TempDir(), "copy")
	require.NoError(t, exec.Command("cp", "-R", s.cfg.Dir, away).Run())
	s.cfg.Dir = away
	folderOf(t, s, stepIn(*m.Task, *m.Clone))
	after, err := os.ReadFile(note)
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after))
}

// With no git folder left to repair, the error says how to go on. A file .git of
// another task gets no word of a repair, which would take its git folder.
func TestServo_settle_replacedClone(t *testing.T) {
	// replace puts a clone whose .git is a file in place of the one of the Servo.
	replace := func(t *testing.T, s *servo, m protocol.Start) {
		row, _, err := s.store.task(*m.Task)
		require.NoError(t, err)
		clone := s.clonePath(row)
		require.NoError(t, os.RemoveAll(clone))
		gitOf(t, s.cfg.Dir).git("clone", "-q", "--separate-git-dir", filepath.Join(t.TempDir(), "shop.git"), *m.Clone, clone)
	}
	t.Run("a deleted clone", func(t *testing.T) {
		s, m, _ := stoppedRemoval(t)
		replace(t, s, m)
		_, command, ok := strings.Cut(s.settleTask(t.Context(), *m.Task).Error(), "or, when the git folder is gone or taken, run ")
		require.True(t, ok)
		require.NoError(t, exec.Command("sh", "-c", command).Run())
		assert.FileExists(t, filepath.Join(folderOf(t, s, stepIn(*m.Task, *m.Clone)), "README.md"))
	})
	t.Run("a deleted clone, and a folder in the way after the error", func(t *testing.T) {
		s, m, temp := stoppedRemoval(t)
		replace(t, s, m)
		_, command, ok := strings.Cut(s.settleTask(t.Context(), *m.Task).Error(), "or, when the git folder is gone or taken, run ")
		require.True(t, ok)
		require.NoError(t, os.MkdirAll(filepath.Join(s.taskPath(*m.Task), "cache"), 0o700))
		require.Error(t, exec.Command("sh", "-c", command).Run())
		assert.FileExists(t, filepath.Join(temp, "README.md"))
	})
	t.Run("a deleted clone, and a folder in the way", func(t *testing.T) {
		s, m, temp := stoppedRemoval(t)
		replace(t, s, m)
		require.NoError(t, os.MkdirAll(filepath.Join(s.taskPath(*m.Task), "cache"), 0o700))
		err := s.settleTask(t.Context(), *m.Task)
		require.ErrorContains(t, err, "the clone of "+temp+" was replaced")
		assert.NotContains(t, err.Error(), "mv ")
	})
	t.Run("the file .git of another task", func(t *testing.T) {
		s, m, temp := stoppedRemoval(t)
		b, err := os.ReadFile(filepath.Join(folderOf(t, s, stepIn(uuid.NewV7(), *m.Clone)), ".git"))
		require.NoError(t, err)
		write(t, filepath.Join(temp, ".git"), string(b))
		replace(t, s, m)
		require.ErrorContains(t, s.settleTask(t.Context(), *m.Task), "does not name the git folder of its task")
	})
}

// The command that the error gives brings the folder back, and takes no git folder
// that another folder has.
func TestServo_settle_replacedCloneCommand(t *testing.T) {
	for _, row := range []struct {
		name  string
		taken bool // another folder has the git folder that the file .git names
		do    func(t *testing.T, s *servo, m protocol.Start, note string) string
	}{
		{"a removal that stopped", false, func(_ *testing.T, _ *servo, _ protocol.Start, note string) string { return note }},
		{"a kill before the move back", false, func(t *testing.T, s *servo, m protocol.Start, note string) string {
			dir, err := filepath.EvalSymlinks(filepath.Dir(s.taskPath(*m.Task)))
			require.NoError(t, err)
			write(t, note, filepath.Join(dir, m.Task.String(), ".git")+"\n")
			return note
		}},
		{"another task on a copy of the clone", false, func(t *testing.T, s *servo, m protocol.Start, note string) string {
			dir, backup := folderOf(t, s, stepIn(uuid.NewV7(), *m.Clone)), filepath.Join(t.TempDir(), "backup")
			gitDir := filepath.Dir(note)
			require.NoError(t, exec.Command("cp", "-R", filepath.Dir(filepath.Dir(gitDir)), backup).Run())
			made := gitOf(t, dir).git("rev-parse", "--absolute-git-dir")
			text := "gitdir: " + filepath.Join(backup, "worktrees", filepath.Base(made)) + "\n"
			write(t, filepath.Join(dir, ".git"), text)
			t.Cleanup(func() {
				b, err := os.ReadFile(filepath.Join(dir, ".git"))
				require.NoError(t, err)
				assert.Equal(t, text, string(b), "the file .git of the other task")
			})
			return note
		}},
		{"a note that ends with the path of the folder", true, func(t *testing.T, _ *servo, _ protocol.Start, note string) string {
			b, err := os.ReadFile(note)
			require.NoError(t, err)
			write(t, note, "/x"+string(b))
			return note
		}},
		{"the file .git of another task from an older build", true, func(t *testing.T, s *servo, m protocol.Start, _ string) string {
			dir := folderOf(t, s, stepIn(uuid.NewV7(), *m.Clone))
			made := gitOf(t, dir).git("rev-parse", "--absolute-git-dir")
			old := filepath.Join(filepath.Dir(made), "-clone-"+uuid.NewV7().String())
			require.NoError(t, os.Rename(made, old))
			write(t, filepath.Join(dir, ".git"), "gitdir: "+old+"\n")
			write(t, filepath.Join(s.removing(*m.Task), ".git"), "gitdir: "+old+"\n")
			return filepath.Join(old, "gitdir")
		}},
		{"a relative note", true, func(t *testing.T, s *servo, m protocol.Start, note string) string {
			// As git writes it with worktree.useRelativePaths, with no link in it.
			to, err := filepath.EvalSymlinks(folderOf(t, s, stepIn(uuid.NewV7(), *m.Clone)))
			require.NoError(t, err)
			rel, err := filepath.Rel(filepath.Dir(note), to)
			require.NoError(t, err)
			write(t, note, rel+"/.git\n")
			return note
		}},
		{"a copy of the data folder", true, func(t *testing.T, s *servo, _ protocol.Start, note string) string {
			copyData(t, s)
			return note
		}},
		{"a copy of the data folder, an empty note", true, func(t *testing.T, s *servo, _ protocol.Start, note string) string {
			write(t, note, "")
			copyData(t, s)
			return note
		}},
		{"a copy of the data folder after a kill", true, func(t *testing.T, s *servo, m protocol.Start, note string) string {
			dir, err := filepath.EvalSymlinks(filepath.Dir(s.taskPath(*m.Task)))
			require.NoError(t, err)
			write(t, note, filepath.Join(dir, m.Task.String(), ".git")+"\n")
			copyData(t, s)
			return note
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			s, m, temp := stoppedRemoval(t)
			task, _, err := s.store.task(*m.Task)
			require.NoError(t, err)
			clone := s.clonePath(task)
			note := row.do(t, s, m, filepath.Join(gitOf(t, temp).git("rev-parse", "--absolute-git-dir"), "gitdir"))
			before, err := os.ReadFile(note)
			require.NoError(t, err)
			repo := worktreeInstead(t, clone)
			note = filepath.Join(repo, ".git", "worktrees", filepath.Base(filepath.Dir(note)), "gitdir")
			_, text, ok := strings.Cut(s.settleTask(t.Context(), *m.Task).Error(), "in the repository with its git folder, run ")
			require.True(t, ok)
			join, _, ok := strings.Cut(text, "; when this error stays, ")
			require.True(t, ok)
			_, move, ok := strings.Cut(text, "; or, when the git folder is gone or taken, run ")
			require.True(t, ok)
			// A process of an old step makes a folder after the error.
			late := s.taskPath(*m.Task)
			require.NoError(t, os.MkdirAll(filepath.Join(late, "cache"), 0o700))
			cmd := exec.Command("sh", "-c", join)
			cmd.Dir = repo
			out, err := cmd.CombinedOutput()
			assert.NoFileExists(t, filepath.Join(late, ".git"))
			require.NoError(t, os.RemoveAll(late))
			if row.taken {
				require.Error(t, err)
				require.NoError(t, exec.Command("sh", "-c", move).Run())
				assert.FileExists(t, filepath.Join(folderOf(t, s, stepIn(*m.Task, *m.Clone)), "README.md"))
				var after []byte
				after, err = os.ReadFile(note)
				require.NoError(t, err)
				assert.Equal(t, string(before), string(after))
				return
			}
			require.NoError(t, err, string(out))
			dir := folderOf(t, s, stepIn(*m.Task, *m.Clone))
			gitOf(t, dir).git("worktree", "prune", "--expire=now")
			assert.Equal(t, "work", gitOf(t, dir).git("branch", "--show-current"))
		})
	}
}

// A person can put a clone whose .git is a file in place of the one of the Servo,
// with no repair. A folder in its place stays usable. One that waits at its
// hidden name stays there, where its note names it: a prune keeps its git data.
func TestServo_taskDir_replacedClone(t *testing.T) {
	for _, hidden := range []bool{false, true} {
		t.Run(fmt.Sprintf("a removal that stopped %v", hidden), func(t *testing.T) {
			s, m, at := stoppedRemoval(t)
			if !hidden {
				require.NoError(t, s.settleTask(t.Context(), *m.Task))
				at = s.taskPath(*m.Task)
			}
			row, _, err := s.store.task(*m.Task)
			require.NoError(t, err)
			clone := s.clonePath(row)
			repo := worktreeInstead(t, clone)
			_, err = s.taskDir(t.Context(), stepIn(*m.Task, *m.Clone))
			if hidden {
				require.ErrorContains(t, err, "was replaced")
			} else {
				require.NoError(t, err)
			}
			gitOf(t, clone).git("worktree", "prune", "--expire=now")
			gitOf(t, repo).git("worktree", "repair", at)
			dir := folderOf(t, s, stepIn(*m.Task, *m.Clone))
			assert.Equal(t, "work", gitOf(t, dir).git("branch", "--show-current"))
		})
	}
}

// Git drops the git data of a folder that it cannot read at its note, so such a
// note is wrong too.
func TestServo_taskDir_unreadableNote(t *testing.T) {
	_, s, m := finishedShop(t)
	dir := s.taskPath(*m.Task)
	note := filepath.Join(gitOf(t, dir).git("rev-parse", "--absolute-git-dir"), "gitdir")
	old := t.TempDir()
	write(t, note, filepath.Join(old, "sessions", m.Task.String(), ".git")+"\n")
	require.NoError(t, exec.Command("chmod", "000", old).Run())
	t.Cleanup(func() { assert.NoError(t, exec.Command("chmod", "700", old).Run()) })
	folderOf(t, s, stepIn(*m.Task, *m.Clone))
	pruneClone(t, s, m)
	gitOf(t, dir).git("status")
}

// copyData moves s to a copy of its data folder.
func copyData(t *testing.T, s *servo) {
	t.Helper()
	away := filepath.Join(t.TempDir(), "copy")
	require.NoError(t, exec.Command("cp", "-R", s.cfg.Dir, away).Run())
	s.cfg.Dir = away
}

// copied moves s to a copy of its data folder, and checks that the end of the
// removal there leaves note, which is on the folder of the first one.
func copied(t *testing.T, s *servo, m protocol.Start, note string) {
	t.Helper()
	copyData(t, s)
	require.Error(t, keepsNote(t, s, m, note))
}

// giveNote runs the command that ends the text of err, as a person does.
func giveNote(t *testing.T, err error) {
	t.Helper()
	_, command, ok := strings.Cut(err.Error(), "to give it to this one, run ")
	require.True(t, ok, "a command in %v", err)
	require.NoError(t, exec.Command("sh", "-c", command).Run())
}

// keepsNote checks that the end of the removal fails, and leaves note. It gives
// the error.
func keepsNote(t *testing.T, s *servo, m protocol.Start, note string) error {
	t.Helper()
	before, err := os.ReadFile(note)
	require.NoError(t, err)
	refused := s.settleTask(t.Context(), *m.Task)
	require.ErrorContains(t, refused, "a copy of it in another data folder can share the git folder")
	after, err := os.ReadFile(note)
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after))
	return refused
}

// A Servo on a copy of the data folder leaves the notes of the first one, also a
// broken one, and also with no servo.db: the files .git of the copy still name
// its clone.
func TestServo_settle_copiedDataFolder(t *testing.T) {
	for _, broken := range []bool{false, true} {
		for _, noRow := range []bool{false, true} {
			t.Run(fmt.Sprintf("a broken note %v, no row %v", broken, noRow), func(t *testing.T) {
				s, m, temp := stoppedRemoval(t)
				note := filepath.Join(gitOf(t, temp).git("rev-parse", "--absolute-git-dir"), "gitdir")
				if broken {
					write(t, note, "")
				}
				if noRow {
					_, err := s.store.db.Exec(`DELETE FROM tasks`)
					require.NoError(t, err)
				}
				copied(t, s, m, note)
			})
		}
	}
}

// The note can name a data folder that is gone, as after a person moved it.
func TestServo_settle_noteOfAMovedDataFolder(t *testing.T) {
	s, m, temp := stoppedRemoval(t)
	note := filepath.Join(gitOf(t, temp).git("rev-parse", "--absolute-git-dir"), "gitdir")
	write(t, note, "/old/sessions/"+filepath.Base(temp)+"/.git\n")
	require.NoError(t, s.settleTask(t.Context(), *m.Task))
	pruneClone(t, s, m)
	assert.Equal(t, "work", gitOf(t, s.taskPath(*m.Task)).git("branch", "--show-current"))
}

// A copy of the folder at its place is not the one that git knows.
func TestServo_sweep_copyInTheWay(t *testing.T) {
	s, m, temp := stoppedRemoval(t)
	dir := s.taskPath(*m.Task)
	require.NoError(t, exec.Command("cp", "-R", temp, dir).Run())
	s.sweep(t.Context())
	assert.FileExists(t, filepath.Join(temp, "README.md"))
	assert.NoDirExists(t, filepath.Join(dir, m.Task.String()), "one folder in the other")
	assert.Contains(t, gitOf(t, temp).git("worktree", "list", "--porcelain"), removePrefix)
}

// A write in place can leave an empty note, and git then drops the git data. A
// second link to the old note shows that no write changed it.
func TestServo_settle_replacesTheNote(t *testing.T) {
	s, m, temp := stoppedRemoval(t)
	note := filepath.Join(gitOf(t, temp).git("rev-parse", "--absolute-git-dir"), "gitdir")
	old := filepath.Join(t.TempDir(), "old")
	require.NoError(t, os.Link(note, old))
	require.NoError(t, s.settleTask(t.Context(), *m.Task))
	b, err := os.ReadFile(old)
	require.NoError(t, err)
	assert.Contains(t, string(b), removePrefix, "the old note")
	b, err = os.ReadFile(note)
	require.NoError(t, err)
	assert.NotContains(t, string(b), removePrefix, "the new note")
	left, err := filepath.Glob(note + "?*")
	require.NoError(t, err)
	assert.Empty(t, left, "the temporary files")
}

// Git can move the folder and then fail to note its new place.
func TestServo_sweep_halfAMove(t *testing.T) {
	_, s, m := finishedShop(t)
	dir := s.taskPath(*m.Task)
	require.NoError(t, os.Rename(dir, s.removing(*m.Task)))
	assert.Equal(t, dir, folderOf(t, s, stepIn(*m.Task, *m.Clone)))
	s.sweep(t.Context())
	assert.NoDirExists(t, dir, "git knows the folder at its place")
}

// With no servo.db the folder still comes back, not a second one.
func TestServo_taskDir_stoppedRemovalWithNoRow(t *testing.T) {
	s, m, _ := stoppedRemoval(t)
	_, err := s.store.db.Exec(`DELETE FROM tasks`)
	require.NoError(t, err)
	assert.Equal(t, "work", gitOf(t, folderOf(t, s, stepIn(*m.Task, *m.Clone))).git("branch", "--show-current"))
}

// The end of the connection leaves no half of the end of a removal.
func TestServo_settle_connectionEnds(t *testing.T) {
	s, m, temp := stoppedRemoval(t)
	row, _, err := s.store.task(*m.Task)
	require.NoError(t, err)
	row.Removed = 7
	require.NoError(t, s.store.saveTask(row))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.NoError(t, s.settle(ctx, *m.Task))
	assert.NoDirExists(t, temp)
	list := gitOf(t, s.clonePath(row)).git("worktree", "list", "--porcelain")
	assert.NotContains(t, list, removePrefix)
}

// Only an empty folder goes from the place of the real one.
func TestServo_sweep_fileInTheWay(t *testing.T) {
	s, m, temp := stoppedRemoval(t)
	dir := s.taskPath(*m.Task)
	write(t, dir, "a result")
	s.sweep(t.Context())
	assert.FileExists(t, dir)
	assert.FileExists(t, filepath.Join(temp, "README.md"))
}

// The move back tells git the place of this folder only: the folder of another
// task, which a person moved, stays as it is. It needs no git.
func TestServo_sweep_movesBackOne(t *testing.T) {
	s, m, _ := stoppedRemoval(t)
	other := stepIn(uuid.NewV7(), *m.Clone)
	old := folderOf(t, s, other)
	require.NoError(t, os.Rename(old, filepath.Join(t.TempDir(), "kept")))
	require.NoError(t, os.Mkdir(old, 0o700))
	ran := captureGit(t)
	require.NoError(t, s.settleTask(t.Context(), *m.Task))
	assert.NoFileExists(t, ran, "a git of the move back")
	assert.NoFileExists(t, filepath.Join(old, ".git"))
	row, _, err := s.store.task(*m.Task)
	require.NoError(t, err)
	notes, err := filepath.Glob(filepath.Join(s.clonePath(row), ".git", "worktrees", "*", "gitdir"))
	require.NoError(t, err)
	var all []byte
	for _, note := range notes {
		b, rerr := os.ReadFile(note)
		require.NoError(t, rerr)
		all = append(all, b...)
	}
	assert.Contains(t, string(all), filepath.Join("sessions", m.Task.String(), ".git"))
	assert.NotContains(t, string(all), removePrefix)
}

// A folder with no file .git is a part of one whose files were going.
func TestServo_taskDir_halfFolderWithNoRow(t *testing.T) {
	s, m, temp := stoppedRemoval(t)
	_, err := s.store.db.Exec(`DELETE FROM tasks`)
	require.NoError(t, err)
	require.NoError(t, os.Remove(filepath.Join(temp, ".git")))
	next := stepIn(*m.Task, *m.Clone)
	_, err = s.sessionDir(t.Context(), next.Session, next)
	require.ErrorContains(t, err, "move it back from "+temp)
}

// A step whose folder is in its place does not wait for a git of another task.
func TestServo_taskDir_waitsForNoClone(t *testing.T) {
	_, s, m := finishedShop(t)
	unlock, err := s.lockKey(t.Context(), cloneKey("acme-git", "acme/shop"))
	require.NoError(t, err)
	defer unlock()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err = s.taskDir(ctx, stepIn(*m.Task, *m.Clone))
	require.NoError(t, err)
}

// A person can move the folder and leave a link: the folder is theirs now.
func TestServo_sweep_link(t *testing.T) {
	_, s, m := finishedShop(t)
	dir := s.taskPath(*m.Task)
	kept := filepath.Join(t.TempDir(), "kept")
	require.NoError(t, os.Rename(dir, kept))
	require.NoError(t, os.Symlink(kept, dir))
	s.sweep(t.Context())
	assert.Equal(t, dir, folderOf(t, s, stepIn(*m.Task, *m.Clone)))
	assert.FileExists(t, filepath.Join(dir, "README.md"))
}
