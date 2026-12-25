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

// sweep removes the folder of each finished task that holds no work.
func (s *servo) sweep(ctx context.Context) {
	rows, _, err := s.finished()
	if err != nil {
		log.Printf("[WARN] %v", err)
		return
	}
	for _, row := range rows {
		if ctx.Err() != nil {
			return
		}
		if err := s.sweepTask(ctx, row.task); err != nil && ctx.Err() == nil {
			log.Printf("[WARN] the folder of the task %v stays: %v", row.task, err)
		}
	}
}

// finished gives the row of each task whose folder can go by the setting, and
// the days of the setting: no run and no pause, and its last session ended
// that long ago, or its last pause. With no setting, or with 0 days, it gives
// none.
func (s *servo) finished() ([]taskRow, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.store.markPaused(s.pausedTasks, time.Now().UnixMilli())
	if err != nil || s.keepDays == nil || *s.keepDays == 0 {
		return nil, 0, err
	}
	days := *s.keepDays
	rows, err := s.store.finished(time.Now().Add(-time.Duration(days) * 24 * time.Hour).UnixMilli())
	return rows, days, err
}

// sweepTask removes the folder of the task id, when it holds no work. It reads
// the state of the task again under its lock: a start that took the lock first
// keeps the folder, and one that waits finds it removed. The folder leaves its
// place whole before its files go, so no kill and no failure leaves half a
// folder to a step: the next start of the Servo removes what is left. The error
// says why the folder stays, or what is left of it.
func (s *servo) sweepTask(ctx context.Context, id uuid.UUID) error {
	unlock, err := s.lockKey(ctx, "task:"+id.String())
	if err != nil {
		return err
	}
	defer unlock()
	rows, days, err := s.finished()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(rows, func(r taskRow) bool { return r.task == id })
	if i < 0 {
		return nil
	}
	row, dir := rows[i], s.taskPath(id)
	if _, err = os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		// Someone else removed it: the next step says that it is gone.
		return nil
	}
	unlockClone, err := s.lockKey(ctx, cloneKey(row.connector, row.repository))
	if err != nil {
		return err
	}
	defer unlockClone()
	err = s.removable(ctx, dir)
	if err != nil {
		return err
	}
	// The end of the connection does not stop a removal.
	ctx = context.WithoutCancel(ctx)
	clone := filepath.Join(s.cfg.Dir, "repos", row.connector, filepath.FromSlash(row.repository))
	temp := filepath.Join(filepath.Dir(dir), tempPrefix+uuid.NewV7().String())
	if _, err = s.repoGit(ctx, clone, "worktree", "move", dir, temp); err != nil {
		return err
	}
	row.removed = days
	err = s.markTask(row)
	if err != nil {
		return err
	}
	// Git gives a branch to one folder only: the folder lets go of its own
	// before its files go, as a kill can leave a part of it.
	if _, err = s.repoGit(ctx, temp, "update-ref", "--no-deref", "HEAD", "HEAD"); err != nil {
		log.Printf("[WARN] the folder %s keeps its branch: %v", temp, err)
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

// markTask stores the row of a task, with s.mu held.
func (s *servo) markTask(row taskRow) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.saveTask(row)
}

// removable gives nil when the folder dir of a task holds no work that goes
// with it, and else the reason why it stays: a file that git does not hold, a
// commit on no branch, or another worktree in it. An ignored file, as a build,
// is no work. Git counts the untracked files also when the config of the person
// hides them.
func (s *servo) removable(ctx context.Context, dir string) error {
	err := noWorktreeIn(ctx, dir)
	if err != nil {
		return err
	}
	// The command fails for a HEAD that is no branch.
	if _, err = s.repoGit(ctx, dir, "symbolic-ref", "-q", "HEAD"); err != nil {
		holds, herr := s.repoGit(ctx, dir, "for-each-ref", "--contains", "HEAD", "--count=1", "refs/heads", "refs/remotes", baseRef)
		if herr != nil {
			return herr
		}
		if holds == "" {
			return errors.New("no branch holds its commit")
		}
	}
	// The last check, right before the folder goes: a process can still write.
	changed, err := s.repoGit(ctx, dir, "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return err
	}
	if changed != "" {
		return errors.New("it has files that no commit holds")
	}
	return nil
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
		if _, err = os.Stat(filepath.Join(gitDir, "commondir")); err == nil {
			return fmt.Errorf("the worktree %s is in it", filepath.Dir(path))
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("look for worktrees: %w", err)
	}
	return nil
}
