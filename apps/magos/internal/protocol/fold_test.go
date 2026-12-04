package protocol

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCases folds the entries of each case file, and compares the result
// with the overview of the file through their encodings.
func TestCases(t *testing.T) {
	files, err := filepath.Glob("../../../../packages/protocol/cases/*.json")
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(files), 6, "case files: want at least the 6 hand cases")
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			data, err := os.ReadFile(file)
			require.NoError(t, err)
			var c struct {
				Entries  []LogEntry `json:"entries"`
				Overview Overview   `json:"overview"`
			}
			require.NoError(t, Unmarshal(data, &c))
			var f Folder
			for _, e := range c.Entries {
				f.Add(e)
			}
			assert.Equal(t, encode(t, c.Overview), encode(t, f.Overview), "overview")
		})
	}
}

// A copy, and a session that Session gave, keep their encoding while more
// entries fold into the Folder: answered moves the questions of a session in
// place, and ended empties them.
func TestCopyAndSessionAreDeep(t *testing.T) {
	v, s := uuid.NewV7(), uuid.NewV7()
	q1, q2 := uuid.NewV7(), uuid.NewV7()
	entry := func(body EventBody) LogEntry { return LogEntry{At: 1, Servo: &v, Session: &s, Body: body} }
	var f Folder
	for _, e := range []LogEntry{
		entry(Dispatched{Command: uuid.NewV7(), Servo: v, Harness: "script", Prompt: "p"}),
		entry(Question{ID: q1, Form: FreeText{}}),
		entry(Question{ID: q2, Form: FreeText{}}),
		entry(AgentText{Text: "before"}),
	} {
		f.Add(e)
	}
	c := f.Copy()
	before := encode(t, c)
	got, ok := f.Session(s)
	require.True(t, ok, "Session did not find the session")
	beforeSession := encode(t, got)
	for _, e := range []LogEntry{
		entry(Answered{Command: uuid.NewV7(), Question: q1}),
		entry(AgentText{Text: "more"}),
		entry(Ended{Outcome: EndingDone}),
	} {
		f.Add(e)
	}
	require.Equal(t, before, encode(t, c), "the copy changed")
	require.Equal(t, beforeSession, encode(t, got), "the session that Session gave changed")
}

// BenchmarkFold folds 100,000 entries over 1,000 sessions: 1,000
// dispatched, then texts and tool calls in turn over the sessions.
func BenchmarkFold(b *testing.B) {
	v := uuid.NewV7()
	sessions := make([]uuid.UUID, 1000)
	var entries []LogEntry
	for i := range sessions {
		sessions[i] = uuid.NewV7()
		entries = append(entries, LogEntry{At: 1, Servo: &v, Session: &sessions[i],
			Body: Dispatched{Command: uuid.NewV7(), Servo: v, Harness: "script", Prompt: "p"}})
	}
	for i := len(entries); i < 100_000; i++ {
		var body EventBody = AgentText{Text: fmt.Sprint("text ", i)}
		if i%2 == 0 {
			body = ToolCall{Name: "Bash", Arg: "ls"}
		}
		entries = append(entries, LogEntry{At: 1, Servo: &v, Session: &sessions[i%1000], Body: body})
	}
	for b.Loop() {
		var f Folder
		for _, e := range entries {
			f.Add(e)
		}
	}
}

// encode gives the JSON of v.
func encode(t *testing.T, v any) string {
	t.Helper()
	data, err := Marshal(v)
	require.NoError(t, err)
	return string(bytes.TrimSpace(data))
}
