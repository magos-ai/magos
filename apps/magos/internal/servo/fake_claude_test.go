package servo

import (
	"bufio"
	json "encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

// fakeClaudeMain runs the fake claude in mode, and gives its exit code.
//   - chat answers each user message with init, "echo: <content>" and a
//     result; "flood" gets 16 texts of 256 KiB first. An interrupt gets a
//     result of error_during_execution.
//   - deaf reads nothing and sleeps for an hour.
//   - exit3 writes two lines to stderr and exits with 3.
func fakeClaudeMain(mode string) int {
	if !writeFakeInfo() {
		return 9
	}
	switch mode {
	case "deaf":
		time.Sleep(time.Hour)
		return 0
	case "exit3":
		fmt.Fprint(os.Stderr, "first\nboom\n")
		return 3
	}
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(nil, 16<<20)
	for in.Scan() {
		var m struct {
			Type    string `json:"type"`
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			Request struct {
				Subtype string `json:"subtype"`
			} `json:"request"`
		}
		if json.Unmarshal(in.Bytes(), &m) != nil {
			continue
		}
		switch {
		case m.Type == "user":
			fmt.Println(`{"type":"system","subtype":"init","model":"fake"}`)
			if m.Message.Content == "flood" {
				// More than the pipes hold, while the fake reads nothing.
				flood, _ := json.Marshal(strings.Repeat("x", 256<<10))
				for range 16 {
					fmt.Printf(`{"type":"assistant","parent_tool_use_id":null,"message":{"content":[{"type":"text","text":%s}]}}`+"\n", flood)
				}
			}
			text, _ := json.Marshal("echo: " + m.Message.Content)
			fmt.Printf(`{"type":"assistant","parent_tool_use_id":null,"message":{"content":[{"type":"text","text":%s}]}}`+"\n", text)
			fmt.Println(`{"type":"result","subtype":"success"}`)
		case m.Type == "control_request" && m.Request.Subtype == "interrupt":
			fmt.Println(`{"type":"result","subtype":"error_during_execution"}`)
		}
	}
	return 0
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
	return err == nil && os.WriteFile("fake.json", info, 0o600) == nil
}

// fakeClaude makes this test binary the claude of a Servo in mode.
func fakeClaude(t *testing.T, mode string) func(*servo) {
	t.Helper()
	return fakeHarness(t, "claude", mode)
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
