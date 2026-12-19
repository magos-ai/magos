package servo

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"flag"
	"os"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

var recordCodex = flag.Bool("record-codex", false, "TestCodexCases records each case again with the real codex, on gpt-6-luna")

// codexRecordings are the recorded sessions of Codex, on gpt-6-luna at low
// effort.
var codexRecordings = harnessCases{
	harness: "codex",
	dir:     "testdata/codex",
	cases:   codexCases,
	args:    func(uuid.UUID, bool) []string { return codexArgs },
	model:   []string{"-c", `model="gpt-6-luna"`, "-c", `model_reasoning_effort="low"`},
	filter:  codexFilter,
}

// codexCases are the sessions of Codex. The thread of each case by hand is
// "m", and its first turn "t1".
var codexCases = []recordedCase{
	{"question", `Ask me with your question tool which greeting I prefer, with the options hello and hi, ` +
		`and put " (Recommended)" at the end of the label of hello. Then say my answer and follow my note.`,
		func(d *driver) {
			q := d.until("question").(protocol.Question)
			d.until("turnEnded")
			d.reply(q, []int64{0}, "say it twice")
			d.until("turnEnded")
			d.stop()
		}},
	{"two-questions", `Ask me two questions at once with your question tool: my color, with the options red and blue, ` +
		`and my fruit, with the options apple and pear. Then repeat my answers.`,
		func(d *driver) {
			q1 := d.until("question").(protocol.Question)
			q2 := d.until("question").(protocol.Question)
			d.until("turnEnded")
			d.reply(q1, []int64{1}, "")
			d.reply(q2, []int64{0}, "")
			d.until("turnEnded")
			d.stop()
		}},
	{"send-during-command", "Run `sleep 3` in the shell, then say done.",
		func(d *driver) {
			d.until("toolCall")
			d.send("Also end your reply with the word banana.")
			d.until("turnEnded")
			d.stop()
		}},
	{"stop-during-command", "Run `sleep 30` in the shell, then say done.",
		func(d *driver) {
			d.until("toolCall")
			d.stop()
		}},
	{"turn-then-send", "Say hi in one word.",
		func(d *driver) {
			d.until("turnEnded")
			d.send("Now say bye in one word.")
			d.until("turnEnded")
			d.stop()
		}},
	{"sub-agent", "Spawn one sub-agent with spawn_agent: it runs `sleep 20; echo child-done` in the shell and reports the output. " +
		"Do not wait for it: end your turn at once with the word started.",
		func(d *driver) {
			d.until("turnEnded")
			d.stop()
		}},
	// A restart cuts the turn in the command: the resume tells Codex so, and
	// its turn goes on.
	{"resume-during-command", "Run `sleep 20` in the shell, then say done.",
		func(d *driver) {
			d.until("toolCall")
			d.restart()
			d.until("turnEnded")
			d.stop()
		}},
	// A question stays open through a restart, and its answer starts the next
	// turn.
	{"resume-with-question", "Ask me with your question tool which greeting I prefer, with the options hello and hi. " +
		"Then say my answer.",
		func(d *driver) {
			q := d.until("question").(protocol.Question)
			d.until("turnEnded")
			d.restart()
			d.reply(q, []int64{1}, "")
			d.until("turnEnded")
			d.stop()
		}},
	// An idle session resumes with no message, and waits for the next send.
	{"resume-idle", "Say hi in one word.",
		func(d *driver) {
			d.until("turnEnded")
			d.restart()
			d.send("Now say bye in one word.")
			d.until("turnEnded")
			d.stop()
		}},
	{"exit-by-hand", "", func(d *driver) { d.until("ended") }},
	// An error of thread/start ends the session.
	{"start-error-by-hand", "", func(d *driver) { d.until("ended") }},
	// Each enabled hook that is neither trusted nor managed stops the session
	// before its first turn.
	{"untrusted-hook-by-hand", "", func(d *driver) { d.until("ended") }},
	// A send before the first turn goes after the prompt.
	{"early-send-by-hand", "", func(d *driver) {
		d.send("two")
		d.until("turnEnded")
		d.stop()
	}},
	// A refused message between turns ends the wait for it; in a turn it
	// only says so.
	{"refused-by-hand", "", func(d *driver) {
		d.until("turnEnded")
		d.send("x")
		d.until("turnEnded")
		d.send("y")
		d.until("started")
		d.send("z")
		d.until("turnEnded")
		d.stop()
	}},
	// A request of Codex gets an error, and a failed turn says why.
	{"failed-turn-by-hand", "", func(d *driver) {
		d.until("turnEnded")
		d.stop()
	}},
	// The end of a turn waits for another thread that is active.
	{"collab-by-hand", "", func(d *driver) {
		d.until("turnEnded")
		d.stop()
	}},
	// While another thread works, the turn has not ended for the person.
	{"collab-never-ends-by-hand", "", func(d *driver) { d.until("ended") }},
	// The end of a turn waits for the result of the Agent step of a
	// sub-agent, which comes after its thread is idle.
	{"sub-agent-by-hand", "", func(d *driver) {
		d.until("turnEnded")
		d.stop()
	}},
	// An interrupted sub-agent stops working, and its Agent step fails.
	{"sub-agent-interrupted-by-hand", "", func(d *driver) {
		d.until("turnEnded")
		d.stop()
	}},
}

// Each recorded session of Codex plays again through the adapter.
func TestCodexCases(t *testing.T) {
	testCases(t, codexRecordings, *recordCodex)
}

// A recording of Codex holds none of the fields that name the person, their
// computer or their plan.
func TestPrivateTextOfCodex(t *testing.T) {
	for _, line := range []string{
		`in: {"id":1,"result":{"codexHome":"x"}}`,
		`in: {"method":"remoteControl/status/changed","params":{"installationId":"x"}}`,
		`in: {"method":"account/updated","params":{"planType":"pro"}}`,
	} {
		assert.NotEmpty(t, privateText(line+"\n"), line)
	}
	host, err := os.Hostname()
	require.NoError(t, err)
	if short, _, _ := strings.Cut(host, "."); len(host) > 3 && short != "localhost" { // privateText skips words of any text
		assert.NotEmpty(t, privateText(`in: {"text":"on `+host+`"}`+"\n"), "the host name")
	}
}

// The filter of a recording keeps the lines that the adapter reads, and of
// the responses of the start only the fields that it reads.
func TestCodexFilter(t *testing.T) {
	keep := codexFilter()
	kept := func(line string) string {
		t.Helper()
		got, ok := keep(line)
		require.True(t, ok, line)
		return got
	}
	dropped := func(line string) {
		t.Helper()
		_, ok := keep(line)
		assert.False(t, ok, line)
	}
	response := func(line string) string {
		t.Helper()
		return strings.TrimPrefix(kept("in: "+line), "in: ")
	}
	kept(`out: {"id":1,"method":"initialize","params":{}}`)
	assert.JSONEq(t, `{"id":1,"result":{}}`, response(`{"id":1,"result":{"userAgent":"u","codexHome":"~/.codex"}}`))
	kept(`out: {"id":2,"method":"thread/start","params":{}}`)
	assert.JSONEq(t, `{"id":2,"result":{"thread":{"id":"m"},"model":"gpt-6-luna"}}`,
		response(`{"id":2,"result":{"thread":{"id":"m","path":"~/.codex/rollout.jsonl"},"model":"gpt-6-luna","cwd":"<tmp>"}}`))
	// The process of a restart counts its ids from 1 again.
	kept(`out: {"id":2,"method":"thread/resume","params":{}}`)
	assert.JSONEq(t, `{"id":2,"result":{"thread":{"id":"m"},"model":"gpt-6-luna"}}`,
		response(`{"id":2,"result":{"thread":{"id":"m","path":"~/.codex/rollout.jsonl","turns":[]},"model":"gpt-6-luna","cwd":"<tmp>"}}`))
	kept(`out: {"id":3,"method":"hooks/list","params":{}}`)
	assert.JSONEq(t, `{"id":3,"result":{"data":[{"hooks":[{"enabled":true,"trustStatus":"untrusted","sourcePath":"~/u.json"}]}]}}`,
		response(`{"id":3,"result":{"data":[{"cwd":"<tmp>","hooks":[`+
			`{"enabled":true,"trustStatus":"trusted","sourcePath":"~/t.json","command":"my-hook --secret"},`+
			`{"enabled":true,"trustStatus":"managed","sourcePath":"~/m.json"},`+
			`{"enabled":false,"trustStatus":"untrusted","sourcePath":"~/off.json"},`+
			`{"enabled":true,"trustStatus":"untrusted","sourcePath":"~/u.json","command":"my-hook"}],"errors":[],"warnings":[]}]}}`))
	line := `in: {"method":"item/completed","params":{"threadId":"m","item":{"type":"agentMessage","id":"a","text":"hi"}}}`
	assert.Equal(t, line, kept(line))
	line = `in: {"method":"turn/completed","params":{"threadId":"m","turn":{"id":"t1","status":"completed"}}}`
	assert.Equal(t, line, kept(line))
	dropped(`in: {"method":"item/completed","params":{"threadId":"m","item":{"type":"reasoning","id":"r"}}}`)
	dropped(`in: {"method":"remoteControl/status/changed","params":{"installationId":"x"}}`)
	// A request of Codex keeps only what the adapter reads: an elicitation
	// names an MCP server of the person.
	assert.JSONEq(t, `{"id":"e1","method":"mcpServer/elicitation/request"}`,
		response(`{"id":"e1","method":"mcpServer/elicitation/request","params":{"serverName":"mine"}}`))
	dropped(`err: a line of the config of the person`)
}

// codexFilter keeps each line to Codex, no line of its stderr, which holds
// the config of the person, and of its stdout only the lines that the adapter
// reads: the responses, of the start with only the fields that it reads and
// the hooks that stop a session, the id and the method of each request of
// Codex, the notifications that the adapter reads, and of the items only
// those that give events.
func codexFilter() lineFilter {
	methods := map[string]string{} // the method of each request to Codex, by its id
	return func(line string) (string, bool) {
		prefix, body, _ := strings.Cut(line, ": ")
		switch prefix {
		case "out":
			if l, err := parseRPC([]byte(body)); err == nil && l.Method != "" && len(l.ID) > 0 {
				methods[string(l.ID)] = l.Method
			}
			return line, true
		case "err":
			return "", false
		}
		l, err := parseRPC([]byte(body))
		if err != nil {
			return "", false
		}
		switch {
		case l.Method == "":
			return "in: " + codexResponse(methods[string(l.ID)], l, body), true
		case len(l.ID) > 0:
			// A request of Codex: the adapter reads its id and its method.
			b, _ := json.Marshal(struct { // a struct of a string and a JSON value always marshals
				ID     jsontext.Value `json:"id"`
				Method string         `json:"method"`
			}{l.ID, l.Method})
			return "in: " + string(b), true
		case !slices.Contains(codexNotifications, l.Method):
			return "", false
		case l.Method == "item/started" || l.Method == "item/completed":
			return line, codexItemGivesEvent(l)
		}
		return line, true
	}
}

// codexItemGivesEvent reports whether the item of l gives an event, as item of
// codex.go reads it: a step when it starts, and a step, a message or a
// sub-agent when it completes.
func codexItemGivesEvent(l rpcLine) bool {
	var p codexParams
	if json.Unmarshal(l.Params, &p) != nil {
		return false
	}
	it, err := parseItem(p.Item)
	if err != nil {
		return false
	}
	if l.Method == "item/started" {
		_, ok := stepCall(it, p.Item)
		return ok
	}
	_, ok := stepResult(it)
	return ok || it.Type == "agentMessage" || it.Type == "subAgentActivity"
}

// codexResponse gives the response l, as body, to a request of method, with
// only the fields that the adapter reads of the responses of the start.
func codexResponse(method string, l rpcLine, body string) string {
	var result any
	switch {
	case l.Error != nil:
		return body
	case method == "initialize":
		result = struct{}{}
	case method == "thread/start" || method == "thread/resume":
		var r codexThread
		_ = json.Unmarshal(l.Result, &r) // an error keeps the fields that it read
		result = r
	case method == "hooks/list":
		var r struct {
			Data []struct {
				Hooks []codexHook `json:"hooks"`
			} `json:"data"`
		}
		_ = json.Unmarshal(l.Result, &r) // an error keeps the fields that it read
		for i, e := range r.Data {
			// The other hooks are the config of the person, and change nothing.
			r.Data[i].Hooks = slices.DeleteFunc(e.Hooks, func(h codexHook) bool { return !h.untrusted() })
		}
		result = r
	default:
		return body
	}
	// A struct of strings and bools always marshals.
	b, _ := json.Marshal(struct {
		ID     jsontext.Value `json:"id"`
		Result any            `json:"result"`
	}{l.ID, result})
	return string(b)
}
