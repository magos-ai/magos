package servo

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// line reads one line of Claude Code.
func line(t *testing.T, s string) claudeLine {
	t.Helper()
	l, err := parseLine([]byte(s))
	require.NoError(t, err, s)
	return l
}

func TestClaudeEvents(t *testing.T) {
	const asst = `{"type":"assistant","parent_tool_use_id":null,"message":{"content":[` +
		`{"type":"text","text":"Hi."},{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"ls -la"}}]}}`
	for _, tc := range []struct {
		name, line string
		want       []protocol.EventBody
	}{
		{"init", `{"type":"system","subtype":"init","model":"claude-haiku-5-5"}`,
			[]protocol.EventBody{protocol.Started{Harness: "claude", Model: "claude-haiku-5-5"}}},
		{"text and a call", asst, []protocol.EventBody{
			protocol.AgentText{Text: "Hi."},
			protocol.ToolCall{CallID: "t1", Name: "Bash", Arg: "ls -la", Input: `{"command":"ls -la"}`},
		}},
		{"a result as text", `{"type":"user","parent_tool_use_id":null,"message":{"content":[` +
			`{"type":"tool_result","tool_use_id":"t1","content":"a.txt","is_error":true}]}}`,
			[]protocol.EventBody{protocol.ToolResult{CallID: "t1", Output: "a.txt", IsError: true}}},
		{"a result as blocks", `{"type":"user","parent_tool_use_id":null,"message":{"content":[` +
			`{"type":"tool_result","tool_use_id":"t1","content":[{"type":"text","text":"a"},{"type":"image"},{"type":"text","text":"b"}]}]}}`,
			[]protocol.EventBody{protocol.ToolResult{CallID: "t1", Output: "a\nb"}}},
		{"a step of a sub-agent", `{"type":"assistant","parent_tool_use_id":"t0","message":{"content":[{"type":"text","text":"Hi."}]}}`, nil},
		{"the end of a turn", `{"type":"result","subtype":"success"}`, []protocol.EventBody{protocol.TurnEnded{}}},
		{"a rate limit", `{"type":"rate_limit_event"}`, nil},
		{"a task", `{"type":"system","subtype":"task_started"}`, nil},
		{"a user message", `{"type":"user","parent_tool_use_id":null,"message":{"content":"Hello."}}`, nil},
		{"a text block of the person", `{"type":"user","parent_tool_use_id":null,"message":{"content":[` +
			`{"type":"text","text":"[Request interrupted by user]"}]}}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var c claudeEvents
			got := c.events(line(t, tc.line))
			require.Len(t, got, len(tc.want))
			for i := range got {
				same(t, got[i], tc.want[i])
			}
		})
	}
}

// The call and the result of AskUserQuestion give no event: its questions
// show it.
func TestClaudeEventsSkipAskUserQuestion(t *testing.T) {
	var c claudeEvents
	assert.Empty(t, c.events(line(t, `{"type":"assistant","parent_tool_use_id":null,"message":{"content":[`+
		`{"type":"tool_use","id":"q1","name":"AskUserQuestion","input":{"questions":[]}}]}}`)))
	assert.Empty(t, c.events(line(t, `{"type":"user","parent_tool_use_id":null,"message":{"content":[`+
		`{"type":"tool_result","tool_use_id":"q1","content":"answered"}]}}`)))
}

func TestToolArg(t *testing.T) {
	for _, tc := range []struct{ name, input, want string }{
		{"Bash", `{"command":"ls"}`, "ls"},
		{"Read", `{"file_path":"/a"}`, "/a"},
		{"Write", `{"file_path":"/a","content":"x"}`, "/a"},
		{"Edit", `{"file_path":"/a"}`, "/a"},
		{"NotebookEdit", `{"notebook_path":"/a.ipynb"}`, "/a.ipynb"},
		{"Glob", `{"pattern":"*.go"}`, "*.go"},
		{"Grep", `{"pattern":"func"}`, "func"},
		{"WebFetch", `{"url":"https://x"}`, "https://x"},
		{"WebSearch", `{"query":"go"}`, "go"},
		{"Agent", `{"description":"Find it"}`, "Find it"},
		{"Skill", `{"skill":"review"}`, "review"},
		{"Task", `{"command":"x"}`, ""},
		{"Bash", `{"command":3}`, ""},
	} {
		t.Run(tc.name+" "+tc.input, func(t *testing.T) {
			assert.Equal(t, tc.want, toolArg(tc.name, jsontext.Value(tc.input)))
		})
	}
}

const askRequest = `{"type":"control_request","request_id":"r1","request":{"subtype":"can_use_tool",` +
	`"tool_name":"AskUserQuestion","tool_use_id":"q1","input":{"questions":[` +
	`{"question":"Greeting?","header":"Greet","options":[{"label":"hello (Recommended)","description":"Warm."},` +
	`{"label":"hi","description":""}],"multiSelect":false},` +
	`{"question":"Which?","header":"Pick","options":[{"label":"a","description":""},{"label":"b","description":""}],"multiSelect":true}]}}}`

func TestAskCall(t *testing.T) {
	logs := captureLog(t)
	call, qs, err := newAskCall(line(t, askRequest))
	require.NoError(t, err)
	require.Len(t, qs, 2)
	for _, q := range qs {
		require.NotEqual(t, uuid.Nil(), q.ID, "the question has an id")
	}
	same(t, qs[0], protocol.Question{ID: qs[0].ID, Header: "Greet", Text: "Greeting?", CallID: new("q1"),
		Form: protocol.Choice{
			Options:  []protocol.Option{{Label: "hello", Description: "Warm.", Recommended: true}, {Label: "hi"}},
			FreeText: true,
		}})
	same(t, qs[1], protocol.Question{ID: qs[1].ID, Header: "Pick", Text: "Which?", CallID: new("q1"),
		Form: protocol.Choice{Options: []protocol.Option{{Label: "a"}, {Label: "b"}}, Multiple: true, FreeText: true}})

	assert.False(t, call.answer(protocol.Reply{Question: qs[0].ID, Options: []int64{0}, Text: new("twice")}), "one reply of two")
	assert.True(t, call.answer(protocol.Reply{Question: qs[1].ID, Options: []int64{0, 1, 7}}), "each reply")
	assert.Equal(t, 1, logs.count("[WARN] the reply to Which? names the option 7"), "lines in the log")

	got, err := call.response()
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"control_response","response":{"subtype":"success","request_id":"r1",`+
		`"response":{"behavior":"allow","updatedInput":{`+
		`"questions":[{"question":"Greeting?","header":"Greet","options":[{"label":"hello (Recommended)","description":"Warm."},`+
		`{"label":"hi","description":""}],"multiSelect":false},`+
		`{"question":"Which?","header":"Pick","options":[{"label":"a","description":""},{"label":"b","description":""}],"multiSelect":true}],`+
		`"answers":{"Greeting?":"hello (Recommended)","Which?":"a, b"},`+
		`"annotations":{"Greeting?":{"notes":"twice"}}}}}}`, string(got))
}

// A question with no options takes a text, which is its answer.
func TestAskCallTextOnly(t *testing.T) {
	call, qs, err := newAskCall(line(t, `{"type":"control_request","request_id":"r2","request":{"subtype":"can_use_tool",`+
		`"tool_name":"AskUserQuestion","tool_use_id":"q2","input":{"questions":[`+
		`{"question":"Name?","header":"Name","options":[],"multiSelect":false}]}}}`))
	require.NoError(t, err)
	require.Len(t, qs, 1)
	same(t, qs[0].Form, protocol.FreeText{})
	require.True(t, call.answer(protocol.Reply{Question: qs[0].ID, Text: new("Ivy")}))
	got, err := call.response()
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"control_response","response":{"subtype":"success","request_id":"r2",`+
		`"response":{"behavior":"allow","updatedInput":{`+
		`"questions":[{"question":"Name?","header":"Name","options":[],"multiSelect":false}],"answers":{"Name?":"Ivy"}}}}}`, string(got))
}

// A reply to a question of another call changes nothing.
func TestAskCallForeignReply(t *testing.T) {
	call, qs, err := newAskCall(line(t, askRequest))
	require.NoError(t, err)
	assert.False(t, call.answer(protocol.Reply{Question: uuid.NewV7(), Options: []int64{0}}))
	assert.False(t, call.answer(protocol.Reply{Question: qs[0].ID, Options: []int64{0}}), "one reply of two")
}

// A call with no question, or with an input that is no object, is refused.
func TestAskCallRefused(t *testing.T) {
	for _, input := range []string{`{"questions":[]}`, `{}`, `"x"`} {
		_, _, err := newAskCall(line(t, `{"type":"control_request","request_id":"r1","request":{"subtype":"can_use_tool",`+
			`"tool_name":"AskUserQuestion","tool_use_id":"q1","input":`+input+`}}`))
		assert.Error(t, err, input)
	}
}

// Claude Code can cut a text inside a UTF-16 pair and write its half as an
// escape: the line still gives its event, and a call with such an input is
// still allowed.
func TestLoneSurrogate(t *testing.T) {
	var c claudeEvents
	got := c.events(line(t, `{"type":"user","parent_tool_use_id":null,"message":{"content":[`+
		`{"type":"tool_result","tool_use_id":"t1","content":"abc\ud83d"}]}}`))
	require.Len(t, got, 1)
	same(t, got[0], protocol.ToolResult{CallID: "t1", Output: "abc\uFFFD"})
	allow, err := allowLine("r1", jsontext.Value(`{"command":"echo \ud83d"}`))
	require.NoError(t, err)
	assert.Contains(t, string(allow), "\"updatedInput\":{\"command\":\"echo \uFFFD\"}")
	assert.Equal(t, "echo \uFFFD", toolArg("Bash", jsontext.Value(`{"command":"echo \ud83d"}`)))

	call, qs, err := newAskCall(line(t, `{"type":"control_request","request_id":"r1","request":{"subtype":"can_use_tool",`+
		`"tool_name":"AskUserQuestion","tool_use_id":"q1","input":{"questions":[`+
		`{"question":"Tea \ud83d?","header":"Drink","options":[{"label":"Tea","description":""}],"multiSelect":false}]}}}`))
	require.NoError(t, err)
	assert.Equal(t, "Tea \uFFFD?", qs[0].Text)
	require.True(t, call.answer(protocol.Reply{Question: qs[0].ID, Options: []int64{0}}))
	resp, err := call.response()
	require.NoError(t, err)
	assert.Contains(t, string(resp), "\"answers\":{\"Tea \uFFFD?\":\"Tea\"}")
}

func TestControlLines(t *testing.T) {
	got, err := errorLine("r1", "no")
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"control_response","response":{"subtype":"error","request_id":"r1","error":"no"}}`, string(got))
	got, err = interruptLine()
	require.NoError(t, err)
	var m struct {
		Type      string `json:"type"`
		RequestID string `json:"request_id"`
		Request   struct {
			Subtype string `json:"subtype"`
		} `json:"request"`
	}
	require.NoError(t, json.Unmarshal(got, &m))
	assert.Equal(t, "control_request", m.Type)
	assert.Equal(t, "interrupt", m.Request.Subtype)
	_, err = uuid.Parse(m.RequestID)
	require.NoError(t, err, "the request id %q", m.RequestID)
}
