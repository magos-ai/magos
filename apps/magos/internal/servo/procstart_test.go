package servo

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// startSleep starts sleep 60 as startLeader does.
func startSleep(t *testing.T) (*exec.Cmd, <-chan error) {
	t.Helper()
	return startLeader(t, "sleep", "60")
}

// startLeader starts argv as the leader of a session of its own, as a
// harness is, and gives it with a channel that gets the error of its wait:
// the test waits for it, as launchd waits for the harness of a killed Servo.
// The process ends with the test.
func startLeader(t *testing.T, argv ...string) (*exec.Cmd, <-chan error) {
	t.Helper()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	require.NoError(t, cmd.Start())
	return cmd, waitedFor(t, cmd)
}

// waitedFor waits for the started cmd, and gives a channel that gets the
// error of the wait. The process, the leader of its group, ends with the
// test, and so does its group when the process still runs.
func waitedFor(t *testing.T, cmd *exec.Cmd) <-chan error {
	t.Helper()
	waited, done := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(done)
		waited <- cmd.Wait()
	}()
	t.Cleanup(func() {
		select {
		case <-done:
			// Another process can have its id now.
		default:
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // It can end at the same time.
			<-done
		}
	})
	return waited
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

	// Linux counts the start in ticks of 10 ms: a process that starts in a
	// later tick has another start time.
	require.Eventually(t, func() bool {
		second, _ := startSleep(t)
		other, otherErr := procStart(second.Process.Pid)
		return otherErr == nil && other != since
	}, waitLimit, 10*time.Millisecond, "the start times of two processes")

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
	logs := captureLog(t)
	s := newTestServo(t, Config{Dir: t.TempDir()})
	s.termWait = 200 * time.Millisecond
	sid := uuid.NewV7()
	start := protocol.Start{ID: uuid.NewV7(), Session: sid, Harness: "claude", Prompt: "Go."}

	old, waited := startSleep(t)
	since, err := procStart(old.Process.Pid)
	require.NoError(t, err)
	s.killOld(run{start: start, pid: old.Process.Pid, since: since})
	require.Error(t, syscall.Kill(-old.Process.Pid, 0), "the group of the old process after killOld")
	stopLine := fmt.Sprintf("[INFO] stop the old harness %d of the session %v", old.Process.Pid, sid)
	assert.Equal(t, 1, logs.count(stopLine), "lines of the stop in the log")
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

	// Linux counts the start in ticks of 10 ms, so other can have the start
	// time of old: the record gets one that no process has.
	other, otherWaited := startSleep(t)
	s.killOld(run{start: start, pid: other.Process.Pid, since: "0"})
	require.NoError(t, syscall.Kill(other.Process.Pid, 0), "a process with another start time lives")
	assert.Empty(t, otherWaited, "a process with another start time ended")
	assert.Equal(t, 1, logs.count("[INFO] stop the old harness "), "lines of a stop in the log")
}

// killOld stops the strays of a session also when its old harness ended
// already, or has no record: the mark in their environment tells them.
func TestKillOldStopsTheStraysOfAnEndedHarness(t *testing.T) {
	ended := exec.Command("true")
	require.NoError(t, ended.Run())
	for _, tc := range []struct {
		name string
		pid  int
	}{
		{"the harness ended", ended.Process.Pid},
		{"no record of the harness", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs := captureLog(t)
			s := newTestServo(t, Config{Dir: t.TempDir()})
			s.termWait = 200 * time.Millisecond
			sid := uuid.NewV7()
			waited := markedStray(t, "stubborn", sid)
			s.killOld(run{start: protocol.Start{ID: uuid.NewV7(), Session: sid, Harness: "claude", Prompt: "Go."}, pid: tc.pid, since: "1"})
			select {
			case err := <-waited:
				require.Error(t, err, "SIGKILL ended the stray")
			case <-time.After(waitLimit):
				require.FailNow(t, "the stray still runs")
			}
			assert.Equal(t, 1, logs.count("[INFO] stop the old processes of the session "+sid.String()), "lines of the stop in the log")
			assert.Zero(t, logs.count("[WARN]"), "warnings in the log")
		})
	}
}

// The start of the Servo stops the old harness of a run before it empties
// the trees of the sessions: a harness that writes into its tree until it
// stops leaves nothing there, and the resume can make the tree again.
func TestStartStopsTheOldHarnessBeforeItEmptiesTheTrees(t *testing.T) {
	dir := t.TempDir()
	sid := uuid.NewV7()
	trees := filepath.Join(dir, "extensions", "sessions")
	file := filepath.Join(trees, sid.String(), "skill")
	exe, err := os.Executable()
	require.NoError(t, err)
	t.Setenv("MAGOS_FAKE_CLAUDE", "scribble")
	old, _ := startLeader(t, exe, file)
	require.Eventually(t, func() bool { _, statErr := os.Stat(file); return statErr == nil }, waitLimit, 10*time.Millisecond,
		"the old harness writes into its tree")
	since, err := procStart(old.Process.Pid)
	require.NoError(t, err)
	putRun(t, dir, run{start: protocol.Start{ID: uuid.NewV7(), Session: sid, Harness: "claude", Prompt: "Go."},
		pid: old.Process.Pid, since: since})

	newTestServo(t, Config{Dir: dir})
	require.Error(t, syscall.Kill(-old.Process.Pid, 0), "the group of the old harness after the start")
	entries, err := os.ReadDir(trees)
	require.NoError(t, err)
	assert.Empty(t, entries, "the trees of the sessions after the start")
}

// A group that stays after its SIGKILL holds killOld for termWait after the
// SIGKILL at most, and a warning names it: the start of the Servo goes on.
// On Linux, signal 0 reaches the group of a zombie that no process reaps,
// as the test reaps its child only at its end. On macOS it does not, and
// killOld returns at once.
func TestKillOldWaitsForAGroupThatStays(t *testing.T) {
	logs := captureLog(t)
	s := newTestServo(t, Config{Dir: t.TempDir()})
	s.termWait = 100 * time.Millisecond
	zombie := exec.Command("sleep", "60")
	zombie.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	require.NoError(t, zombie.Start())
	t.Cleanup(func() {
		_ = zombie.Process.Kill() // It ended at the SIGTERM of killOld.
		_ = zombie.Wait()         // It ended by a signal.
	})
	pid := zombie.Process.Pid
	since, err := procStart(pid)
	require.NoError(t, err)
	sid := uuid.NewV7()
	r := run{start: protocol.Start{ID: uuid.NewV7(), Session: sid, Harness: "claude", Prompt: "Go."}, pid: pid, since: since}

	returned := make(chan struct{})
	go func() {
		defer close(returned)
		s.killOld(r)
	}()
	select {
	case <-returned:
	case <-time.After(2*s.termWait + time.Second):
		require.FailNow(t, "killOld waits for the group after the SIGKILL")
	}
	if syscall.Kill(-pid, 0) == nil {
		assert.Equal(t, 1, logs.count(fmt.Sprintf("[WARN] the old harness %d of the session %v", pid, sid)), "warnings in the log")
	}
}
