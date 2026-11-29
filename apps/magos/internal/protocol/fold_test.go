package protocol

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestCases folds the entries of each case file, and compares the result
// with the overview of the file through their encodings. At each entry, it
// checks that Fold does not change the overview that it gets.
func TestCases(t *testing.T) {
	files, err := filepath.Glob("../../../../packages/protocol/cases/*.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 5 {
		t.Fatalf("found %d case files, want at least the 5 hand cases", len(files))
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
			var got Overview
			for _, e := range c.Entries {
				before, err := Marshal(got)
				if err != nil {
					t.Fatal(err)
				}
				next := Fold(got, e)
				after, err := Marshal(got)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(before, after) {
					t.Fatalf("Fold changed its argument on seq %d:\n%s\n%s", e.Seq, before, after)
				}
				got = next
			}
			gotJSON, err := Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			wantJSON, err := Marshal(c.Overview)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(gotJSON, wantJSON) {
				t.Errorf("overview\n got %s\nwant %s", gotJSON, wantJSON)
			}
		})
	}
}
