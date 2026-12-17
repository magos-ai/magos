package servo

import (
	"encoding/json/jsontext"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// A command item as Codex 0.178.0 wrote it.
const sleepItem = `{"type":"commandExecution","id":"exec-1","command":"/bin/zsh -lc 'sleep 8'","cwd":"<tmp>",` +
	`"status":"completed","commandActions":[{"type":"unknown","command":"sleep 8"}],"aggregatedOutput":null,"exitCode":0}`

// Each kind of step gives its call at item/started and its result at
// item/completed, by the step table of the spec.
func TestCodexSteps(t *testing.T) {
	tests := []struct {
		name, item string
		call       protocol.ToolCall
		result     protocol.ToolResult
	}{
		{"a command with one action gives its command", sleepItem,
			protocol.ToolCall{Name: "Shell", Arg: "sleep 8"}, protocol.ToolResult{}},
		{"a command with two actions gives the whole command, and a code other than 0 an error",
			`{"type":"commandExecution","id":"exec-1","command":"/bin/zsh -lc 'a; b'","status":"completed",` +
				`"commandActions":[{"command":"a"},{"command":"b"}],"aggregatedOutput":"out","exitCode":1}`,
			protocol.ToolCall{Name: "Shell", Arg: "/bin/zsh -lc 'a; b'"}, protocol.ToolResult{Output: "out", IsError: true}},
		{"a command that did not complete is an error",
			`{"type":"commandExecution","id":"exec-1","command":"x","status":"failed","commandActions":[]}`,
			protocol.ToolCall{Name: "Shell", Arg: "x"}, protocol.ToolResult{IsError: true}},
		{"a file change gives its first path",
			`{"type":"fileChange","id":"exec-1","status":"completed","changes":[{"path":"a.go","kind":"update"},{"path":"b.go"}]}`,
			protocol.ToolCall{Name: "Edit", Arg: "a.go"}, protocol.ToolResult{}},
		{"an MCP call gives its server and tool, and the text of its result",
			`{"type":"mcpToolCall","id":"exec-1","server":"s","tool":"t","status":"completed","arguments":{},` +
				`"result":{"content":[{"type":"text","text":"one"},{"type":"image"},{"type":"text","text":"two"}]}}`,
			protocol.ToolCall{Name: "s/t"}, protocol.ToolResult{Output: "one\ntwo"}},
		{"an MCP call with an error gives its message",
			`{"type":"mcpToolCall","id":"exec-1","server":"s","tool":"t","status":"failed","arguments":{},"error":{"message":"no"}}`,
			protocol.ToolCall{Name: "s/t"}, protocol.ToolResult{Output: "no", IsError: true}},
		{"an MCP call whose tool gave an error has a result and no error, and fails",
			`{"type":"mcpToolCall","id":"exec-1","server":"s","tool":"t","status":"failed","arguments":{},` +
				`"result":{"content":[{"type":"text","text":"not found"}]},"error":null}`,
			protocol.ToolCall{Name: "s/t"}, protocol.ToolResult{Output: "not found", IsError: true}},
		{"an MCP call that failed with no result and no error fails",
			`{"type":"mcpToolCall","id":"exec-1","server":"s","tool":"t","status":"failed","arguments":{},"result":null,"error":null}`,
			protocol.ToolCall{Name: "s/t"}, protocol.ToolResult{IsError: true}},
		{"a web search gives its query",
			`{"type":"webSearch","id":"exec-1","query":"go json"}`,
			protocol.ToolCall{Name: "WebSearch", Arg: "go json"}, protocol.ToolResult{}},
		{"a call of the collab tools gives its tool, and a failure an error",
			`{"type":"collabAgentToolCall","id":"exec-1","tool":"spawnAgent","status":"failed","senderThreadId":"m",` +
				`"receiverThreadIds":[],"agentsStates":{}}`,
			protocol.ToolCall{Name: "Agent", Arg: "spawnAgent"}, protocol.ToolResult{IsError: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := jsontext.Value(tt.item)
			it, err := parseItem(raw)
			require.NoError(t, err)
			tt.call.CallID, tt.call.Input = "exec-1", tt.item
			tt.result.CallID = "exec-1"
			call, ok := stepCall(it, raw)
			require.True(t, ok)
			assert.Equal(t, tt.call, call)
			result, ok := stepResult(it)
			require.True(t, ok)
			assert.Equal(t, tt.result, result)
		})
	}
}

// An item that is no step gives no call and no result.
func TestCodexStepsSkipOtherItems(t *testing.T) {
	for _, item := range []string{
		`{"type":"agentMessage","id":"m1","text":"hi"}`,
		`{"type":"reasoning","id":"r1"}`,
		`{"type":"subAgentActivity","id":"s1","kind":"started","agentThreadId":"c","agentPath":"/root/a"}`,
	} {
		raw := jsontext.Value(item)
		it, err := parseItem(raw)
		require.NoError(t, err)
		_, ok := stepCall(it, raw)
		assert.False(t, ok, item)
		_, ok = stepResult(it)
		assert.False(t, ok, item)
	}
}

// The questions of a message become asked questions, and their replies one
// user message.
func TestCodexQuestions(t *testing.T) {
	it, err := parseItem(jsontext.Value(`{"type":"agentMessage","id":"call_1","delivery":"async",` +
		`"text":"Which greeting?\n- hello\n- hi","questions":[{"title":"Which greeting?",` +
		`"options":["hello (Recommended)","hi"]},{"title":"Name?","options":[]}]}`))
	require.NoError(t, err)
	asked := askedOf(it)
	require.Len(t, asked, 2)
	call, qs := newQuestionCall(it.ID, asked)
	call.answer(protocol.Reply{Question: qs[0].ID, Options: []int64{0}, Text: new("twice")})
	call.answer(protocol.Reply{Question: qs[1].ID, Text: new("Ivy")})
	assert.Equal(t, "Which greeting?: hello (Recommended)\nNote: twice\nName?: Ivy", answerText(call))

	it, err = parseItem(jsontext.Value(`{"type":"agentMessage","id":"m1","text":"hi"}`))
	require.NoError(t, err)
	assert.Empty(t, askedOf(it), "a message with no questions")
}

// A notification that the adapter does not read writes nothing to the log,
// whatever the shape of its params: at the start of each session, Codex
// sends a status as a string.
func TestCodexSkipsOtherNotifications(t *testing.T) {
	logs := captureLog(t)
	c := newCodexHarness()
	for _, line := range []string{
		`{"method":"remoteControl/status/changed","params":{"status":"connected","installationId":"x"}}`,
		`{"method":"mcpServer/startupStatus/updated","params":{"name":"m","status":"ready"}}`,
	} {
		assert.True(t, c.line(&harnessRun{}, []byte(line)), line)
	}
	assert.Equal(t, 0, logs.count("[WARN]"), "lines in the log")
}

// An interaction with a sub-agent holds no end of a turn: no completed may
// follow it, and the status of its thread holds the turn while it works.
func TestCodexInteractionHoldsNoTurn(t *testing.T) {
	c := newCodexHarness()
	assert.True(t, c.subAgent(&harnessRun{}, codexItem{Type: "subAgentActivity", Kind: "interacted", AgentThreadID: "c"}, nil))
	assert.Empty(t, c.agents)
}

// A thread that closes stops working, also with no change of its status.
func TestCodexClosedThreadStopsWorking(t *testing.T) {
	c := newCodexHarness()
	c.thread, c.threads["c"] = "m", true
	assert.True(t, c.line(&harnessRun{}, []byte(`{"method":"thread/closed","params":{"threadId":"c"}}`)))
	assert.Empty(t, c.threads)
}
