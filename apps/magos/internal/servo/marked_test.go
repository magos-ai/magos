package servo

import (
	"os"
	"syscall"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// markedStray starts a stray in mode with the mark of the session sid and
// the variables env, and gives the channel of waitedFor.
func markedStray(t *testing.T, mode string, sid uuid.UUID, env ...string) <-chan error {
	t.Helper()
	cmd, err := strayCommand(mode)
	require.NoError(t, err)
	cmd.Env = append(append(harnessEnv(os.Environ(), sid), "MAGOS_FAKE_STRAY="+mode), env...)
	cmd.Dir = t.TempDir()
	require.NoError(t, startReady(cmd))
	return waitedFor(t, cmd)
}

// A signal to the marked processes of a session reaches the groups of that
// session only: a process of another session lives, also when an argument
// of its command is the mark. A shell of the session gives its children the
// XPC_SERVICE_NAME 0 on macOS, not the name of the Servo.
func TestSignalMarked(t *testing.T) {
	sid := uuid.NewV7()
	t.Setenv("XPC_SERVICE_NAME", "servo")
	waited := markedStray(t, "stubborn", sid, "XPC_SERVICE_NAME=0")
	other, err := strayCommand("stubborn", sessionMark(sid))
	require.NoError(t, err)
	require.NoError(t, startReady(other))
	otherWaited := waitedFor(t, other)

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

// A Servo that a process of the session started signals no group of its own.
func TestSignalMarkedSparesTheServo(t *testing.T) {
	sid := uuid.NewV7()
	cmd, err := strayCommand("signals", sid.String())
	require.NoError(t, err)
	cmd.Env = append(harnessEnv(os.Environ(), sid), "MAGOS_FAKE_STRAY=signals")
	require.NoError(t, cmd.Run(), "the stray that signals its own session")
}
