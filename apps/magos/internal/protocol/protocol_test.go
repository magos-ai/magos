package protocol

import (
	"bytes"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// samples gives the lines of packages/protocol/samples.jsonl, each one
// message with its \n.
func samples(t *testing.T) [][]byte {
	t.Helper()
	data, err := os.ReadFile("../../../../packages/protocol/samples.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	return slices.Collect(bytes.Lines(data))
}

// unknownIn gives the name of the first Unknown type in v, or "" when v
// holds none.
func unknownIn(v reflect.Value) string {
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if !v.IsNil() {
			return unknownIn(v.Elem())
		}
	case reflect.Slice:
		for i := range v.Len() {
			if name := unknownIn(v.Index(i)); name != "" {
				return name
			}
		}
	case reflect.Struct:
		if name := v.Type().Name(); strings.HasPrefix(name, "Unknown") {
			return name
		}
		for _, field := range v.Fields() {
			if name := unknownIn(field); name != "" {
				return name
			}
		}
	default:
		// A scalar, a map or another kind holds no Unknown type.
	}
	return ""
}

// Each sample decodes with no unknown tag in it, and its encoding is the
// same bytes as its line. Swift decodes each line, so Go writes each member
// that Swift needs, and the encoding decodes to an equal value.
func TestSamplesRoundTrip(t *testing.T) {
	for i, line := range samples(t) {
		var m Message
		if err := Unmarshal(line, &m); err != nil {
			t.Errorf("line %d: %v", i+1, err)
			continue
		}
		if name := unknownIn(reflect.ValueOf(m)); name != "" {
			t.Errorf("line %d holds an %s", i+1, name)
		}
		if out, err := Marshal(m); err != nil || !bytes.Equal(out, bytes.TrimSuffix(line, []byte("\n"))) {
			t.Errorf("line %d encodes to %s (%v), want the same bytes as the line", i+1, out, err)
		}
	}
}

// The three hardest messages of v1 decode into their types: a hello with
// its live sessions, a tool call with its input as JSON text, and a
// question with a choice and two attachments.
func TestThreeHardestMessages(t *testing.T) {
	lines := samples(t)
	if len(lines) < 3 {
		t.Fatalf("samples.jsonl has %d lines, want 3 or more", len(lines))
	}
	var m [3]Message
	for i := range m {
		if err := Unmarshal(lines[i], &m[i]); err != nil {
			t.Fatalf("line %d: %v", i+1, err)
		}
	}

	if hello, ok := m[0].(Hello); !ok || len(hello.Live) != 2 || hello.Last == nil || *hello.Last != 7 {
		t.Errorf("line 1 is %#v, want a Hello with 2 live sessions and the last 7", m[0])
	}

	entry, _ := m[1].(LogEntry)
	if call, ok := entry.Body.(ToolCall); !ok || call.Input != `{"command":"ls -la"}` {
		t.Errorf("line 2 has the body %#v, want a ToolCall with the input {\"command\":\"ls -la\"}", entry.Body)
	}

	entry, _ = m[2].(LogEntry)
	question, _ := entry.Body.(Question)
	if choice, ok := question.Form.(Choice); !ok || len(choice.Options) != 2 || !choice.Options[0].Recommended || !choice.FreeText {
		t.Errorf("line 3 has the form %#v, want a Choice of 2 options, the first one recommended, with a free text", question.Form)
	}
	kinds := make([]string, 0, len(question.Attachments))
	for _, a := range question.Attachments {
		kinds = append(kinds, fmt.Sprintf("%T", a))
	}
	if want := []string{"protocol.FileRef", "protocol.LinkRef"}; !slices.Equal(kinds, want) {
		t.Errorf("line 3 has the attachments %v, want %v", kinds, want)
	}
}

// A tag that this side does not know decodes into the Unknown type of its
// union. A message that holds an Unknown value is not encoded.
func TestUnknownTags(t *testing.T) {
	for _, tc := range []struct {
		line string
		want Message
	}{
		{`{"t":"later"}`, UnknownMessage{Tag: "later"}},
		{`{"t":"entry","seq":1,"at":2,"body":{"kind":"later"}}`, LogEntry{Seq: 1, At: 2, Body: UnknownEventBody{Tag: "later"}}},
	} {
		var m Message
		if err := Unmarshal([]byte(tc.line), &m); err != nil || !reflect.DeepEqual(m, tc.want) {
			t.Errorf("%s decodes to %#v (%v), want %#v", tc.line, m, err, tc.want)
		}
		if out, err := Marshal(m); err == nil {
			t.Errorf("%s encodes to %s, want an error", tc.line, out)
		}
	}
}
