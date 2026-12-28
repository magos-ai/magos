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

// removalStopped reports whether the folder of the task id is at the temporary
// place of a removal. The link that linkBack leaves there is no folder.
func (s *servo) removalStopped(id uuid.UUID) bool {
	_, err := os.Lstat(s.removing(id))
	return !errors.Is(err, fs.ErrNotExist) && !s.linked(id)
}

// linked reports whether the link of linkBack is at the temporary place of the
// folder of the task id.
func (s *servo) linked(id uuid.UUID) bool {
	to, err := os.Readlink(s.removing(id))
	return err == nil && to == id.String()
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
		if !ok || s.linked(id) {
			if cerr := s.correctNote(id); cerr != nil {
				log.Printf("[WARN] %v", cerr)
			}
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
			log.Printf("[WARN] the folder of the task %v stays: %v", row.Task, err)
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
	if err != nil || !slices.ContainsFunc(rows, func(r taskRow) bool { return r.Task == row.Task }) {
		return err
	}
	dir, temp := s.taskPath(row.Task), s.removing(row.Task)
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
	// Git writes a path with no link in it.
	was, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return fmt.Errorf("read the path of the folder: %w", err)
	}
	old := beforeMove{path: was, uncut: map[string]string{}}
	err = s.noWorktreeIn(ctx, dir, old)
	if err != nil {
		return err
	}
	// Git moves a folder into one that is there, also through the link of linkBack,
	// and a prune then drops the git data of the inner one. So the link goes, and
	// it comes back when the folder stays.
	err = s.correctNote(row.Task)
	if err != nil {
		return err
	}
	if s.linked(row.Task) {
		s.unlink(row.Task)
		defer func() {
			if _, serr := os.Lstat(dir); serr == nil {
				s.linkBack(row.Task)
			}
		}()
	}
	if _, err = os.Lstat(temp); !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(fmt.Errorf("something is in the way at %s", temp), err)
	}
	// The end of the connection does not stop the move: git can stop between
	// the folder and its note of the new place.
	_, err = s.repoGit(context.WithoutCancel(ctx), s.clonePath(row), "worktree", "move", dir, temp)
	if err == nil {
		err = s.noWorktreeIn(ctx, temp, old)
	}
	if err == nil {
		err = s.holdsNoWork(ctx, temp)
	}
	if err == nil {
		err = s.markRemoved(ctx, row.Task)
	}
	return errors.Join(err, s.settle(ctx, row.Task))
}

// lockFolder takes the locks of the folder of the task of row and of its clone.
// The caller calls the function that it gives.
func (s *servo) lockFolder(ctx context.Context, row taskRow) (func(), error) {
	unlock, err := s.lockKey(ctx, "task:"+row.Task.String())
	if err != nil {
		return nil, err
	}
	unlockClone, err := s.lockKey(ctx, cloneKey(row.Connector, row.Repository))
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
	return filepath.Join(s.cfg.Dir, "repos", row.Connector, filepath.FromSlash(row.Repository))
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
	i := slices.IndexFunc(rows, func(r taskRow) bool { return r.Task == id })
	if i < 0 {
		return errors.New("a step, a pause or a setting came during its removal")
	}
	rows[i].Removed = days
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

// settle ends the removal of the folder of the task id, and only corrects its
// note when none is on its way: the files go when the row says removed, and else the
// folder goes back to its place, also with no row. It runs to its end when ctx
// ends. The caller holds the locks of lockFolder.
func (s *servo) settle(ctx context.Context, id uuid.UUID) error {
	ctx = context.WithoutCancel(ctx)
	temp := s.removing(id)
	if !s.removalStopped(id) {
		return s.correctNote(id)
	}
	s.mu.Lock()
	row, _, err := s.store.task(id)
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if row.Removed == 0 {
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
		return errors.Join(err, s.notePlace(id, temp, temp))
	}
	// A folder that lost its file .git is only a part, and stays there.
	err = s.notePlace(id, temp, dir)
	if err != nil {
		return fmt.Errorf("move it back from %s: %w", temp, err)
	}
	err = os.Rename(temp, dir)
	if err != nil {
		return errors.Join(fmt.Errorf("move it back from %s: %w", temp, err), s.notePlace(id, temp, temp))
	}
	// This leaves the link when the git folder is gone.
	return s.correctNote(id)
}

// linkBack leaves a link to the folder of the task id at its temporary place,
// when the git folder is gone. A person can have moved the clone, and the note
// of git in it can still name that place: git drops the git data of a folder
// that is not at its note, and follows a link. The link stays when a git folder
// is back: it can be that of a backup, and the moved clone still needs the link.
// The folder is in its place also with no link, so an error only goes to the log.
func (s *servo) linkBack(id uuid.UUID) {
	if s.linked(id) {
		return
	}
	// A step and the sweep can both make it.
	if err := os.Symlink(id.String(), s.removing(id)); err != nil && !errors.Is(err, fs.ErrExist) {
		log.Printf("[WARN] a git worktree prune in a moved clone can drop the git data of the task %v: %v", id, err)
	}
}

// unlink removes the link of linkBack, when there is one. An error only goes to
// the log: a step does not need the link gone, and sweepTask looks again.
func (s *servo) unlink(id uuid.UUID) {
	if !s.linked(id) {
		return
	}
	// A step and the sweep can both remove it.
	if err := os.Remove(s.removing(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Printf("[WARN] the link to the folder of the task %v stays: %v", id, err)
	}
}

// notePlace writes into the git folder of the task id, whose folder is at, that
// its place is dir, as git worktree repair does: the file gitdir holds the path of .git.
// With no git folder, as after a delete of the clone, it only logs that. A
// broken file .git does not show that, and gives an error.
func (s *servo) notePlace(id uuid.UUID, at, dir string) error {
	gitDir, err := gitDirOf(filepath.Join(at, ".git"))
	if err != nil {
		return err
	}
	if gitDir == "" {
		return fmt.Errorf("the file .git of %s is a pipe or a socket", at)
	}
	name, sessions, err := noteOf(gitDir)
	replaced := errors.Is(err, syscall.ENOTDIR) // the .git of the clone is a file now
	if err != nil && !replaced && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	switch {
	case name == id.String() || name == removePrefix+id.String():
	case name != "":
		return fmt.Errorf("the git folder of %s is that of the folder %s", at, name)
	case !ownGitDir(gitDir, id):
		return fmt.Errorf("the file .git of %s does not name the git folder of its task", at)
	case replaced:
		return replacedClone(at, dir, gitDir)
	}
	if _, err = os.Stat(gitDir); errors.Is(err, fs.ErrNotExist) {
		log.Printf("[WARN] the git folder of %s is gone: %v", at, err)
		return nil
	}
	if !s.ownNote(gitDir, sessions) {
		// Not a git worktree repair: it writes into the folders of other tasks too.
		command := `printf '%s\n' ` + shellQuote(filepath.Join(at, ".git")) + " > " + shellQuote(filepath.Join(gitDir, "gitdir"))
		return fmt.Errorf("%s and a copy of it in another data folder can share the git folder %s: to give it to this one, run %s",
			at, gitDir, command)
	}
	// Git writes a path with no link in it.
	parent, err := filepath.EvalSymlinks(filepath.Dir(dir))
	if err != nil {
		return fmt.Errorf("read the path of the folder: %w", err)
	}
	err = replaceFile(filepath.Join(gitDir, "gitdir"), filepath.Join(parent, filepath.Base(dir), ".git")+"\n")
	if err != nil {
		return fmt.Errorf("note its place for git: %w", err)
	}
	return nil
}

// replacedClone is the error of notePlace for a clone whose .git is a file now.
// The git folder of at can be elsewhere, and be that of another task, or shared
// with a copy of the data folder, and git worktree repair takes it with no
// question, and writes into the folders of other tasks too. So the first command
// writes only the file .git of at, when the note names at or dir: the next step
// corrects the note. The person decides on each other note.
func replacedClone(at, dir, gitDir string) error {
	if at == dir {
		return fmt.Errorf("the clone of %s was replaced: free the place of the task, and the next step gives the commands", at)
	}
	// Git writes a path with no link in it.
	parent, err := filepath.EvalSymlinks(filepath.Dir(at))
	if err != nil {
		return fmt.Errorf("read the path of the folder: %w", err)
	}
	line := func(path string) string { return shellQuote(filepath.Join(parent, filepath.Base(path), ".git")) }
	own := `(cd "$(git rev-parse --git-common-dir)"/worktrees/` + shellQuote(filepath.Base(gitDir)) +
		" && grep -qxF -e " + line(at) + " -e " + line(dir) + " gitdir" +
		` && printf 'gitdir: %s\n' "$(pwd -P)" >| ` + shellQuote(filepath.Join(at, ".git")) + ")"
	return fmt.Errorf("the clone of %s was replaced: in the repository with its git folder, run %s;"+
		" when this error stays, another task or a copy of the data folder can have that git folder:"+
		" only if you know that none has, run git worktree repair %s,"+
		" which also writes the file .git of each other folder that the repository lists;"+
		" or, when the git folder is gone or taken, run test ! -e %s && mv %s %s",
		at, own, shellQuote(at), shellQuote(dir), shellQuote(at), shellQuote(dir))
}

// shellQuote gives s as one word of a shell.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// ownNote reports whether the note of git in gitDir, which names a folder of
// sessions, is on a folder of this data folder, and not of the one that a person
// copied it from: it names the sessions of this one, or gitDir is in a clone of
// this one. Else nobody can tell, also when sessions is gone: a person moved the
// data folder, or the first one is away for a time.
func (s *servo) ownNote(gitDir, sessions string) bool {
	// A folder that is gone, or that nobody can read, gives nil here and below,
	// which is the same as none.
	named, _ := os.Stat(sessions)
	own, _ := os.Stat(filepath.Join(s.cfg.Dir, "sessions"))
	if os.SameFile(named, own) {
		return true
	}
	repos, _ := os.Stat(filepath.Join(s.cfg.Dir, "repos"))
	for dir := filepath.Dir(gitDir); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if in, _ := os.Stat(dir); os.SameFile(in, repos) {
			return true
		}
	}
	return false
}

// noteOf gives the name of the folder that the note of git in gitDir names, and
// the folder that holds it. The name is "" for a note that does not say whose it
// is: an empty or a cut one, as git ends each with /.git and a new line, which
// gives no folder too, or one that names the temporary folder of makeWorktree.
func noteOf(gitDir string) (name, sessions string, err error) {
	b, err := os.ReadFile(filepath.Join(gitDir, "gitdir"))
	if err != nil {
		return "", "", fmt.Errorf("read the note of git on a place: %w", err)
	}
	at, whole := strings.CutSuffix(string(b), "/.git\n")
	if !whole {
		return "", "", nil
	}
	if !filepath.IsAbs(at) {
		// As git writes it with worktree.useRelativePaths.
		at = filepath.Join(gitDir, at)
	}
	name = filepath.Base(at)
	if strings.HasPrefix(name, tempPrefix) {
		name = ""
	}
	return name, filepath.Dir(at), nil
}

// ownGitDir reports whether the name of gitDir is one that git gives to the
// worktree of the task id. So a file .git that is cut, or that came with a copy
// of the folder of another task, does not count.
func ownGitDir(gitDir string, id uuid.UUID) bool {
	if filepath.Base(filepath.Dir(gitDir)) != "worktrees" {
		return false
	}
	name, made := strings.CutPrefix(filepath.Base(gitDir), "-clone-")
	if !made {
		// A step made the worktree again at its place.
		return strings.HasPrefix(name, id.String())
	}
	end, whole := strings.CutPrefix(name, id.String()+"-")
	// An older build gave no id of the task: such a name can be that of any.
	_, err := uuid.Parse(end)
	return err == nil && (whole || name != id.String())
}

// correctNote corrects the note of git on the folder of the task id, which is
// in its place, when the note is broken, or names a temporary place or one with
// no folder: the folder came back while its clone was away, a git was killed in
// its move, or a person moved the data folder. It needs
// no lock: only the sweep takes a folder away, each other move of it ends with
// the same note, and git moves no folder whose note is wrong. The error says why
// a wrong note stays.
func (s *servo) correctNote(id uuid.UUID) error {
	if s.removalStopped(id) {
		// The note names that one, and another folder is in its place.
		return nil
	}
	dir := s.taskPath(id)
	// A broken file .git gives "", which names no git folder of the task.
	gitDir, _ := gitDirOf(filepath.Join(dir, ".git"))
	if !ownGitDir(gitDir, id) {
		// A task with no repository has no note. A git worktree repair in a moved
		// clone would follow the link into a worktree that a person put here, whose
		// note names this place. A cut file .git, or that of another task, leads to
		// no such note.
		if gitDir != "" {
			if name, _, _ := noteOf(gitDir); name == id.String() {
				s.unlink(id)
			}
		}
		return nil
	}
	if _, err := os.Stat(gitDir); errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		// The clone is away, or one whose .git is a file is in its place. The
		// link also comes here after a kill in moveBack.
		s.linkBack(id)
		return nil
	}
	name, sessions, err := noteOf(gitDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s: %w", dir, err)
	}
	switch name {
	case "", removePrefix + id.String():
	case id.String():
		// The note is right when a folder is there: git drops nothing then. A
		// folder that nobody can read is none for git too.
		if _, err = os.Stat(filepath.Join(sessions, name, ".git")); err == nil {
			return nil
		}
	default:
		return nil
	}
	if err = s.notePlace(id, dir, dir); err != nil {
		return fmt.Errorf("correct the note of git on %s: %w", dir, err)
	}
	return nil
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

// beforeMove is what the looks of noWorktreeIn before and after the move of a
// folder share.
type beforeMove struct {
	path  string            // the path before the move, of the folder or of one in it
	uncut map[string]string // the text of each whole file .git with no new line, by the path of its folder
}

// noWorktreeIn gives an error when a folder below dir is a git worktree, which
// git status does not show under an ignored path. The file .git of a worktree
// names a git folder that holds commondir, and that of a submodule names one
// with none. A link .git can name the git folder itself. When that git folder is
// gone, or the file .git is cut, nobody can tell. The files .git know dir by its
// old path.
func (s *servo) noWorktreeIn(ctx context.Context, dir string, old beforeMove) error {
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
		if in, ok := strings.CutPrefix(gitDir, old.path+"/"); ok {
			gitDir = filepath.Join(dir, in)
		}
		if _, err = os.Stat(filepath.Join(gitDir, "HEAD")); err != nil {
			return fmt.Errorf("the git folder of %s: %w", filepath.Dir(path), err)
		}
		_, err = os.Stat(filepath.Join(gitDir, "commondir"))
		switch {
		case err == nil:
			return fmt.Errorf("the worktree %s is in it", filepath.Dir(path))
		case errors.Is(err, fs.ErrNotExist):
			in := filepath.Join(old.path, strings.TrimPrefix(filepath.Dir(path), dir))
			return s.notCut(ctx, path, gitDir, beforeMove{path: in, uncut: old.uncut})
		}
		return fmt.Errorf("the git folder of %s: %w", filepath.Dir(path), err)
	})
	if err != nil {
		return fmt.Errorf("look for worktrees: %w", err)
	}
	return nil
}

// notCut gives an error when the file .git at path can be the start of a longer
// one. Git ends the file with a new line. JGit and an old libgit2 do not, but
// they write the folder into the config of gitDir, its git folder. After the
// move, that config still names the old path, which is gone: a file is whole
// then only when the look before the move found the same text there.
func (s *servo) notCut(ctx context.Context, path, gitDir string, old beforeMove) error {
	if gitDir == path {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read a git file: %w", err)
	}
	if strings.HasSuffix(string(b), "\n") {
		return nil
	}
	if text, ok := old.uncut[old.path]; ok && text == string(b) {
		return nil
	}
	folder, err := os.Stat(old.path)
	if err != nil {
		return fmt.Errorf("the git file %s can be cut: %w", path, err)
	}
	// The command fails for a config with no such key.
	tree, err := s.repoGit(ctx, s.cfg.Dir, "config", "--file", filepath.Join(gitDir, "config"), "core.worktree")
	if err == nil && !filepath.IsAbs(tree) {
		tree = filepath.Join(gitDir, tree)
	}
	if named, serr := os.Stat(tree); err != nil || serr != nil || !os.SameFile(named, folder) {
		return fmt.Errorf("the git file %s can be cut", path)
	}
	old.uncut[old.path] = string(b)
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
