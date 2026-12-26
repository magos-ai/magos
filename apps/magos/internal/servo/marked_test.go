package servo

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// markedStray starts a stray in mode with the mark of the session sid and
// args, and gives it with a channel that gets the error of its wait. The
// stray ends with the test.
func markedStray(t *testing.T, mode string, sid uuid.UUID, args ...string) (*exec.Cmd, <-chan error) {
	t.Helper()
	cmd, err := strayCommand(mode, args...)
	require.NoError(t, err)
	cmd.Env = append(harnessEnv(os.Environ(), sid), "MAGOS_FAKE_STRAY="+mode)
	cmd.Dir = t.TempDir()
	require.NoError(t, startStray(cmd))
	waited, done := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(done)
		waited <- cmd.Wait()
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill() // It can have ended already.
		<-done
	})
	return cmd, waited
}

// A signal to the marked processes of a session reaches the groups of that
// session only: a process of another session lives, also when an argument
// of its command is the mark.
func Test_signalMarked(t *testing.T) {
	sid := uuid.NewV7()
	_, waited := markedStray(t, "stubborn", sid)
	other, otherWaited := markedStray(t, "stubborn", uuid.NewV7(), sessionMark(sid))

	n, err := signalMarked(sid, 0, 0)
	require.NoError(t, err)
	assert.Equal(t, 1, n, "the groups of the session")
	n, err = signalMarked(sid, 0, syscall.SIGKILL)
	require.NoError(t, err)
	assert.Equal(t, 1, n, "the groups that got the signal")
	select {
	case err = <-waited:
		require.Error(t, err, "SIGKILL ended the process")
	case <-time.After(waitLimit):
		require.FailNow(t, "the marked process still runs")
	}
	n, err = signalMarked(sid, 0, 0)
	require.NoError(t, err)
	assert.Zero(t, n, "the groups of the session after its end")
	require.NoError(t, syscall.Kill(other.Process.Pid, 0), "the process of another session lives")
	assert.Empty(t, otherWaited, "the process of another session ended")
}
