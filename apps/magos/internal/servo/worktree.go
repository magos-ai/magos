package servo

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// baseRef is the ref of a clone that holds the commit that the last task
// started from. Only the Servo writes it: the refs of the remotes belong to the
// steps too, whose git can hold them.
const baseRef = "refs/magos/base"

// taskDir gives the folder of the task of m, <Dir>/sessions/<task id>, which
// each step of the task shares. The first step makes it, and a row in servo.db
// says that it is whole. A folder with no row stays as it is and gets its row:
// it can hold the work of a task. A task with a row never gets a second folder.
func (s *servo) taskDir(ctx context.Context, m protocol.Start) (string, error) {
	unlock, err := s.lockKey(ctx, "task:"+m.Task.String())
	if err != nil {
		return "", err
	}
	defer unlock()
	s.mu.Lock()
	row, found, err := s.store.task(*m.Task)
	s.mu.Unlock()
	if err != nil {
		return "", err
	}
	if row.removed > 0 {
		return "", errors.New(removedText(row.removed))
	}
	// A removal that stopped on its way can hold the folder, also when another
	// one is in its place.
	err = s.bringBack(ctx, row)
	if err != nil {
		return "", err
	}
	dir := s.taskPath(*m.Task)
	_, err = os.Stat(dir)
	switch gone := errors.Is(err, fs.ErrNotExist); {
	case gone && found:
		return "", fmt.Errorf("the folder %s of the task is gone", dir)
	case gone:
		err = s.makeTaskDir(ctx, m, dir)
		if err != nil {
			return "", err
		}
	case err != nil:
		return "", fmt.Errorf("check the folder of the task: %w", err)
	case found:
		return dir, nil
	}
	row.ended = time.Now().UnixMilli()
	if hasRepository(m) {
		row.connector, row.repository = *m.Connector, *m.Repository
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return dir, s.store.saveTask(row)
}

// bringBack puts the folder of the task of row back in its place, when a
// removal stopped on its way, and else corrects the note of git on it. The caller holds the lock of the task.
func (s *servo) bringBack(ctx context.Context, row taskRow) error {
	// Most steps find none, and wait for no git of another task.
	if _, err := os.Lstat(s.removing(row.task)); errors.Is(err, fs.ErrNotExist) {
		// A prune in the step would drop the git data of a wrong note.
		s.correctNote(row.task)
		return nil
	}
	unlock, err := s.lockKey(ctx, cloneKey(row.connector, row.repository))
	if err != nil {
		return err
	}
	defer unlock()
	return s.settle(ctx, row.task)
}

// taskPath is the folder of the task id.
func (s *servo) taskPath(id uuid.UUID) string {
	return filepath.Join(s.cfg.Dir, "sessions", id.String())
}

// makeTaskDir makes dir, the folder of the task of m: a worktree of its
// repository, or an empty folder.
func (s *servo) makeTaskDir(ctx context.Context, m protocol.Start, dir string) error {
	if m.Repository != nil && *m.Repository != "" {
		return s.makeWorktree(ctx, m, dir)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return fmt.Errorf("make the folder of the task: %w", err)
	}
	return nil
}

// makeWorktree makes dir a git worktree of the clone of the repository of m,
// with no branch, at the newest commit of the default branch of its address,
// not of a remote of the clone, which a step can change. It
// fetches that branch only: a fetch of each branch can fail for good, as when
// feat became feat/x. Git writes into a temporary folder of sessions, which
// moves to dir when it is whole: a git that outlives a killed Servo writes
// there, and the next start removes it.
func (s *servo) makeWorktree(ctx context.Context, m protocol.Start, dir string) error {
	clone, err := s.repositoryDir(ctx, m)
	if err != nil {
		return err
	}
	unlock, err := s.lockKey(ctx, cloneKey(*m.Connector, *m.Repository))
	if err != nil {
		return err
	}
	defer unlock()
	heads, err := s.repoGit(ctx, clone, "ls-remote", "--symref", "--", *m.Clone, "HEAD")
	if err != nil {
		return err
	}
	if heads == "" {
		return errors.New("the repository has no commit yet: push a first commit")
	}
	// A remote whose HEAD is no branch gives no line of a ref.
	from, branch := "HEAD", ""
	if ref, ok := strings.CutPrefix(heads, "ref: refs/heads/"); ok {
		branch, _, _ = strings.Cut(ref, "\t")
		from = "refs/heads/" + branch
	}
	_, err = s.repoGit(ctx, clone, "fetch", "--quiet", "--no-tags", "--no-recurse-submodules", "--", *m.Clone, "+"+from+":"+baseRef)
	if err != nil {
		return err
	}
	commit, err := s.repoGit(ctx, clone, "rev-parse", baseRef+"^{commit}")
	if err != nil {
		return err
	}
	if branch != "" {
		s.showNewest(ctx, clone, *m.Clone, branch)
	}
	// The clone holds the default branch, and git gives a branch to one folder
	// only: with no branch in the clone, a task can switch to it.
	if !s.worksInClone(m) {
		if _, err = s.repoGit(ctx, clone, "switch", "--quiet", "--detach"); err != nil {
			log.Printf("[WARN] the clone of %s keeps its branch: %v", *m.Repository, err)
		}
	}
	// Git names its folder of the worktree after temp: ownGitDir finds the task
	// by the end of the name.
	temp := filepath.Join(filepath.Dir(dir), tempPrefix+uuid.NewV7().String()+"-"+m.Task.String())
	defer func() {
		// Nothing is left to remove after the move.
		if rerr := os.RemoveAll(temp); rerr != nil {
			log.Printf("[WARN] remove the folder %s: %v", temp, rerr)
		}
	}()
	if _, err = s.repoGit(ctx, clone, "worktree", "add", "--quiet", "--detach", temp, commit); err != nil {
		return err
	}
	if err = os.Chmod(temp, 0o700); err != nil {
		return fmt.Errorf("make the folder of the task private: %w", err)
	}
	_, err = s.repoGit(ctx, clone, "worktree", "move", temp, dir)
	return err
}

// showNewest moves origin/<branch> of the clone to the commit of baseRef, so a
// step that compares its work with the branch sees the newest one. It moves
// nothing when origin is not at address. A git of a step can hold the ref, and
// the next fetch of a step moves it too, so an error only goes to the log.
func (s *servo) showNewest(ctx context.Context, clone, address, branch string) {
	// The command fails for a clone with no origin.
	if origin, err := s.repoGit(ctx, clone, "config", "--get", "remote.origin.url"); err != nil || origin != address {
		return
	}
	if _, err := s.repoGit(ctx, clone, "update-ref", "refs/remotes/origin/"+branch, baseRef); err != nil {
		log.Printf("[WARN] origin/%s of the clone %s stays: %v", branch, clone, err)
	}
}

// worksInClone reports whether a run of an older build, which has no task,
// works in the clone of the repository of m.
func (s *servo) worksInClone(m protocol.Start) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ses := range s.sessions {
		old := ses.run.start
		if !ses.ended && old.Task == nil && hasRepository(old) && *old.Connector == *m.Connector && *old.Repository == *m.Repository {
			return true
		}
	}
	return false
}

// hasRepository reports whether m names a repository and its connector.
func hasRepository(m protocol.Start) bool {
	return m.Repository != nil && *m.Repository != "" && m.Connector != nil
}

// cloneKey is the key of the lock that a caller holds around git in the clone
// of the repository.
func cloneKey(connector, repository string) string {
	return "clone:" + connector + "/" + repository
}

// repoGit runs git with args in dir, a clone or the folder of a task, with the
// config and the filters of the person, as LFS. It gives its stdout with no
// white space at its ends, or an error with the last line of its stderr.
func (s *servo) repoGit(ctx context.Context, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeoutCause(ctx, s.gitLimit, fmt.Errorf("git ran longer than %v", s.gitLimit))
	defer cancel()
	return s.runGit(ctx, dir, args...)
}

// runGit is repoGit with no limit, for a clone, which can take long.
func (s *servo) runGit(ctx context.Context, dir string, args ...string) (string, error) {
	s.usePath()
	env := append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL="+s.gitProtocols)
	stdout, stderr, err := runCommand(ctx, dir, append([]string{"git"}, args...), env)
	switch {
	case ctx.Err() != nil:
		return "", fmt.Errorf("git %s: %w", args[0], context.Cause(ctx))
	case errors.Is(err, exec.ErrNotFound):
		return "", errors.New("git is not on the PATH of the login shell")
	case err != nil:
		return "", errors.New(cmp.Or(lastLine(stderr), err.Error()))
	}
	return strings.TrimSpace(string(stdout)), nil
}
