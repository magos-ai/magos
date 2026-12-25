package servo

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// sessionDir gives the folder of the session sid that m starts: the folder of
// its task. A run of an older build has no task, and keeps the folder that it
// had: with no repository <Dir>/sessions/<sid>, made with the mode 0700, and
// else the clone of the repository. The end of ctx ends git.
func (s *servo) sessionDir(ctx context.Context, sid uuid.UUID, m protocol.Start) (string, error) {
	if m.Task != nil {
		return s.taskDir(ctx, m)
	}
	if m.Repository != nil && *m.Repository != "" {
		return s.repositoryDir(ctx, m)
	}
	dir := filepath.Join(s.cfg.Dir, "sessions", sid.String())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("make the folder of the session: %w", err)
	}
	return dir, nil
}

// repositoryDir gives the clone of the repository of m.
func (s *servo) repositoryDir(ctx context.Context, m protocol.Start) (string, error) {
	if m.Connector == nil || m.Clone == nil {
		return "", errors.New("the core sent no clone address: update the core")
	}
	return s.cloneDir(ctx, *m.Connector, *m.Repository, *m.Clone)
}

// checkFolder checks that the folder of the session that m started is
// there, as a resume needs: a new folder would hold none of the work of the
// session. It is <Dir>/sessions/<sid>, or the clone of the repository.
// The folder of a task needs no check here: taskDir makes none for a task
// that had one.
func (s *servo) checkFolder(m protocol.Start) error {
	if m.Task != nil {
		return nil
	}
	dir := filepath.Join(s.cfg.Dir, "sessions", m.Session.String())
	if hasRepository(m) {
		// The start made the clone, so its connector and its repository
		// are names of folders.
		dir = filepath.Join(s.cfg.Dir, "repos", *m.Connector, filepath.FromSlash(*m.Repository))
	}
	_, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("the folder %s of the session is gone", dir)
	}
	if err != nil {
		return fmt.Errorf("check the folder of the session: %w", err)
	}
	return nil
}
