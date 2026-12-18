package protocol

import (
	"bytes"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// samples gives the lines of packages/protocol/samples.jsonl, each one
// message with its \n.
func samples(t *testing.T) [][]byte {
	t.Helper()
	data, err := os.ReadFile("../../../../packages/protocol/samples.jsonl")
	require.NoError(t, err)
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
		require.NoError(t, Unmarshal(line, &m), "line %d", i+1)
		assert.Empty(t, unknownIn(reflect.ValueOf(m)), "line %d holds an Unknown type", i+1)
		out, err := Marshal(m)
		require.NoError(t, err, "line %d", i+1)
		assert.Equal(t, string(bytes.TrimSuffix(line, []byte("\n"))), string(out), "line %d encodes to the same bytes as the line", i+1)
	}
}

// The three hardest messages of v1 decode into their types: a hello with
// its live sessions, a tool call with its input as JSON text, and a
// question with a choice and two attachments.
func TestThreeHardestMessages(t *testing.T) {
	lines := samples(t)
	require.GreaterOrEqual(t, len(lines), 3, "lines of samples.jsonl")
	var m [3]Message
	for i := range m {
		require.NoError(t, Unmarshal(lines[i], &m[i]), "line %d", i+1)
	}

	if hello, ok := m[0].(Hello); assert.True(t, ok, "line 1 is a Hello") {
		assert.Len(t, hello.Live, 2, "live sessions of line 1")
		if assert.NotNil(t, hello.Last, "last of line 1") {
			assert.EqualValues(t, 7, *hello.Last, "last of line 1")
		}
	}

	entry, _ := m[1].(LogEntry)
	if call, ok := entry.Body.(ToolCall); assert.True(t, ok, "line 2 has a ToolCall body") {
		// The input is text that the protocol carries byte for byte.
		input := `{"command":"ls -la"}`
		assert.Equal(t, input, call.Input, "input of line 2")
	}

	entry, _ = m[2].(LogEntry)
	question, _ := entry.Body.(Question)
	if choice, ok := question.Form.(Choice); assert.True(t, ok, "line 3 has a Choice form") {
		if assert.Len(t, choice.Options, 2, "options of line 3") {
			assert.True(t, choice.Options[0].Recommended, "the first option of line 3 is recommended")
		}
		assert.True(t, choice.FreeText, "line 3 has a free text")
	}
	kinds := make([]string, 0, len(question.Attachments))
	for _, a := range question.Attachments {
		kinds = append(kinds, fmt.Sprintf("%T", a))
	}
	assert.Equal(t, []string{"protocol.FileRef", "protocol.LinkRef"}, kinds, "attachments of line 3")
}

// Each line of refused.jsonl holds a message that misses a field that is not
// T?, or gives it as null. Unmarshal refuses it with an error that names that
// field, as the Swift types do, and gives no zero value in its place.
func TestRefusedLines(t *testing.T) {
	data, err := os.ReadFile("../../../../packages/protocol/refused.jsonl")
	require.NoError(t, err)
	lines := slices.Collect(bytes.Lines(data))
	require.NotEmpty(t, lines, "lines of refused.jsonl")
	for i, line := range lines {
		var tc struct {
			Name    string         `json:"name"`
			Missing string         `json:"missing"`
			Line    jsontext.Value `json:"line"`
		}
		require.NoError(t, json.Unmarshal(line, &tc, json.RejectUnknownMembers(true)), "line %d", i+1)
		t.Run(tc.Name, func(t *testing.T) {
			var m Message
			assert.ErrorContains(t, Unmarshal(tc.Line, &m), fmt.Sprintf("has no %q", tc.Missing))
		})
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
		t.Run(tc.line, func(t *testing.T) {
			var m Message
			require.NoError(t, Unmarshal([]byte(tc.line), &m))
			assert.Equal(t, tc.want, m, "decoding")
			_, err := Marshal(m)
			assert.Error(t, err, "it must not encode")
		})
	}
}
