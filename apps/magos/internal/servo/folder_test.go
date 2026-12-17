package servo

import (
	"os"
	"path/filepath"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A session with no repository gets a folder of its own, which only the
// person can open.
func TestSessionDirOfItsOwn(t *testing.T) {
	s, err := newServo(Config{Dir: t.TempDir()})
	require.NoError(t, err)
	for _, repo := range []*string{nil, new("")} {
		sid := uuid.NewV7()
		dir, err := s.sessionDir(sid, repo)
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(s.cfg.Dir, "sessions", sid.String()), dir)
		info, err := os.Stat(dir)
		require.NoError(t, err)
		assert.True(t, info.IsDir(), "a folder")
		assert.Equal(t, os.FileMode(0o700), info.Mode().Perm(), "the mode of the folder")
	}
}

// The file checkouts gives the folder of a repository. A missing file or line
// and a path that is no absolute folder each give the text that says what to
// do.
func TestCheckout(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "My Code", "magos")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	file := filepath.Join(root, "a-file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	const repo = "magos-ai/magos"
	for _, tc := range []struct {
		name    string
		content *string
		want    string
		wantErr string
	}{
		{"CRLF, a comment, the case and a space", new("# mine\r\n\r\nMagos-AI/Magos " + dir + "\r\n"), dir, ""},
		{"a tab", new("magos-ai/magos\t" + dir + "\n"), dir, ""},
		{"no line", new("a/b /x\n"), "", "no checkout"},
		{"no file", nil, "", "no checkout"},
		{"a relative path", new(repo + " rel/x\n"), "", "rel/x"},
		{"a file", new(repo + " " + file + "\n"), "", file},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "checkouts")
			if tc.content != nil {
				require.NoError(t, os.WriteFile(path, []byte(*tc.content), 0o600))
			}
			got, err := checkout(path, repo)
			switch tc.wantErr {
			case "":
				require.NoError(t, err)
				assert.Equal(t, tc.want, got)
			case "no checkout":
				require.EqualError(t, err, "this Servo has no checkout of magos-ai/magos: "+
					"add the line `magos-ai/magos /path/to/checkout` to `"+path+"`")
			default:
				require.EqualError(t, err, "the checkout of magos-ai/magos in "+path+" is "+tc.wantErr+": give the absolute path of a folder")
			}
		})
	}
}
