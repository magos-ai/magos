package servo

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

var codexStarted = protocol.Started{Harness: "codex", Model: "fake"}

// The session runs codex app-server in its own folder, with the id of the
// session, and a stop after a turn ends it as done and ends the process.
func TestCodexStarts(t *testing.T) {
	s, _, p := connected(t, Config{}, fakeHarness(t, "codex", "chat"))
	m := p.startHarness("codex", "Hello.", nil)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, codexStarted, protocol.AgentText{Text: "echo: Hello."}, protocol.TurnEnded{})
	info := fakeInfoOf(t, s, m.Session)
	assert.Equal(t, codexArgs, info.Args)
	want, err := filepath.EvalSymlinks(filepath.Join(s.cfg.Dir, "sessions", m.Session.String()))
	require.NoError(t, err)
	got, err := filepath.EvalSymlinks(info.Dir)
	require.NoError(t, err)
	assert.Equal(t, want, got, "the folder of the process")
	assert.Equal(t, m.Session.String(), info.Session, "MAGOS_SESSION")
	p.stopSession(5, m.Session)
	p.bodies(6, m.Session, protocol.Ended{Outcome: protocol.EndingDone})
	gone(t, info.Pid)
}

// A resume of a thread with no turn writes thread/resume in place of
// thread/start, then hooks/list as a start does, and then the turn/start of
// the first message, which gives the prompt.
func TestCodexResumeRequests(t *testing.T) {
	s, _, p := connected(t, Config{}, fakeHarness(t, "codex", "chat"))
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "codex", Prompt: "Hello."}
	ses := addRun(t, s, run{start: m, hid: "t", own: true}, fact{Kind: kindText, ID: m.ID, Text: m.Prompt},
		fact{Kind: kindWrote, IDs: []uuid.UUID{m.ID}})
	runResumed(t, s, newCodexHarness(), ses)
	p.bodies(1, m.Session, codexStarted, protocol.AgentText{Text: "echo: " + cutTurnWords + "\n\n" + sentWords + "\n\nHello."},
		protocol.TurnEnded{})
	var methods []string
	var resume map[string]any
	for line := range strings.Lines(string(fakeFile(t, s, m.Session, "requests.jsonl"))) {
		var req struct {
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		require.NoError(t, json.Unmarshal([]byte(line), &req))
		methods = append(methods, req.Method)
		if req.Method == "thread/resume" {
			resume = req.Params
		}
	}
	assert.Equal(t, []string{"initialize", "initialized", "thread/resume", "hooks/list", "turn/start"}, methods)
	assert.Equal(t, map[string]any{
		"threadId": "t", "approvalPolicy": "never", "sandbox": "danger-full-access",
		"developerInstructions": codexInstructions, "excludeTurns": true,
	}, resume)
	row := rowOf(t, s, m.Session)
	assert.Equal(t, "t", row.hid)
	assert.Empty(t, row.state.texts, "the prompt left at the end of the turn")
}

// A thread/resume that Codex refuses ends the session as failed.
func TestCodexResumeRefusedFails(t *testing.T) {
	s, _, p := connected(t, Config{}, fakeHarness(t, "codex", "chat"))
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "codex", Prompt: "Hello."}
	runResumed(t, s, newCodexHarness(), addRun(t, s, run{start: m, hid: "gone", own: true}, idleFact))
	p.bodies(1, m.Session, failed("no rollout found for thread id gone"))
}

// The prompt and a send that wait for the hooks of the thread are written
// only with their turn/start: then servo.db marks them. The answer of
// thread/start gives the thread, which the run owns from then on.
func TestCodexWroteAtTurnStart(t *testing.T) {
	s, _, _ := connected(t, Config{})
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "codex", Prompt: "Hello."}
	ses, r := testRun(t, s, m)
	c := newCodexHarness()
	_, err := c.command(t.TempDir(), sessionItems{}, "", nil)
	require.NoError(t, err)
	c.begin(r, m, nil)
	require.True(t, c.line(r, []byte(`{"id":1,"result":{}}`)))
	require.True(t, c.line(r, []byte(`{"id":2,"result":{"thread":{"id":"t"},"model":"fake"}}`)))
	row := rowOf(t, s, m.Session)
	assert.True(t, row.own, "the run owns the thread")
	assert.Equal(t, "t", row.hid)
	send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Also this."}
	s.forward(t.Context(), send)
	c.inbox(r, s.take(ses))
	assert.Equal(t, []textItem{{seq: 1, id: m.ID, text: "Hello."}, {seq: 2, id: send.ID, text: "Also this."}}, stateOf(s, ses).texts,
		"the texts before their turn/start")
	require.True(t, c.line(r, []byte(`{"id":3,"result":{"data":[]}}`)))
	assert.Equal(t, []textItem{{seq: 1, id: m.ID, text: "Hello.", wrote: true}, {seq: 2, id: send.ID, text: "Also this.", wrote: true}},
		rowOf(t, s, m.Session).state.texts, "the texts after their turn/start")
	var starts int
	for range len(r.in) {
		if strings.Contains(string(<-r.in), `"method":"turn/start"`) {
			starts++
		}
	}
	assert.Equal(t, 2, starts, "the turn/starts of the prompt and the send")
}

// A process that does not end at the end of stdin is killed after the wait.
func TestCodexStopEndsTheProcess(t *testing.T) {
	s, _, p := connected(t, Config{}, fakeHarness(t, "codex", "deaf"), func(s *servo) { s.stopWait = time.Millisecond })
	m := p.startHarness("codex", "Hello.", nil)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID})
	info := fakeInfoOf(t, s, m.Session)
	p.stopSession(2, m.Session)
	p.bodies(3, m.Session, protocol.Ended{Outcome: protocol.EndingCancelled, Text: "stopped"})
	gone(t, info.Pid)
}

// When the Servo stops, the process of each Codex session ends.
func TestServoStopEndsCodex(t *testing.T) {
	f := listen(t)
	s, stop := startServo(t, Config{Core: f.sock}, fakeHarness(t, "codex", "chat"))
	p, _ := f.accept()
	p.welcome(s, 0)
	m := p.startHarness("codex", "Hello.", nil)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, codexStarted, protocol.AgentText{Text: "echo: Hello."}, protocol.TurnEnded{})
	info := fakeInfoOf(t, s, m.Session)
	stop()
	gone(t, info.Pid)
}

// The answer of Codex to its questions, after the turn that asked ended, is
// work: Codex starts a turn with it. So a stop right after it, before
// turn/started, ends the session as cancelled. A reply that Codex does not
// get writes nothing.
func TestCodexAnswerIsWork(t *testing.T) {
	s, _, _ := connected(t, Config{Script: true})
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "codex"}
	sid := m.Session
	ses, r := testRun(t, s, m)
	r.wrote(m.ID)
	c := newCodexHarness()
	c.thread, c.ready = "m", true
	asked, err := parseItem(jsontext.Value(`{"type":"agentMessage","id":"call_1","questions":[{"title":"Which?","options":["a","b"]}]}`))
	require.NoError(t, err)
	require.True(t, c.message(r, asked))
	require.True(t, r.emit(protocol.TurnEnded{}))
	st := stateOf(s, ses)
	require.Len(t, st.asked, 1)
	q := st.asked[0].question.ID

	other := protocol.Reply{ID: uuid.NewV7(), Session: sid, Question: uuid.NewV7(), Options: []int64{0}}
	c.inbox(r, []protocol.Message{other})
	assert.Empty(t, r.in, "a line for a reply that Codex does not get")

	reply := protocol.Reply{ID: uuid.NewV7(), Session: sid, Question: q, Options: []int64{1}}
	s.forward(t.Context(), reply)
	assert.Equal(t, turnIdle, stateOf(s, ses).turn, "the turn before Codex gets the answer")
	c.inbox(r, s.take(ses))
	assert.Equal(t, turnRunning, stateOf(s, ses).turn, "the turn after Codex got the answer")
	assert.False(t, s.waitsForPerson(ses), "the session waits after Codex got the answer")
	assert.Contains(t, string(<-r.in), `"text":"Which?: b"`)
}
