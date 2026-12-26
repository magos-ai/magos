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
// the variables env, and gives it as waitedFor does.
func markedStray(t *testing.T, mode string, sid uuid.UUID, env ...string) (*exec.Cmd, <-chan error) {
	t.Helper()
	cmd, err := strayCommand(mode)
	require.NoError(t, err)
	cmd.Env = append(append(harnessEnv(os.Environ(), sid), "MAGOS_FAKE_STRAY="+mode), env...)
	require.NoError(t, startReady(cmd))
	return cmd, waitedFor(t, cmd)
}

// A signal to the marked processes of a session reaches the groups of that
// session only: a process of another session lives, also when an argument
// of its command is the mark, and so does an app that a process of the
// session opened, as launchd starts it.
func TestSignalMarked(t *testing.T) {
	sid := uuid.NewV7()
	_, waited := markedStray(t, "stubborn", sid)
	app, appWaited := markedStray(t, "stubborn", sid, "XPC_SERVICE_NAME=application.app.1.2")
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
	require.NoError(t, syscall.Kill(app.Process.Pid, 0), "the app lives")
	assert.Empty(t, appWaited, "the app ended")
}

// A Servo that a process of the session started signals no group of its own.
func TestSignalMarkedSparesTheServo(t *testing.T) {
	sid := uuid.NewV7()
	cmd, err := strayCommand("signals", sid.String())
	require.NoError(t, err)
	cmd.Env = append(harnessEnv(os.Environ(), sid), "MAGOS_FAKE_STRAY=signals")
	require.NoError(t, cmd.Run(), "the stray that signals its own session")
}
