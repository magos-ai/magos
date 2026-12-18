package servo

import (
	"os/exec"
	"syscall"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// startSleep starts sleep 60 as the leader of a session of its own, as a
// harness is, and gives it with a channel that gets the error of its wait:
// the test waits for it, as launchd waits for the harness of a killed Servo.
// The process ends with the test.
func startSleep(t *testing.T) (*exec.Cmd, <-chan error) {
	t.Helper()
	cmd := exec.Command("sleep", "60")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	require.NoError(t, cmd.Start())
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

// The start time of a process stays the same, and differs from the start
// time of another process. A process that does not exist has none.
func TestProcStart(t *testing.T) {
	first, _ := startSleep(t)
	since, err := procStart(first.Process.Pid)
	require.NoError(t, err)
	assert.NotEmpty(t, since, "the start time of a process")
	again, err := procStart(first.Process.Pid)
	require.NoError(t, err)
	assert.Equal(t, since, again, "the start time at a second read")

	// Linux counts the start in ticks of 10 ms: the second process starts
	// in a later tick.
	time.Sleep(20 * time.Millisecond)
	second, _ := startSleep(t)
	other, err := procStart(second.Process.Pid)
	require.NoError(t, err)
	assert.NotEqual(t, since, other, "the start times of two processes")

	ended := exec.Command("true")
	require.NoError(t, ended.Run())
	none, err := procStart(ended.Process.Pid)
	require.NoError(t, err)
	assert.Empty(t, none, "the start time of a process that does not exist")
}

// killOld stops the group of a run whose process has the recorded start
// time, and returns once the group is gone. A process whose start time
// differs from the record took the id of another one, and lives.
func TestKillOldKillsOnlyItsProcess(t *testing.T) {
	s := newTestServo(t, Config{Dir: t.TempDir()})
	s.termWait = 200 * time.Millisecond
	sid := uuid.NewV7()
	start := protocol.Start{ID: uuid.NewV7(), Session: sid, Harness: "claude", Prompt: "Go."}

	old, waited := startSleep(t)
	since, err := procStart(old.Process.Pid)
	require.NoError(t, err)
	s.killOld(run{start: start, pid: old.Process.Pid, since: since})
	require.Error(t, syscall.Kill(-old.Process.Pid, 0), "the group of the old process after killOld")
	select {
	case err = <-waited:
		var exit *exec.ExitError
		require.ErrorAs(t, err, &exit, "the old process ended with %v", err)
		status, ok := exit.Sys().(syscall.WaitStatus)
		require.True(t, ok)
		assert.Equal(t, syscall.SIGTERM, status.Signal(), "the signal that ended the old process")
	case <-time.After(waitLimit):
		require.FailNow(t, "the old process still runs")
	}

	other, otherWaited := startSleep(t)
	s.killOld(run{start: start, pid: other.Process.Pid, since: since})
	require.NoError(t, syscall.Kill(other.Process.Pid, 0), "a process with another start time lives")
	assert.Empty(t, otherWaited, "a process with another start time ended")
}
