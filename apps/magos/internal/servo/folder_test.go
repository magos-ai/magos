package servo

import (
	"os"
	"path/filepath"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// A session with no repository gets a folder of its own, which only the
// person can open.
func TestSessionDirOfItsOwn(t *testing.T) {
	s, err := newServo(Config{Dir: t.TempDir()})
	require.NoError(t, err)
	for _, repo := range []*string{nil, new("")} {
		sid := uuid.NewV7()
		dir, err := s.sessionDir(t.Context(), sid, protocol.Start{Repository: repo})
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(s.cfg.Dir, "sessions", sid.String()), dir)
		info, err := os.Stat(dir)
		require.NoError(t, err)
		assert.True(t, info.IsDir(), "a folder")
		assert.Equal(t, os.FileMode(0o700), info.Mode().Perm(), "the mode of the folder")
	}
}
