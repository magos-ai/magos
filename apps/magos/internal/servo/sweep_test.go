package servo

import (
	"os"
	"os/exec"
	"path/filepath"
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
	row.ended = time.Now().Add(-ago).UnixMilli()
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
			require.NoError(t, s.store.saveTask(taskRow{task: *m.Task, ended: 1}))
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
			assert.Zero(t, got.removed, "the mark of the row")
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
	require.FileExists(t, filepath.Join(dir, "cache", "module", ".git"))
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
		return err == nil && time.Since(time.UnixMilli(row.ended)) < 24*time.Hour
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
