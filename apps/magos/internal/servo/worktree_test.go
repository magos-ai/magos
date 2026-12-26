package servo

import (
	"os"
	"path/filepath"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// shop makes a repository with one file and a Servo whose git reads it.
func shop(t *testing.T) (*testRepo, *servo) {
	t.Helper()
	repo := gitRepo(t)
	repo.commit(map[string]string{"README.md": "# shop\n"})
	return repo, cloneServo(t)
}

// stepIn is the start of a new step of the task in the repository at address.
func stepIn(task uuid.UUID, address string) protocol.Start {
	return protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Go.", Task: &task,
		Repository: new("acme/shop"), Connector: new("acme-git"), Clone: &address}
}

// folderOf gives the folder of the session that m starts.
func folderOf(t *testing.T, s *servo, m protocol.Start) string {
	t.Helper()
	dir, err := s.sessionDir(t.Context(), m.Session, m)
	require.NoError(t, err)
	return dir
}

// gitOf gives a repository of the test at dir, to run git there.
func gitOf(t *testing.T, dir string) *testRepo {
	t.Helper()
	return &testRepo{t: t, dir: dir}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
}

func TestServo_taskDir_sharesNoFile(t *testing.T) {
	repo, s := shop(t)
	a, b := uuid.NewV7(), uuid.NewV7()
	one, two := folderOf(t, s, stepIn(a, repo.url)), folderOf(t, s, stepIn(b, repo.url))
	assert.Equal(t, sessionFolder(s.cfg.Dir, a), one)
	assert.Equal(t, sessionFolder(s.cfg.Dir, b), two)
	write(t, filepath.Join(one, "new.txt"), "a")
	assert.NoFileExists(t, filepath.Join(two, "new.txt"))
	assert.FileExists(t, filepath.Join(two, "README.md"))
	info, err := os.Stat(one)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	left, err := os.ReadDir(filepath.Join(s.cfg.Dir, "sessions"))
	require.NoError(t, err)
	assert.Len(t, left, 2, "no temporary folder stays")
}

func TestServo_taskDir_secondStepSeesTheFile(t *testing.T) {
	repo, s := shop(t)
	for _, name := range []string{"a repository", "no repository"} {
		t.Run(name, func(t *testing.T) {
			task := uuid.NewV7()
			step := func() protocol.Start {
				m := stepIn(task, repo.url)
				if name == "no repository" {
					m.Repository, m.Connector, m.Clone = nil, nil, nil
				}
				return m
			}
			write(t, filepath.Join(folderOf(t, s, step()), "new.txt"), "a")
			assert.FileExists(t, filepath.Join(folderOf(t, s, step()), "new.txt"))
		})
	}
}

func TestServo_taskDir_startsFromTheNewestCommit(t *testing.T) {
	repo, s := shop(t)
	folderOf(t, s, stepIn(uuid.NewV7(), repo.url))
	newest := repo.commit(map[string]string{"b.txt": "b"})
	in := gitOf(t, folderOf(t, s, stepIn(uuid.NewV7(), repo.url)))
	assert.Equal(t, newest, in.git("rev-parse", "HEAD"))
	assert.Equal(t, newest, in.git("rev-parse", "origin/main"))
	assert.Equal(t, "HEAD", in.git("rev-parse", "--abbrev-ref", "HEAD"), "no branch")
}

func TestServo_taskDir_afterABranchBecameAFolder(t *testing.T) {
	repo, s := shop(t)
	repo.git("branch", "feat")
	folderOf(t, s, stepIn(uuid.NewV7(), repo.url))
	repo.git("branch", "-D", "feat")
	repo.git("branch", "feat/x")
	assert.DirExists(t, folderOf(t, s, stepIn(uuid.NewV7(), repo.url)))
}

func TestServo_taskDir_switchesToTheDefaultBranch(t *testing.T) {
	repo, s := shop(t)
	in := gitOf(t, folderOf(t, s, stepIn(uuid.NewV7(), repo.url)))
	in.git("switch", "-q", "main")
	assert.Equal(t, "main", in.git("rev-parse", "--abbrev-ref", "HEAD"))
}

func TestServo_taskDir_keepsTheFilters(t *testing.T) {
	repo, s := shop(t)
	repo.commit(map[string]string{".gitattributes": "*.up filter=up\n", "a.up": "word\n"})
	clone, err := s.cloneDir(t.Context(), "acme-git", "acme/shop", repo.url)
	require.NoError(t, err)
	gitOf(t, clone).git("config", "filter.up.smudge", "tr a-z A-Z")
	b, err := os.ReadFile(filepath.Join(folderOf(t, s, stepIn(uuid.NewV7(), repo.url)), "a.up"))
	require.NoError(t, err)
	assert.Equal(t, "WORD\n", string(b))
}

func TestServo_taskDir_emptyRepository(t *testing.T) {
	repo := gitRepo(t)
	s := cloneServo(t)
	m := stepIn(uuid.NewV7(), repo.url)
	_, err := s.sessionDir(t.Context(), m.Session, m)
	require.EqualError(t, err, "the repository has no commit yet: push a first commit")
	repo.commit(map[string]string{"a.txt": "a"})
	assert.FileExists(t, filepath.Join(folderOf(t, s, m), "a.txt"), "a new step after the first commit")
}

func TestServo_taskDir_failedFetch(t *testing.T) {
	repo, s := shop(t)
	folderOf(t, s, stepIn(uuid.NewV7(), repo.url))
	away := repo.dir + ".away"
	require.NoError(t, os.Rename(repo.dir, away))
	m := stepIn(uuid.NewV7(), repo.url)
	_, err := s.sessionDir(t.Context(), m.Session, m)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "exit status", "the reason is the line of git")
	assert.NoDirExists(t, sessionFolder(s.cfg.Dir, *m.Task))
	require.NoError(t, os.Rename(away, repo.dir))
	assert.DirExists(t, folderOf(t, s, m), "a new step once the source is back")
}

func TestServo_taskDir_folderWithNoRowStays(t *testing.T) {
	repo, s := shop(t)
	task := uuid.NewV7()
	write(t, filepath.Join(folderOf(t, s, stepIn(task, repo.url)), "work.txt"), "a")
	_, err := s.store.db.Exec(`DELETE FROM tasks`)
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(folderOf(t, s, stepIn(task, repo.url)), "work.txt"))
	row, ok, err := s.store.task(task)
	require.NoError(t, err)
	require.True(t, ok, "the row is back")
	assert.Equal(t, "acme-git", row.Connector)
	assert.Equal(t, "acme/shop", row.Repository)
	assert.Positive(t, row.Ended)
}

func TestServo_taskDir_goneFolderFails(t *testing.T) {
	for _, own := range []bool{true, false} {
		dir, f := t.TempDir(), listen(t)
		m := claudeStart()
		m.Task = &m.Session
		folder := sessionFolder(dir, m.Session)
		putRun(t, dir, run{start: m, hid: uuid.NewV7().String(), own: own})
		store := openTestStore(t, dir)
		require.NoError(t, store.saveTask(taskRow{Task: m.Session, Ended: 1}))
		require.NoError(t, store.Close())
		got := restart(t, dir, f, fakeHarness(t, "claude", "chat"))
		got.p.bodies(1, m.Session, failed("the folder "+folder+" of the task is gone"))
		assert.NoDirExists(t, folder, "own %v", own)
		got.stop()
	}
}

func TestServo_taskDir_removedFolder(t *testing.T) {
	_, s := shop(t)
	m := protocol.Start{Session: uuid.NewV7()}
	m.Task = &m.Session
	for days, want := range map[int64]string{1: "1 day", 7: "7 days"} {
		require.NoError(t, s.store.saveTask(taskRow{Task: m.Session, Ended: 1, Removed: days}))
		_, err := s.sessionDir(t.Context(), m.Session, m)
		require.EqualError(t, err, "Magos removed the folder of this task, as no step ran in it for "+want)
	}
}

func TestNewServo_removesTemporaryFolders(t *testing.T) {
	dir := t.TempDir()
	old, kept := filepath.Join(dir, "sessions", ".clone-x", "a"), filepath.Join(dir, "sessions", "b")
	require.NoError(t, os.MkdirAll(old, 0o700))
	require.NoError(t, os.MkdirAll(kept, 0o700))
	newTestServo(t, Config{Dir: dir})
	assert.NoDirExists(t, filepath.Dir(old))
	assert.DirExists(t, kept)
}

func TestServo_sessionDir_oldRunKeepsTheClone(t *testing.T) {
	repo, s := shop(t)
	old := stepIn(uuid.NewV7(), repo.url)
	old.Task = nil
	addRun(t, s, run{start: old})
	clone := folderOf(t, s, old)
	assert.Equal(t, filepath.Join(s.cfg.Dir, "repos", "acme-git", "acme", "shop"), clone)
	folderOf(t, s, stepIn(uuid.NewV7(), repo.url))
	assert.Equal(t, "main", gitOf(t, clone).git("rev-parse", "--abbrev-ref", "HEAD"), "the branch of the old run")
	s.mu.Lock()
	s.sessions[old.Session].ended = true
	s.mu.Unlock()
	folderOf(t, s, stepIn(uuid.NewV7(), repo.url))
	assert.Equal(t, "HEAD", gitOf(t, clone).git("rev-parse", "--abbrev-ref", "HEAD"), "after the end of the old run")
}

// The end of a session, and a reset, give its task the time that it ended.
func TestServoStore_endOfATask(t *testing.T) {
	for name, end := range map[string]func(*servoStore, run) error{
		"an ended": func(st *servoStore, r run) error {
			return st.numbered(protocol.Event{Seq: 1, Session: r.start.Session, At: 500, Body: failed("x")},
				&runWrite{sid: r.start.Session, end: true, task: r.start.Task, at: 500})
		},
		"a reset": func(st *servoStore, _ run) error { return st.reset(uuid.NewV7()) },
	} {
		t.Run(name, func(t *testing.T) {
			st := openTestStore(t, t.TempDir())
			r := sampleRun()
			r.start.Task = new(uuid.NewV7())
			require.NoError(t, st.saveRun(runWrite{sid: r.start.Session, row: &r}))
			other := uuid.NewV7()
			for _, task := range []uuid.UUID{*r.start.Task, other} {
				require.NoError(t, st.saveTask(taskRow{Task: task, Ended: 1}))
			}
			require.NoError(t, end(st, r))
			row, _, err := st.task(*r.start.Task)
			require.NoError(t, err)
			assert.GreaterOrEqual(t, row.Ended, int64(500))
			row, _, err = st.task(other)
			require.NoError(t, err)
			assert.EqualValues(t, 1, row.Ended, "another task")
		})
	}
}

func TestServo_hello_tasks(t *testing.T) {
	s := newTestServo(t, Config{Dir: t.TempDir()})
	assert.Equal(t, new(true), s.hello().Tasks)
}

// The refs of the clone belong to the steps too: what one leaves there, or
// what it does now, stops no new task.
func TestServo_taskDir_whateverTheRefsOfTheClone(t *testing.T) {
	for name, do := range map[string]func(repo *testRepo, clone *testRepo){
		"a step fetches now": func(_, clone *testRepo) {
			write(clone.t, filepath.Join(clone.dir, ".git", "refs", "remotes", "origin", "main.lock"), "")
		},
		"the default branch became a folder": func(repo, _ *testRepo) {
			repo.git("branch", "-m", "main", "next")
			repo.git("branch", "-m", "next", "main/next")
		},
		"another name of the remote": func(_, clone *testRepo) { clone.git("remote", "rename", "origin", "upstream") },
		"a fork is origin": func(_, clone *testRepo) {
			clone.git("remote", "set-url", "origin", "file://"+clone.t.TempDir())
		},
	} {
		t.Run(name, func(t *testing.T) {
			repo, s := shop(t)
			clone, err := s.cloneDir(t.Context(), "acme-git", "acme/shop", repo.url)
			require.NoError(t, err)
			do(repo, gitOf(t, clone))
			newest := repo.commit(map[string]string{"b.txt": "b"})
			in := gitOf(t, folderOf(t, s, stepIn(uuid.NewV7(), repo.url)))
			assert.Equal(t, newest, in.git("rev-parse", "HEAD"))
		})
	}
}

func TestServo_taskDir_repositoryWithNoConnector(t *testing.T) {
	repo, s := shop(t)
	m := stepIn(uuid.NewV7(), repo.url)
	m.Connector, m.Clone = nil, nil
	_, err := s.sessionDir(t.Context(), m.Session, m)
	require.EqualError(t, err, "the core sent no clone address: update the core")
	assert.NoDirExists(t, s.taskPath(*m.Task))
}

func TestServo_repoGit_limit(t *testing.T) {
	repo, s := shop(t)
	s.gitLimit = time.Nanosecond
	_, err := s.repoGit(t.Context(), repo.dir, "status")
	require.EqualError(t, err, "git status: git ran longer than 1ns")
}
