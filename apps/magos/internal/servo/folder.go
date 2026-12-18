package servo

import (
	"context"
	"errors"
	"fmt"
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
