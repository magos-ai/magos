package sqlite

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrationsAreNumbered(t *testing.T) {
	require.NoError(t, checkNumbers([]string{"0002_b.sql", "0001_a.sql"}))
	err := checkNumbers([]string{"0001_a.sql", "0003_b.sql"})
	require.ErrorContains(t, err, "0002", "a gap must fail and name 0002")
	require.Error(t, checkNumbers([]string{"0001_a.sql", "0001_b.sql"}), "a copy must fail")
}

// A relative path must not read as a URI host: file://rel/servo.db is refused.
func TestOpenTakesARelativePath(t *testing.T) {
	migrations := fstest.MapFS{"0001_init.sql": {Data: []byte("CREATE TABLE x (a INTEGER);")}}
	t.Chdir(t.TempDir())
	require.NoError(t, os.Mkdir("rel", 0o700))
	db, err := Open("rel/servo.db", migrations)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	info, err := os.Stat("rel/servo.db")
	require.NoError(t, err, "the file at its path")
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "the mode of the file")
}

// A path with a character that a URI gives a meaning, as ?, # or %, opens
// the file at that path, with the mode 0600.
func TestOpenTakesThePathAsItIs(t *testing.T) {
	migrations := fstest.MapFS{"0001_init.sql": {Data: []byte("CREATE TABLE x (a INTEGER);")}}
	for _, name := range []string{"q?mark", "pct%41", "hash#x"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), name, "servo.db")
			require.NoError(t, os.Mkdir(filepath.Dir(path), 0o700))
			db, err := Open(path, migrations)
			require.NoError(t, err)
			require.NoError(t, db.Close())
			info, err := os.Stat(path)
			require.NoError(t, err, "the file at its path")
			assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "the mode of the file")
		})
	}
}
