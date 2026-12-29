package servo

import (
	"context"
	json "encoding/json/v2"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// TestMain runs a Servo, a stray, the fake claude or the fake codex when a test
// starts this binary as one of them.
func TestMain(m *testing.M) {
	if dir := os.Getenv("MAGOS_TEST_SERVO"); dir != "" {
		os.Exit(servoMain(dir))
	}
	if mode := os.Getenv("MAGOS_FAKE_STRAY"); mode != "" {
		os.Exit(strayMain(mode))
	}
	if mode := os.Getenv("MAGOS_FAKE_MODELS"); mode != "" {
		os.Exit(fakeModelsMain(mode))
	}
	if mode := os.Getenv("MAGOS_FAKE_CLAUDE"); mode != "" {
		os.Exit(fakeClaudeMain(mode))
	}
	if mode := os.Getenv("MAGOS_FAKE_CODEX"); mode != "" {
		os.Exit(fakeCodexMain(mode))
	}
	os.Exit(m.Run())
}

// servoMain runs a Servo on the data folder dir and the core of
// MAGOS_TEST_CORE until a signal kills it, and gives its exit code. Its
// harnesses get neither variable, as they run this binary too.
func servoMain(dir string) int {
	sock := os.Getenv("MAGOS_TEST_CORE")
	for _, name := range []string{"MAGOS_TEST_SERVO", "MAGOS_TEST_CORE"} {
		if err := os.Unsetenv(name); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	if err := Run(context.Background(), Config{Dir: dir, Core: sock}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// servoProcess runs a Servo on dir and the core at sock as a process of its
// own, with the fake claude of mode, so that a test can kill it with
// SIGKILL, as a crash: its harnesses live on. Its log goes to the output of
// the test. It ends with the test.
func servoProcess(t *testing.T, dir, sock, mode string) *exec.Cmd {
	t.Helper()
	exe, err := os.Executable()
	require.NoError(t, err)
	bin := t.TempDir()
	require.NoError(t, os.Symlink(exe, filepath.Join(bin, "claude")))
	shell := fakeShell(t, "printf '__MAGOS_PATH__"+bin+":/usr/bin:/bin__MAGOS_PATH__'")
	cmd := exec.Command(exe, "-test.run=^$")
	cmd.Env = append(os.Environ(), "MAGOS_TEST_SERVO="+dir, "MAGOS_TEST_CORE="+sock, "SHELL="+shell, "MAGOS_FAKE_CLAUDE="+mode)
	cmd.Stderr = t.Output()
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = cmd.Process.Kill() // The test can have killed it.
		_ = cmd.Wait()         // A killed process ends with an error.
	})
	return cmd
}

// fakeInfo is what a fake harness writes into fake.json of its folder at its
// start.
type fakeInfo struct {
	Args       []string `json:"args"`
	Dir        string   `json:"dir"`
	Session    string   `json:"session"`
	ClaudeCode bool     `json:"claudeCode"`
	Pid        int      `json:"pid"`
	Sid        int      `json:"sid"`      // the session of the process, -1 when it cannot read it
	Children   []int    `json:"children"` // the pids of the children that the fake starts
}

// writeFakeInfo writes fake.json in the folder of the fake harness, with the
// pids of its children, and reports whether it could.
func writeFakeInfo(children ...int) bool {
	dir, err := os.Getwd()
	if err != nil {
		return false
	}
	_, claudeCode := os.LookupEnv("CLAUDECODE")
	sid, err := unix.Getsid(0)
	if err != nil {
		sid = -1
	}
	info, err := json.Marshal(fakeInfo{
		Args: os.Args[1:], Dir: dir, Session: os.Getenv("MAGOS_SESSION"), ClaudeCode: claudeCode, Pid: os.Getpid(), Sid: sid, Children: children,
	})
	// The file comes whole under its name: a test reads it once it is there.
	return err == nil && os.WriteFile("fake.json.part", info, 0o600) == nil && os.Rename("fake.json.part", "fake.json") == nil
}

// fakeHarness makes this test binary the harness bin of a Servo in mode: a
// link bin to it, on the PATH that a fake login shell gives, and
// MAGOS_FAKE_<BIN> set to mode. It gives the setter of the Servo. The PATH of
// the test process goes back when the test ends.
func fakeHarness(t *testing.T, bin, mode string) func(*servo) {
	t.Helper()
	exe, err := os.Executable()
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, os.Symlink(exe, filepath.Join(dir, bin)))
	t.Setenv("MAGOS_FAKE_"+strings.ToUpper(bin), mode)
	return loginOn(t, dir+":/usr/bin:/bin")
}

// loginOn gives the setter of a Servo whose login shell gives path, to its
// harnesses and its git.
func loginOn(t *testing.T, path string) func(*servo) {
	t.Helper()
	t.Setenv("PATH", os.Getenv("PATH"))
	shell := fakeShell(t, "printf '__MAGOS_PATH__"+path+"__MAGOS_PATH__'")
	return func(s *servo) { s.shell = shell }
}
