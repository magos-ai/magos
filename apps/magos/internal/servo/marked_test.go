package servo

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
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

	n, err := (&sessionGroups{sid: sid}).signalMarked(0)
	require.NoError(t, err)
	assert.Equal(t, 1, n, "the groups of the session")
	n, err = (&sessionGroups{sid: sid}).signalMarked(syscall.SIGKILL)
	require.NoError(t, err)
	assert.Equal(t, 1, n, "the groups that got the signal")
	select {
	case err = <-waited:
		require.Error(t, err, "SIGKILL ended the process")
	case <-time.After(waitLimit):
		require.FailNow(t, "the marked process still runs")
	}
	n, err = (&sessionGroups{sid: sid}).signalMarked(0)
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
			n, err := (&sessionGroups{sid: sid}).signalMarked(syscall.SIGKILL)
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
	n, err := (&sessionGroups{sid: sid}).signalMarked(syscall.SIGKILL)
	require.NoError(t, err)
	assert.Zero(t, n, "the groups that got the signal")
	assert.Empty(t, waited, "the app ended with its shell")
}

// A process with the mark that lost its parent can still be in the group of
// the app that started it: the app has no mark, so its group lives, also when
// a script that hides its environment leads the group.
func TestSignalMarkedSparesTheGroupOfAnApp(t *testing.T) {
	for _, tc := range []struct {
		name   string
		script bool // the app is below a script
	}{
		{"the app leads the group", false},
		{"a script leads the group", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sid := uuid.NewV7()
			app, err := strayCommand("orphans", sessionMark(sid))
			require.NoError(t, err)
			if tc.script {
				app.Args = []string{"/bin/bash", "-c", `"$0" "$1"; true`, app.Path, sessionMark(sid)}
				app.Path = "/bin/bash"
			}
			require.NoError(t, startReady(app))
			waited := waitedFor(t, app)
			n, err := (&sessionGroups{sid: sid}).signalMarked(syscall.SIGKILL)
			require.NoError(t, err)
			assert.Zero(t, n, "the groups that got the signal")
			require.NoError(t, syscall.Kill(app.Process.Pid, 0), "the app lives")
			assert.Empty(t, waited, "the app ended")
		})
	}
}

// A child of the session that dropped the mark spares nothing: its parent has
// the mark.
func TestSignalMarkedWithAChildThatDropsTheMark(t *testing.T) {
	sid := uuid.NewV7()
	waited := markedStray(t, "drops", sid)
	n, err := (&sessionGroups{sid: sid}).signalMarked(syscall.SIGKILL)
	require.NoError(t, err)
	assert.Equal(t, 1, n, "the groups that got the signal")
	select {
	case err = <-waited:
		require.Error(t, err, "SIGKILL ended the process")
	case <-time.After(waitLimit):
		require.FailNow(t, "the process still runs")
	}
}

// A job in a shell of an app that got the environment of the session lives,
// also when its group holds a process with the mark that lost its parent.
func TestSignalMarkedSparesAJobOfAnApp(t *testing.T) {
	sid := uuid.NewV7()
	app, err := strayCommand("job", sessionMark(sid))
	require.NoError(t, err)
	app.Dir = t.TempDir()
	require.NoError(t, startReady(app))
	waitedFor(t, app)
	job := jobOf(t, app.Dir)
	t.Cleanup(func() { _ = syscall.Kill(-job, syscall.SIGKILL) }) // The app, its parent, still holds its id.
	n, err := (&sessionGroups{sid: sid}).signalMarked(syscall.SIGKILL)
	require.NoError(t, err)
	assert.Zero(t, n, "the groups that got the signal")
}

// A harness that ends at the signal does not hide which processes are of its
// session: only its Bash tool shows that the process with no mark is.
func TestSignalReadsTheParentsBeforeTheHarnessEnds(t *testing.T) {
	sid := uuid.NewV7()
	harness, err := strayCommand("tool")
	require.NoError(t, err)
	harness.Env = append(harnessEnv(os.Environ(), sid), "MAGOS_FAKE_STRAY=tool")
	harness.Dir = t.TempDir()
	require.NoError(t, startReady(harness))
	waitedFor(t, harness)
	tool := jobOf(t, harness.Dir)
	groups := &sessionGroups{harness: harness.Process.Pid, sid: sid}
	require.NoError(t, groups.signal(syscall.SIGTERM))
	require.NoError(t, groups.signal(syscall.SIGKILL))
	require.Eventually(t, func() bool { return syscall.Kill(-tool, 0) != nil }, waitLimit, 10*time.Millisecond, "the group of the tool ends")
}

// A harness that starts tools up to its SIGKILL leaves none: the SIGKILL ends
// it before the pass over the processes.
func TestSignalEndsAHarnessThatStartsTools(t *testing.T) {
	sid := uuid.NewV7()
	harness, err := strayCommand("busy")
	require.NoError(t, err)
	harness.Env = append(harnessEnv(os.Environ(), sid), "MAGOS_FAKE_STRAY=busy")
	require.NoError(t, startReady(harness))
	waitedFor(t, harness)
	groups := &sessionGroups{harness: harness.Process.Pid, sid: sid}
	require.NoError(t, groups.signal(syscall.SIGTERM))
	time.Sleep(50 * time.Millisecond) // It starts more tools.
	require.NoError(t, groups.signal(syscall.SIGKILL))
	assert.Eventually(t, func() bool {
		n, scanErr := (&sessionGroups{sid: sid}).signalMarked(0)
		return scanErr == nil && n == 0
	}, 2*time.Second, 50*time.Millisecond, "a tool stays")
	_, err = (&sessionGroups{sid: sid}).signalMarked(syscall.SIGKILL) // None outlives a test that fails.
	require.NoError(t, err)
}

// On Linux a manager that hides its environment, as systemd --user can, is
// the parent of the person's apps and of each process that lost its parent.
// So it does not count as of the session. A program that its user cannot read
// hides its environment.
func TestSignalMarkedSparesAnAppBelowAManager(t *testing.T) {
	if runtime.GOOS != "linux" || os.Getuid() == 0 {
		t.Skip("needs Linux, and a user that is not root")
	}
	exe, err := os.Executable()
	require.NoError(t, err)
	b, err := os.ReadFile(exe)
	require.NoError(t, err)
	hidden := filepath.Join(t.TempDir(), "manager")
	require.NoError(t, os.WriteFile(hidden, b, 0o600))
	require.NoError(t, os.Chmod(hidden, 0o100))
	sid := uuid.NewV7()
	manager, err := strayCommand("manager", exe, sessionMark(sid))
	require.NoError(t, err)
	manager.Path, manager.Dir = hidden, t.TempDir()
	require.NoError(t, startReady(manager))
	waitedFor(t, manager)
	require.False(t, hasVariable(processEnv(manager.Process.Pid), "HOME="), "the manager shows its environment")
	job := jobOf(t, manager.Dir)
	t.Cleanup(func() { _ = syscall.Kill(-job, syscall.SIGKILL) }) // The app, its parent, still holds its id.
	n, err := (&sessionGroups{sid: sid}).signalMarked(syscall.SIGKILL)
	require.NoError(t, err)
	assert.Equal(t, 1, n, "the groups that got the signal")
	require.NoError(t, syscall.Kill(job, 0), "the job of the app lives")
}

// jobOf gives the group that startJob wrote to dir. It ends with a test that
// fails.
func jobOf(t *testing.T, dir string) int {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "job"))
	require.NoError(t, err)
	job, err := strconv.Atoi(string(b))
	require.NoError(t, err)
	t.Cleanup(func() {
		if t.Failed() {
			_ = syscall.Kill(-job, syscall.SIGKILL) // It can have ended already.
		}
	})
	return job
}

// A group that got SIGTERM gets SIGKILL too, also when the SIGTERM ended each
// process that showed that the process with no mark is of the session. macOS
// hides the environment of a shell, as of the /bin/zsh of the Bash tool.
func TestSignalMarkedEndsAGroupInTwoSignals(t *testing.T) {
	exe, err := os.Executable()
	require.NoError(t, err)
	for _, tc := range []struct {
		name   string
		marked string // the command that starts the process with the mark
	}{
		{"a process with the mark stays", `"$0"`},
		{"no process with the mark stays", `MAGOS_FAKE_STRAY=tidy "$0"`},
		{"a script starts the process with the mark", `/bin/bash -c '"$0"; true' "$0"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sid := uuid.NewV7()
			shell := exec.Command("/bin/bash", "-c", tc.marked+` >ready & until [ -s ready ]; do sleep 0.01; done
env -u __CFBundleIdentifier "$0"; true`, exe)
			shell.Env = append(harnessEnv(os.Environ(), sid), "MAGOS_FAKE_STRAY=stubborn")
			shell.Dir = t.TempDir()
			shell.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
			require.NoError(t, startReady(shell))
			waited := waitedFor(t, shell)
			pgid := shell.Process.Pid
			t.Cleanup(func() {
				if t.Failed() {
					_ = syscall.Kill(-pgid, syscall.SIGKILL) // Its processes outlive the shell.
				}
			})
			groups := &sessionGroups{sid: sid}
			n, err := groups.signalMarked(syscall.SIGTERM)
			require.NoError(t, err)
			require.Equal(t, 1, n, "the groups that got SIGTERM")
			select {
			case err = <-waited:
				require.Error(t, err, "SIGTERM ended the shell")
			case <-time.After(waitLimit):
				require.FailNow(t, "the shell still runs")
			}
			time.Sleep(100 * time.Millisecond) // The tidy process ends.
			n, err = groups.signalMarked(syscall.SIGKILL)
			require.NoError(t, err)
			assert.Equal(t, 1, n, "the groups that got SIGKILL")
			require.Eventually(t, func() bool { return syscall.Kill(-pgid, 0) != nil }, waitLimit, 10*time.Millisecond, "the group ends")
			n, err = groups.signalMarked(0)
			require.NoError(t, err)
			assert.Zero(t, n, "the groups after their end")
		})
	}
}

func TestHasVariable(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  string
		want bool
	}{
		{"the first variable", "MARK=a\x00B=b\x00", true},
		{"a later variable", "B=b\x00MARK=a\x00", true},
		{"a longer name", "B=b\x00XMARK=a\x00", false},
		{"a longer value", "B=b\x00MARK=ab\x00", false},
		{"no environment", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, hasVariable([]byte(tc.env), "MARK=a\x00"))
		})
	}
}

// The name of a program can hold spaces and parentheses, which Linux writes
// before the parent.
func TestParentOf(t *testing.T) {
	cmd, err := strayCommand("stubborn")
	require.NoError(t, err)
	link := filepath.Join(t.TempDir(), "x) y (z")
	require.NoError(t, os.Symlink(cmd.Path, link))
	cmd.Path = link
	require.NoError(t, startReady(cmd))
	waitedFor(t, cmd)
	assert.Equal(t, os.Getpid(), parentOf(cmd.Process.Pid))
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
	n, err := (&sessionGroups{sid: sid}).signalMarked(syscall.SIGKILL)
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
