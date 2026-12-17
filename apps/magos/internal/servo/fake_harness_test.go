package servo

import (
	json "encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestMain runs the fake claude or the fake codex when a test starts this
// binary as one of them.
func TestMain(m *testing.M) {
	if mode := os.Getenv("MAGOS_FAKE_CLAUDE"); mode != "" {
		os.Exit(fakeClaudeMain(mode))
	}
	if mode := os.Getenv("MAGOS_FAKE_CODEX"); mode != "" {
		os.Exit(fakeCodexMain(mode))
	}
	os.Exit(m.Run())
}

// fakeInfo is what a fake harness writes into fake.json of its folder at its
// start.
type fakeInfo struct {
	Args       []string `json:"args"`
	Dir        string   `json:"dir"`
	Session    string   `json:"session"`
	ClaudeCode bool     `json:"claudeCode"`
	Pid        int      `json:"pid"`
}

// writeFakeInfo writes fake.json in the folder of the fake harness, and
// reports whether it could.
func writeFakeInfo() bool {
	dir, err := os.Getwd()
	if err != nil {
		return false
	}
	_, claudeCode := os.LookupEnv("CLAUDECODE")
	info, err := json.Marshal(fakeInfo{
		Args: os.Args[1:], Dir: dir, Session: os.Getenv("MAGOS_SESSION"), ClaudeCode: claudeCode, Pid: os.Getpid(),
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

// loginOn gives the setter of a Servo whose login shell gives path.
func loginOn(t *testing.T, path string) func(*servo) {
	t.Helper()
	t.Setenv("PATH", os.Getenv("PATH"))
	shell := fakeShell(t, "printf '__MAGOS_PATH__"+path+"__MAGOS_PATH__'")
	return func(s *servo) { s.start = &execStarter{shell: shell} }
}
