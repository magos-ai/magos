package servo

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// settings takes the setting of the core, nil from a core that sends none, and
// looks for folders to remove. The caller holds s.mu.
func (s *servo) settings(v *protocol.Settings) {
	s.keepDays = nil
	if v != nil {
		s.keepDays = &v.KeepTaskDays
	}
	s.wakeSweeper()
}

// setPausedTasks takes the paused tasks of the core, whose folders stay. The
// caller holds s.mu.
func (s *servo) setPausedTasks(tasks []uuid.UUID) {
	s.pausedTasks = tasks
	if err := s.store.markPaused(tasks, time.Now().UnixMilli()); err != nil {
		log.Printf("[WARN] %v", err)
	}
	s.wakeSweeper()
}

// wakeSweeper lets the sweeper look now. It never waits.
func (s *servo) wakeSweeper() {
	select {
	case s.sweepNow <- struct{}{}:
	default:
		// A signal waits already.
	}
}

// sweeper removes the folders of the finished tasks: after the welcome, after
// each change of the setting or of the paused tasks, and each sweepEvery. It
// runs only while a connection lives, which ends ctx: the setting can change
// while the Servo is away.
func (s *servo) sweeper(ctx context.Context) {
	tick := time.NewTicker(s.sweepEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.sweepNow:
		case <-tick.C:
		}
		s.sweep(ctx)
	}
}

// removePrefix starts the name of the folder of a task in sessions while its
// removal runs. The id of the task follows.
const removePrefix = ".remove-"

// removing is the place of the folder of the task id while its removal runs.
func (s *servo) removing(id uuid.UUID) string {
	return filepath.Join(s.cfg.Dir, "sessions", removePrefix+id.String())
}

// sweep ends each removal that stopped on its way, and removes the folder of
// each finished task that holds no work.
func (s *servo) sweep(ctx context.Context) {
	// Not a glob: the data folder can hold the characters of a pattern.
	entries, err := os.ReadDir(filepath.Join(s.cfg.Dir, "sessions"))
	if err != nil {
		log.Printf("[WARN] look for the removals that stopped: %v", err)
	}
	for _, e := range entries {
		name, ok := strings.CutPrefix(e.Name(), removePrefix)
		id, perr := uuid.Parse(name)
		if !ok || perr != nil || ctx.Err() != nil {
			continue
		}
		if serr := s.settleTask(ctx, id); serr != nil && ctx.Err() == nil {
			log.Printf("[WARN] the removal of the folder of the task %v does not end: %v", id, serr)
		}
	}
	s.mu.Lock()
	rows, _, err := s.finished()
	s.mu.Unlock()
	if err != nil {
		log.Printf("[WARN] %v", err)
		return
	}
	for _, row := range rows {
		if ctx.Err() != nil {
			return
		}
		if err := s.sweepTask(ctx, row); err != nil && ctx.Err() == nil {
			log.Printf("[WARN] the folder of the task %v stays: %v", row.task, err)
		}
	}
}

// finished gives the row of each task whose folder can go by the setting, and
// the days of the setting: no run and no pause, and its last session ended
// that long ago, or its last pause. With no setting, or with 0 days, it gives
// none. The caller holds s.mu.
func (s *servo) finished() ([]taskRow, int64, error) {
	err := s.store.markPaused(s.pausedTasks, time.Now().UnixMilli())
	if err != nil || s.keepDays == nil || *s.keepDays == 0 {
		return nil, 0, err
	}
	days := *s.keepDays
	rows, err := s.store.finished(time.Now().Add(-time.Duration(days) * 24 * time.Hour).UnixMilli())
	return rows, days, err
}

// sweepTask removes the folder of the task of row, when it holds no work. The
// folder leaves its place whole: from then on, nothing that names its path
// writes into it. The checks run again there, and only then markRemoved
// decides. settle does what the row says, so a kill at any point leaves no half
// folder to a step. The error says why the folder stays, or what is left of it.
func (s *servo) sweepTask(ctx context.Context, row taskRow) error {
	unlock, err := s.lockFolder(ctx, row)
	if err != nil {
		return err
	}
	defer unlock()
	dir, temp := s.taskPath(row.task), s.removing(row.task)
	if _, err = os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		// Someone else removed it: the next step says that it is gone.
		return nil
	}
	err = s.holdsNoWork(ctx, dir)
	if err != nil {
		return err
	}
	// Its last check here, as it can take long. It does not run again at the
	// new place, where the path in a file .git can be false.
	err = noWorktreeIn(ctx, dir)
	if err != nil {
		return err
	}
	// The end of the connection stops no git here: settle needs its result.
	whole := context.WithoutCancel(ctx)
	if _, err = s.repoGit(whole, s.clonePath(row), "worktree", "move", dir, temp); err != nil {
		return err
	}
	err = s.holdsNoWork(whole, temp)
	if err == nil {
		err = s.markRemoved(ctx, row.task)
	}
	return errors.Join(err, s.settle(whole, row.task))
}

// lockFolder takes the locks of the folder of the task of row and of its clone.
// The caller calls the function that it gives.
func (s *servo) lockFolder(ctx context.Context, row taskRow) (func(), error) {
	unlock, err := s.lockKey(ctx, "task:"+row.task.String())
	if err != nil {
		return nil, err
	}
	unlockClone, err := s.lockKey(ctx, cloneKey(row.connector, row.repository))
	if err != nil {
		unlock()
		return nil, err
	}
	return func() {
		unlockClone()
		unlock()
	}, nil
}

// clonePath is the clone of the repository of the task of row.
func (s *servo) clonePath(row taskRow) string {
	return filepath.Join(s.cfg.Dir, "repos", row.connector, filepath.FromSlash(row.repository))
}

// markRemoved notes in the row of the task id that its folder is removed, when
// the task is still a finished one. A step, a pause and a setting change under
// the same s.mu, so one that came before the mark keeps the folder. So does the
// end of the connection, ctx: the setting can change from then on.
func (s *servo) markRemoved(ctx context.Context, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return errors.New("the connection to the core ended during its removal")
	}
	rows, days, err := s.finished()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(rows, func(r taskRow) bool { return r.task == id })
	if i < 0 {
		return errors.New("a step, a pause or a setting came during its removal")
	}
	rows[i].removed = days
	return s.store.saveTask(rows[i])
}

// settleTask is settle for a caller that holds no lock.
func (s *servo) settleTask(ctx context.Context, id uuid.UUID) error {
	s.mu.Lock()
	row, _, err := s.store.task(id)
	s.mu.Unlock()
	if err != nil {
		return err
	}
	unlock, err := s.lockFolder(ctx, row)
	if err != nil {
		return err
	}
	defer unlock()
	return s.settle(ctx, id)
}

// settle ends the removal of the folder of the task id, and does nothing when
// none is on its way: the files go when the row says removed, and else the
// folder goes back to its place. The caller holds the locks of lockFolder.
func (s *servo) settle(ctx context.Context, id uuid.UUID) error {
	temp := s.removing(id)
	if _, err := os.Lstat(temp); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	s.mu.Lock()
	row, _, err := s.store.task(id)
	s.mu.Unlock()
	if err != nil {
		return err
	}
	clone := s.clonePath(row)
	if row.removed == 0 {
		if _, err = s.repoGit(ctx, clone, "worktree", "move", temp, s.taskPath(id)); err != nil {
			return fmt.Errorf("move it back from %s: %w", temp, err)
		}
		return nil
	}
	// Git gives a branch to one folder only: the folder lets go of its own
	// before its files go, as a part of it can stay. With no .git in it, git
	// would take a repository above it.
	if _, err = os.Lstat(filepath.Join(temp, ".git")); err == nil {
		if _, err = s.repoGit(ctx, temp, "update-ref", "--no-deref", "HEAD", "HEAD"); err != nil {
			log.Printf("[WARN] the folder %s keeps its branch: %v", temp, err)
		}
	}
	err = removeTree(temp)
	if err != nil {
		return err
	}
	// Not a prune: it drops the git data of each folder that a person moved.
	if _, err = s.repoGit(ctx, clone, "worktree", "remove", temp); err != nil {
		log.Printf("[WARN] git still lists the folder %s: %v", temp, err)
	}
	log.Printf("[INFO] removed the folder of the task %v", id)
	return nil
}

// holdsNoWork gives nil when git shows no work in dir, the folder of a task,
// that goes with it, and else the reason why it stays: a file that no commit
// holds, or a commit on no branch. An ignored file, as a build, is no work.
func (s *servo) holdsNoWork(ctx context.Context, dir string) error {
	head, err := s.repoGit(ctx, dir, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	// The command fails for a HEAD that is no branch.
	if _, err = s.repoGit(ctx, dir, "symbolic-ref", "-q", "HEAD"); err != nil {
		holds, herr := s.repoGit(ctx, dir, "for-each-ref", "--contains", head, "--count=1", "refs/heads", "refs/remotes", baseRef)
		if herr != nil {
			return herr
		}
		if holds == "" {
			return errors.New("no branch holds its commit")
		}
	}
	files, err := s.repoGit(ctx, dir, "ls-files", "-v", "-z")
	if err != nil {
		return err
	}
	for f := range strings.SplitSeq(files, "\x00") {
		if hidden(dir, f) {
			return fmt.Errorf("git is told to show no change of its file %s", f[2:])
		}
	}
	// Git counts the untracked files also when the config of the person hides
	// them.
	changed, err := s.repoGit(ctx, dir, "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return err
	}
	if changed != "" {
		return errors.New("it has files that no commit holds")
	}
	// A commit since the first line leaves no changed file.
	now, err := s.repoGit(ctx, dir, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if now != head {
		return errors.New("a commit came during its checks")
	}
	return nil
}

// hidden reports whether git status can hide a change of a file of dir, by f,
// its line of git ls-files -v: a small letter is assume-unchanged, and S is
// skip-worktree, which a sparse checkout gives to each file that is not there.
func hidden(dir, f string) bool {
	if len(f) < 3 {
		return false
	}
	if f[0] == 'S' {
		_, err := os.Lstat(filepath.Join(dir, f[2:]))
		return !errors.Is(err, fs.ErrNotExist)
	}
	return f[0] >= 'a' && f[0] <= 'z'
}

// noWorktreeIn gives an error when a folder below dir is a git worktree, which
// git status does not show under an ignored path. The file .git of a worktree
// names a git folder that holds commondir, and that of a submodule names one
// with none. When that git folder is gone, nobody can tell.
func noWorktreeIn(ctx context.Context, dir string) error {
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case ctx.Err() != nil:
			return context.Cause(ctx)
		case e.Name() != ".git" || filepath.Dir(path) == dir:
			return nil
		case e.IsDir():
			return fs.SkipDir
		}
		// A read of a pipe would never end. A link can name a file.
		if info, serr := os.Stat(path); serr == nil && !info.Mode().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read a git file: %w", err)
		}
		gitDir := strings.TrimSpace(strings.TrimPrefix(string(b), "gitdir:"))
		if !filepath.IsAbs(gitDir) {
			gitDir = filepath.Join(filepath.Dir(path), gitDir)
		}
		if _, err = os.Stat(gitDir); err != nil {
			return fmt.Errorf("the git folder of %s: %w", filepath.Dir(path), err)
		}
		_, err = os.Stat(filepath.Join(gitDir, "commondir"))
		switch {
		case err == nil:
			return fmt.Errorf("the worktree %s is in it", filepath.Dir(path))
		case errors.Is(err, fs.ErrNotExist):
			return nil
		}
		return fmt.Errorf("the git folder of %s: %w", filepath.Dir(path), err)
	})
	if err != nil {
		return fmt.Errorf("look for worktrees: %w", err)
	}
	return nil
}
