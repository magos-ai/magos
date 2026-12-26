package servo

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An app that a process of the session opened with open is no process of the
// session, nor is a process that the app starts: they have the mark, and a
// child that the app forks has the XPC_SERVICE_NAME 0, as one of the session.
func TestSignalMarkedSparesAnOpenedApp(t *testing.T) {
	exe, err := os.Executable()
	require.NoError(t, err)
	// macOS hides the environment of /bin/bash, as that of Terminal.
	hidden := filepath.Join(t.TempDir(), "T.app", "Contents", "MacOS", "T")
	require.NoError(t, os.MkdirAll(filepath.Dir(hidden), 0o700))
	require.NoError(t, os.Symlink("/bin/bash", hidden))
	for _, tc := range []struct {
		name string
		argv []string
		env  []string
	}{
		{"an app", []string{exe}, []string{"MAGOS_FAKE_STRAY=app", "XPC_SERVICE_NAME=application.app.1.2"}},
		{"an app with a hidden environment", []string{hidden, "-c", `"$0"; true`, exe}, []string{"MAGOS_FAKE_STRAY=piped", "XPC_SERVICE_NAME=0"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sid := uuid.NewV7()
			cmd := exec.Command(tc.argv[0], tc.argv[1:]...)
			cmd.Env = append(harnessEnv(os.Environ(), sid), tc.env...)
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
			_, err := cmd.StdinPipe() // Its end, at the wait of cmd, ends the child.
			require.NoError(t, err)
			require.NoError(t, startReady(cmd))
			waited := waitedFor(t, cmd)

			n, err := signalMarked(sid, 0, syscall.SIGKILL)
			require.NoError(t, err)
			assert.Zero(t, n, "the groups that got the signal")
			require.NoError(t, syscall.Kill(cmd.Process.Pid, 0), "the app lives")
			assert.Empty(t, waited, "the app ended")
		})
	}
}
