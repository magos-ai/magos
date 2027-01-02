package main

import (
	"os"
	"os/user"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// privateFolder takes only a data folder that no other user can open, and
// that has no folder above it that another user can write. A refusal names
// the owner or the mode, and the next step.
func TestPrivateFolder(t *testing.T) {
	me := os.Getuid()
	u, err := user.Current()
	require.NoError(t, err)
	own := "in a folder of your own"
	for _, tc := range []struct {
		name                  string
		parent, mode          os.FileMode
		uid                   int
		wantProblem, wantNext string // "" when the folder passes
	}{
		{"a folder of the user that only the user can open passes", 0o700, 0o700, me, "", ""},
		{"a folder that others can open is refused with its mode", 0o700, 0o755, me, "Other users can open the folder", "chmod 700"},
		{"a folder that its group can open is refused", 0o700, 0o750, me, "Other users can open the folder", "chmod 700"},
		{"a folder that others can write is refused with no chmod", 0o700, 0o777, me, "Other users can write the folder", own},
		{"a folder of another user is refused with its owner", 0o700, 0o700, me + 1, "belongs to the user " + u.Username, own},
		{"a folder in a folder that others can write is refused", 0o777, 0o700, me, "Other users can write the folder", own},
		{"a folder in a folder that its group can write is refused", 0o770, 0o700, me, "Other users can write the folder", own},
		{"a folder in a folder with the sticky bit is refused", os.ModeSticky | 0o777, 0o700, me, "Other users can write the folder", own},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parent := filepath.Join(shortDir(t), "parent")
			dir := filepath.Join(parent, "data")
			require.NoError(t, os.MkdirAll(dir, 0o700))
			require.NoError(t, os.Chmod(dir, tc.mode))
			require.NoError(t, os.Chmod(parent, tc.parent))
			t.Cleanup(func() { _ = os.Chmod(parent, 0o700) }) // shortDir removes it after.
			got, r := privateFolder(dir, tc.uid)
			if tc.wantProblem == "" {
				require.Nil(t, r, "the folder must pass")
				want, err := filepath.EvalSymlinks(dir)
				require.NoError(t, err)
				assert.Equal(t, want, got, "the folder that the role uses")
				return
			}
			require.NotNil(t, r, "the folder must be refused")
			assert.Contains(t, r.problem, tc.wantProblem, "the problem")
			assert.Contains(t, r.next, tc.wantNext, "the next step")
		})
	}
}

// The real /tmp belongs to root and has the sticky bit. A data folder there is
// refused also below a private folder: a harness reads a file of /tmp itself.
func TestPrivateFolderRefusesTmp(t *testing.T) {
	own, err := os.MkdirTemp("/tmp", "mg")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(own)) })
	dir := filepath.Join(own, "data")
	require.NoError(t, os.Mkdir(dir, 0o700))
	tmp, err := filepath.EvalSymlinks("/tmp")
	require.NoError(t, err)
	_, r := privateFolder(dir, os.Getuid())
	require.NotNil(t, r, "the folder must be refused")
	assert.Contains(t, r.problem, "Other users can write the folder "+tmp+",", "the problem")
}

// A link gives the real folder, so no one can point the link at another
// folder after the check; and the check reads the real folder.
func TestPrivateFolderFollowsALink(t *testing.T) {
	base := shortDir(t)
	target := filepath.Join(base, "target")
	require.NoError(t, os.Mkdir(target, 0o700))
	link := filepath.Join(base, "link")
	require.NoError(t, os.Symlink(target, link))
	got, r := privateFolder(link, os.Getuid())
	require.Nil(t, r, "a link to a private folder must pass")
	want, err := filepath.EvalSymlinks(target)
	require.NoError(t, err)
	assert.Equal(t, want, got, "the folder that the role uses")

	require.NoError(t, os.Chmod(target, 0o755))
	_, r = privateFolder(link, os.Getuid())
	require.NotNil(t, r, "a link to a folder that others can open must be refused")
	assert.Contains(t, r.problem, want, "the refusal names the real folder")
}
