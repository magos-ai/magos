package protocol

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"uuid"
)

// TestCases folds the entries of each case file, and compares the result
// with the overview of the file through their encodings.
func TestCases(t *testing.T) {
	files, err := filepath.Glob("../../../../packages/protocol/cases/*.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 6 {
		t.Fatalf("found %d case files, want at least the 6 hand cases", len(files))
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var c struct {
				Entries  []LogEntry `json:"entries"`
				Overview Overview   `json:"overview"`
			}
			if err := Unmarshal(data, &c); err != nil {
				t.Fatal(err)
			}
			var f Folder
			for _, e := range c.Entries {
				f.Add(e)
			}
			if got, want := encode(t, f.Overview), encode(t, c.Overview); got != want {
				t.Errorf("overview\n got %s\nwant %s", got, want)
			}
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
	if !ok {
		t.Fatal("Session did not find the session")
	}
	beforeSession := encode(t, got)
	for _, e := range []LogEntry{
		entry(Answered{Command: uuid.NewV7(), Question: q1}),
		entry(AgentText{Text: "more"}),
		entry(Ended{Outcome: EndingDone}),
	} {
		f.Add(e)
	}
	if after := encode(t, c); after != before {
		t.Fatalf("the copy changed:\n%s\n%s", before, after)
	}
	if after := encode(t, got); after != beforeSession {
		t.Fatalf("the session that Session gave changed:\n%s\n%s", beforeSession, after)
	}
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
	if err != nil {
		t.Fatal(err)
	}
	return string(bytes.TrimSpace(data))
}
