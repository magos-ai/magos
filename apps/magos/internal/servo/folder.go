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

// sessionDir gives the folder of the session sid that m starts. With no
// repository it is <Dir>/sessions/<sid>, made with the mode 0700; else it is
// the clone of the repository. The end of ctx ends the clone.
func (s *servo) sessionDir(ctx context.Context, sid uuid.UUID, m protocol.Start) (string, error) {
	if m.Repository != nil && *m.Repository != "" {
		if m.Connector == nil || m.Clone == nil {
			return "", errors.New("the core sent no clone address: update the core")
		}
		return s.cloneDir(ctx, *m.Connector, *m.Repository, *m.Clone)
	}
	dir := filepath.Join(s.cfg.Dir, "sessions", sid.String())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("make the folder of the session: %w", err)
	}
	return dir, nil
}

// checkFolder checks that the folder of the session that m started is
// there, as a resume needs: a new folder would hold none of the work of the
// session. It is <Dir>/sessions/<sid>, or the clone of the repository.
func (s *servo) checkFolder(m protocol.Start) error {
	dir := filepath.Join(s.cfg.Dir, "sessions", m.Session.String())
	if m.Repository != nil && *m.Repository != "" && m.Connector != nil {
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
