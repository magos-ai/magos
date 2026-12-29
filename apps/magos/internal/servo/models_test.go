package servo

import (
	"bufio"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var recordModels = flag.Bool("record-models", false,
	"TestListHarnesses records the models of the real claude and codex again: it starts no turn")

// modelsFile is the recording of the models that the harness gives.
func modelsFile(harness string) string { return filepath.Join("testdata", "models", harness+".jsonl") }

// recordedModels reads the recording of the harness.
func recordedModels(t *testing.T, harness string) string {
	t.Helper()
	b, err := os.ReadFile(modelsFile(harness))
	require.NoError(t, err)
	return strings.TrimPrefix(strings.TrimSpace(string(b)), "out: ")
}

// fakeModelsMain is a claude or a codex, by the name of the program, that knows
// its sign-in and its models. Its exit code of the sign-in is
// MAGOS_FAKE_LOGIN, and it writes its environment and its arguments to
// MAGOS_FAKE_ENV. In the mode broken it
// fails after the sign-in. In the mode mute it reads its stdin and answers nothing, and
// writes its pid to MAGOS_FAKE_PID; else it gives the models of
// MAGOS_FAKE_<BIN>_MODELS, and claude the account of a person too.
func fakeModelsMain(mode string) int {
	bin := filepath.Base(os.Args[0])
	if file := os.Getenv("MAGOS_FAKE_ENV"); file != "" {
		seen := "\n" + strings.Join(slices.Concat(os.Environ(), os.Args), "\n") + "\n"
		if os.WriteFile(file, []byte(seen), 0o600) != nil {
			return 9
		}
	}
	if os.Args[1] == "auth" || os.Args[1] == "login" {
		fmt.Println("Signed in as private@example.com")
		code, _ := strconv.Atoi(os.Getenv("MAGOS_FAKE_LOGIN")) // none is 0
		return code
	}
	if mode == "broken" {
		fmt.Fprintln(os.Stderr, "no plan for private@example.com")
		return 1
	}
	if mode == "mute" {
		if os.WriteFile(os.Getenv("MAGOS_FAKE_PID"), []byte(strconv.Itoa(os.Getpid())), 0o600) != nil {
			return 9
		}
		time.Sleep(time.Hour)
		return 0
	}
	models := os.Getenv("MAGOS_FAKE_" + strings.ToUpper(bin) + "_MODELS")
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		var m struct {
			Type      string `json:"type"`
			RequestID string `json:"request_id"`
			Method    string `json:"method"`
			ID        int64  `json:"id"`
		}
		if json.Unmarshal(in.Bytes(), &m) != nil {
			return 9
		}
		switch {
		case m.Type == "control_request":
			fmt.Println(`{"type":"system","subtype":"hook_started"}`)
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"commands":[],"models":%s,`+
				`"account":{"email":"private@example.com"}}}}`+"\n", m.RequestID, models)
		case m.Method == "initialize":
			fmt.Printf(`{"id":%d,"result":{"userAgent":"private@example.com"}}`+"\n", m.ID)
		case m.Method == "model/list":
			fmt.Println(`{"method":"remoteControl/status/changed","params":{}}`)
			fmt.Printf(`{"id":%d,"result":{"data":%s,"nextCursor":null}}`+"\n", m.ID, models)
		}
	}
	return 0
}

// fakeModels puts the fakes bins in mode on a PATH with nothing else.
func fakeModels(t *testing.T, mode string, bins ...string) {
	t.Helper()
	exe, err := os.Executable()
	require.NoError(t, err)
	dir := t.TempDir()
	for _, bin := range bins {
		require.NoError(t, os.Symlink(exe, filepath.Join(dir, bin)))
		t.Setenv("MAGOS_FAKE_"+strings.ToUpper(bin)+"_MODELS", recordedModels(t, bin))
	}
	t.Setenv("PATH", dir)
	t.Setenv("MAGOS_FAKE_MODELS", mode)
}

func TestListHarnesses(t *testing.T) {
	if *recordModels {
		require.NoError(t, os.MkdirAll(filepath.Join("testdata", "models"), 0o750))
		for _, c := range harnessCLIs {
			raw, err := c.ask(t.Context(), t.TempDir(), nil)
			require.NoError(t, err, c.name)
			var models []map[string]any
			require.NoError(t, json.Unmarshal(raw, &models))
			for _, m := range models {
				delete(m, "availableAccessPrograms") // it tells what the person signed up for
			}
			line, err := json.Marshal(models, json.Deterministic(true))
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(modelsFile(c.name), []byte("out: "+string(line)+"\n"), 0o600))
		}
	}
	fakeModels(t, "answer", "claude", "codex")
	logs := captureLog(t)
	got := listHarnesses(t.Context(), os.Environ(), waitLimit)
	require.Len(t, got, 2)
	for i, harness := range []string{"claude", "codex"} {
		h := got[i]
		assert.Equal(t, harness, h.Harness)
		assert.True(t, h.Installed && h.SignedIn, "%s: %+v", harness, h)
		assert.Empty(t, h.Problem)
		require.NotEmpty(t, h.Models)
		for _, m := range h.Models {
			assert.NotEmpty(t, m.ID)
			assert.NotEmpty(t, m.Name, m.ID)
			assert.NotEmpty(t, m.Description, m.ID)
		}
	}
	// One model of each recording has efforts, and a hidden one is not given.
	for _, h := range got {
		var efforts []string
		for _, m := range h.Models {
			efforts = append(efforts, m.Efforts...)
		}
		assert.Contains(t, efforts, "high", h.Harness)
	}
	b, err := json.Marshal(got)
	require.NoError(t, err)
	assert.NotContains(t, string(b), "private@example.com", "the account of the person")
	assert.Zero(t, logs.count(""), "lines in the log")
}

func TestListHarnesses_hiddenModel(t *testing.T) {
	models, err := codexModels(jsontext.Value(`[{"id":"a","model":"m","displayName":"M","description":"d","hidden":true},` +
		`{"id":"b","model":"n","displayName":"N","description":"d","hidden":false,"supportedReasoningEfforts":[{"reasoningEffort":"low"}]}]`))
	require.NoError(t, err)
	assert.Equal(t, []modelInfo{{ID: "n", Name: "N", Description: "d", Efforts: []string{"low"}}}, models)
}

func TestListHarnesses_notInstalled(t *testing.T) {
	fakeModels(t, "answer", "codex")
	got := listHarnesses(t.Context(), os.Environ(), waitLimit)
	require.Len(t, got, 2)
	assert.Equal(t, harnessInfo{Harness: "claude", Models: []modelInfo{}, Problem: "claude is not installed"}, got[0])
	assert.True(t, got[1].Installed)
	assert.NotEmpty(t, got[1].Models)
}

func TestListHarnesses_notSignedIn(t *testing.T) {
	fakeModels(t, "answer", "claude", "codex")
	t.Setenv("MAGOS_FAKE_LOGIN", "1")
	for _, h := range listHarnesses(t.Context(), os.Environ(), waitLimit) {
		assert.True(t, h.Installed, h.Harness)
		assert.False(t, h.SignedIn, h.Harness)
	}
}

// The folder of the ask is in the temporary folder, which each user of the
// computer can write on Linux. Claude Code starts the servers of a .mcp.json in
// a folder above its own, unless this flag is there.
func TestListHarnesses_startsNoServerOfAFolderAbove(t *testing.T) {
	fakeModels(t, "answer", "claude")
	file := filepath.Join(t.TempDir(), "env")
	t.Setenv("MAGOS_FAKE_ENV", file)
	listHarnesses(t.Context(), os.Environ(), waitLimit)
	b, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Contains(t, string(b), "\n--strict-mcp-config\n")
}

func TestListHarnesses_failed(t *testing.T) {
	fakeModels(t, "broken", "claude", "codex")
	for _, h := range listHarnesses(t.Context(), os.Environ(), waitLimit) {
		assert.True(t, h.Installed && h.SignedIn, "%+v", h)
		assert.Empty(t, h.Models)
		assert.Equal(t, "run "+h.Harness+": exit status 1", h.Problem, "the account of the person stays out")
	}
}

func TestListHarnesses_noAnswer(t *testing.T) {
	fakeModels(t, "mute", "claude")
	pid := filepath.Join(t.TempDir(), "pid")
	t.Setenv("MAGOS_FAKE_PID", pid)
	// The wait must let the fake start: the race detector slows it.
	got := listHarnesses(t.Context(), os.Environ(), 2*time.Second)
	assert.Equal(t, harnessInfo{Harness: "claude", Installed: true, SignedIn: true, Models: []modelInfo{},
		Problem: "claude did not answer in 2s"}, got[0])
	b, err := os.ReadFile(pid)
	require.NoError(t, err)
	n, err := strconv.Atoi(string(b))
	require.NoError(t, err)
	gone(t, n)
}
