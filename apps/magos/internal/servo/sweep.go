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
	"syscall"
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

// sweep ends each removal that stopped on its way, corrects the notes of git on
// the folders of all tasks, and removes the folder of each finished task that
// holds no work.
func (s *servo) sweep(ctx context.Context) {
	// Not a glob: the data folder can hold the characters of a pattern.
	entries, err := os.ReadDir(filepath.Join(s.cfg.Dir, "sessions"))
	if err != nil {
		log.Printf("[WARN] look for the removals that stopped: %v", err)
	}
	for _, e := range entries {
		name, ok := strings.CutPrefix(e.Name(), removePrefix)
		id, perr := uuid.Parse(name)
		if perr != nil || ctx.Err() != nil {
			continue
		}
		if !ok {
			s.correctNote(id)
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
	// A step can have come since the sweep read its list: it holds its run
	// before it takes the lock.
	s.mu.Lock()
	rows, _, err := s.finished()
	s.mu.Unlock()
	if err != nil || !slices.ContainsFunc(rows, func(r taskRow) bool { return r.task == row.task }) {
		return err
	}
	dir, temp := s.taskPath(row.task), s.removing(row.task)
	info, err := os.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// Someone else removed it: the next step says that it is gone.
		return nil
	case err != nil:
		return fmt.Errorf("check the folder: %w", err)
	case !info.IsDir():
		return errors.New("a person put a link or a file in its place")
	}
	err = s.holdsNoWork(ctx, dir)
	if err != nil {
		return err
	}
	err = noWorktreeIn(ctx, dir, dir)
	if err != nil {
		return err
	}
	// Git writes a path with no link in it.
	was, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return fmt.Errorf("read the path of the folder: %w", err)
	}
	// The end of the connection does not stop the move: git can stop between
	// the folder and its note of the new place.
	_, err = s.repoGit(context.WithoutCancel(ctx), s.clonePath(row), "worktree", "move", dir, temp)
	if err == nil {
		err = noWorktreeIn(ctx, temp, was)
	}
	if err == nil {
		err = s.holdsNoWork(ctx, temp)
	}
	if err == nil {
		err = s.markRemoved(ctx, row.task)
	}
	return errors.Join(err, s.settle(ctx, row.task))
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
// folder goes back to its place, also with no row. It runs to its end when ctx
// ends. The caller holds the locks of lockFolder.
func (s *servo) settle(ctx context.Context, id uuid.UUID) error {
	ctx = context.WithoutCancel(ctx)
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
	if row.removed == 0 {
		return s.moveBack(id)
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
	if _, err = s.repoGit(ctx, s.clonePath(row), "worktree", "remove", temp); err != nil {
		log.Printf("[WARN] git still lists the folder %s: %v", temp, err)
	}
	log.Printf("[INFO] removed the folder of the task %v", id)
	return nil
}

// moveBack puts the folder of the task id back in its place. It does not use
// git worktree move, which moves into a folder that is there, nor git worktree
// repair, which writes into the folders of other tasks too. The note of git
// names the place only when it is free, and before the rename, so after a kill
// between them this runs again. When the folder stays, the note names it where
// it is: git drops the git data of a folder that is not at its note.
func (s *servo) moveBack(id uuid.UUID) error {
	dir, temp := s.taskPath(id), s.removing(id)
	// A process of an old step can have made its folder again. This removes
	// only an empty folder, and no file.
	err := syscall.Rmdir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		err = fmt.Errorf("move it back from %s: something else is at %s: %w", temp, dir, err)
		return errors.Join(err, notePlace(temp, temp))
	}
	// A folder that lost its file .git is only a part, and stays there.
	err = notePlace(temp, dir)
	if err != nil {
		return fmt.Errorf("move it back from %s: %w", temp, err)
	}
	err = os.Rename(temp, dir)
	if err != nil {
		return errors.Join(fmt.Errorf("move it back from %s: %w", temp, err), notePlace(temp, temp))
	}
	return nil
}

// notePlace writes into the git folder of the worktree at that its place is
// dir, as git worktree repair does: the file gitdir holds the path of .git.
// With no git folder, as after a delete of the clone, it only logs that. A
// broken file .git does not show that, and gives an error.
func notePlace(at, dir string) error {
	gitDir, err := gitDirOf(filepath.Join(at, ".git"))
	if err != nil {
		return err
	}
	if gitDir == "" {
		return fmt.Errorf("the file .git of %s is a pipe or a socket", at)
	}
	note := filepath.Join(gitDir, "gitdir")
	_, err = os.Stat(note)
	if errors.Is(err, fs.ErrNotExist) {
		if !namesWorktree(gitDir) {
			return fmt.Errorf("the file .git of %s names no worktree of a task", at)
		}
		// A git folder that lost only its note gets a new one.
		_, err = os.Stat(gitDir)
		if errors.Is(err, fs.ErrNotExist) {
			log.Printf("[WARN] the git folder of %s is gone: %v", at, err)
			return nil
		}
	}
	if err != nil {
		return fmt.Errorf("find the note of git on its place: %w", err)
	}
	// Git writes a path with no link in it.
	parent, err := filepath.EvalSymlinks(filepath.Dir(dir))
	if err != nil {
		return fmt.Errorf("read the path of the folder: %w", err)
	}
	err = replaceFile(note, filepath.Join(parent, filepath.Base(dir), ".git")+"\n")
	if err != nil {
		return fmt.Errorf("note its place for git: %w", err)
	}
	return nil
}

// namesWorktree reports whether gitDir is a whole path of the git folder of a
// task: makeWorktree gives it a name that ends with a UUID.
func namesWorktree(gitDir string) bool {
	name := filepath.Base(gitDir)
	_, err := uuid.Parse(name[max(0, len(name)-len(uuid.UUID{}.String())):])
	return err == nil && filepath.Base(filepath.Dir(gitDir)) == "worktrees"
}

// correctNote corrects the note of git on the folder of the task id, which is
// in its place, when the note is broken or names a temporary place: the folder
// came back while its clone was away, or a git was killed in its move. It needs
// no lock: only the sweep takes a folder away, each other move of it ends with
// the same note, and git moves no folder whose note is wrong.
func (s *servo) correctNote(id uuid.UUID) {
	if _, err := os.Lstat(s.removing(id)); !errors.Is(err, fs.ErrNotExist) {
		// The note names that one, and another folder is in its place.
		return
	}
	dir := s.taskPath(id)
	gitDir, err := gitDirOf(filepath.Join(dir, ".git"))
	if err != nil || !namesWorktree(gitDir) {
		// A task with no repository has no note.
		return
	}
	if _, err = os.Stat(gitDir); err != nil {
		// The clone is away.
		return
	}
	b, err := os.ReadFile(filepath.Join(gitDir, "gitdir"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Printf("[WARN] read the note of git on %s: %v", dir, err)
		return
	}
	// Git ends the note so. One with another end is lost, empty or cut.
	at, whole := strings.CutSuffix(string(b), "/.git\n")
	name := filepath.Base(at)
	if name != removePrefix+id.String() {
		// Such a note does not say whose it is, and a step can have copied the
		// folder of another task into this one.
		if whole && !strings.HasPrefix(name, tempPrefix) {
			return
		}
		if !s.onlyFolderOf(gitDir) {
			log.Printf("[WARN] the note of git on %s is broken, and another folder can own it: %s", dir, gitDir)
			return
		}
	}
	if err = notePlace(dir, dir); err != nil {
		log.Printf("[WARN] correct the note of git on %s: %v", dir, err)
	}
}

// onlyFolderOf reports whether one folder of sessions, and surely not more,
// names gitDir as its git folder.
func (s *servo) onlyFolderOf(gitDir string) bool {
	sessions := filepath.Join(s.cfg.Dir, "sessions")
	entries, err := os.ReadDir(sessions)
	if err != nil {
		return false
	}
	n := 0
	for _, e := range entries {
		if e.Type().IsRegular() {
			continue
		}
		folder := filepath.Join(sessions, e.Name())
		other, err := gitDirOf(filepath.Join(folder, ".git"))
		if err != nil {
			// A folder with no .git names none. One that moves now, or whose
			// .git nobody can read, can be the owner.
			if _, serr := os.Lstat(folder); serr == nil && errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return false
		}
		// A cut .git names the start of the path.
		if other != "" && strings.HasPrefix(gitDir, other) {
			n++
		}
	}
	return n == 1
}

// replaceFile gives the file path the content text. A full disk or a power
// loss leaves the old content or the new one, never a part.
func replaceFile(path, text string) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("make a temporary file: %w", err)
	}
	_, err = f.WriteString(text)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		return errors.Join(fmt.Errorf("replace %s: %w", path, err), os.Remove(f.Name()))
	}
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
// with none. A link .git can name the git folder itself. When that git folder is
// gone, nobody can tell. The files .git know dir by its path was.
func noWorktreeIn(ctx context.Context, dir, was string) error {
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
		gitDir, err := gitDirOf(path)
		if err != nil || gitDir == "" {
			return err
		}
		if in, ok := strings.CutPrefix(gitDir, was+"/"); ok {
			gitDir = filepath.Join(dir, in)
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

// gitDirOf gives the git folder that path names, a file .git or a link, and ""
// for a pipe or a socket, whose read can wait for good. A file that names
// nothing gives an error: nobody can tell what it named.
func gitDirOf(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("read a git file: %w", err)
	}
	if info.IsDir() {
		return path, nil
	}
	if !info.Mode().IsRegular() {
		return "", nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read a git file: %w", err)
	}
	gitDir := strings.TrimSpace(strings.TrimPrefix(string(b), "gitdir:"))
	if gitDir == "" {
		return "", fmt.Errorf("the git file %s is empty", path)
	}
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(filepath.Dir(path), gitDir)
	}
	return gitDir, nil
}
