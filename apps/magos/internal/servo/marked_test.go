package servo

import (
	"os"
	"os/exec"
	"slices"
	"strings"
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
// of its command is the mark.
func TestSignalMarked(t *testing.T) {
	sid := uuid.NewV7()
	waited := markedStray(t, "stubborn", sid)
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

// An app that the session opened with open, and each process that comes from
// it, have the MAGOS_SESSION of the session, but macOS replaces or removes
// the mark: they live.
func TestSignalMarkedSparesAnOpenedApp(t *testing.T) {
	for _, tc := range []struct {
		name string
		app  string // the variable that macOS sets, and "" for none
	}{
		{"an app with an identifier", "__CFBundleIdentifier=app"},
		{"an app with none", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sid := uuid.NewV7()
			cmd, err := strayCommand("stubborn")
			require.NoError(t, err)
			cmd.Env = append(withoutMark(harnessEnv(os.Environ(), sid)), "MAGOS_FAKE_STRAY=stubborn")
			if tc.app != "" {
				cmd.Env = append(cmd.Env, tc.app)
			}
			require.NoError(t, startReady(cmd))
			waited := waitedFor(t, cmd)
			n, err := signalMarked(sid, 0, syscall.SIGKILL)
			require.NoError(t, err)
			assert.Zero(t, n, "the groups that got the signal")
			assert.Empty(t, waited, "the app ended")
		})
	}
}

// A command of a session can send its environment to an app that runs already,
// as zed does, and the app gives it to its shells: they have the mark, but
// their parent has none, so they live.
func TestSignalMarkedSparesAShellOfAnApp(t *testing.T) {
	sid := uuid.NewV7()
	app, err := strayCommand("app", sessionMark(sid))
	require.NoError(t, err)
	_, err = app.StdinPipe() // Its end, at the wait of the app, ends the shell.
	require.NoError(t, err)
	require.NoError(t, startReady(app))
	waited := waitedFor(t, app)
	n, err := signalMarked(sid, 0, syscall.SIGKILL)
	require.NoError(t, err)
	assert.Zero(t, n, "the groups that got the signal")
	assert.Empty(t, waited, "the app ended with its shell")
}

// withoutMark gives env with no __CFBundleIdentifier, as open gives it to an
// app.
func withoutMark(env []string) []string {
	return slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "__CFBundleIdentifier=") })
}

// A process of the session below a shell that runs is found: macOS hides the
// environment of the shell, so the shell does not show that it has the mark.
func TestSignalMarkedBelowAShell(t *testing.T) {
	exe, err := os.Executable()
	require.NoError(t, err)
	sid := uuid.NewV7()
	shell := exec.Command("/bin/bash", "-c", `"$0"; true`, exe)
	shell.Env = append(harnessEnv(os.Environ(), sid), "MAGOS_FAKE_STRAY=stubborn")
	shell.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	require.NoError(t, startReady(shell))
	waited := waitedFor(t, shell)
	n, err := signalMarked(sid, 0, syscall.SIGKILL)
	require.NoError(t, err)
	assert.Equal(t, 1, n, "the groups that got the signal")
	select {
	case err = <-waited:
		require.Error(t, err, "SIGKILL ended the shell")
	case <-time.After(waitLimit):
		require.FailNow(t, "the shell still runs")
	}
}

// A Servo that a process of the session left behind signals no group of its
// own. The shell that starts it has ended when it signals, so no parent with
// no mark spares it.
func TestSignalMarkedSparesTheServo(t *testing.T) {
	exe, err := os.Executable()
	require.NoError(t, err)
	sid := uuid.NewV7()
	cmd := exec.Command("/bin/bash", "-c", `(sleep 0.3; "$0" "$1" && echo lives) &`, exe, sid.String())
	cmd.Env = append(harnessEnv(os.Environ(), sid), "MAGOS_FAKE_STRAY=signals")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	out, err := cmd.Output() // It waits for the end of each process that holds stdout.
	require.NoError(t, err)
	assert.Equal(t, "lives\n", string(out), "the Servo after its signal")
}
