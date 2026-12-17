package servo

import (
	"encoding/json/jsontext"
	"maps"
	"path/filepath"
	"slices"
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

// A process that does not end at the end of stdin is killed after the wait.
func TestCodexStopEndsTheProcess(t *testing.T) {
	s, _, p := connected(t, Config{}, fakeHarness(t, "codex", "deaf"), func(s *servo) { s.stopWait = 300 * time.Millisecond })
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
// get changes nothing, and the session still waits for the person.
func TestCodexAnswerIsWork(t *testing.T) {
	s, _, _ := connected(t, Config{Script: true})
	sid := uuid.NewV7()
	ses := &session{anytime: true, open: map[uuid.UUID]bool{}, got: make(chan struct{}, 1), stop: func(error) {}}
	s.mu.Lock()
	s.sessions[sid] = ses
	s.mu.Unlock()
	r := &harnessRun{s: s, sid: sid, in: make(chan []byte, 4)}
	c := newCodexHarness()
	c.thread, c.ready = "m", true
	asked, err := parseItem(jsontext.Value(`{"type":"agentMessage","id":"call_1","questions":[{"title":"Which?","options":["a","b"]}]}`))
	require.NoError(t, err)
	require.True(t, c.message(r, asked))
	require.True(t, r.emit(protocol.TurnEnded{}))
	q := slices.Collect(maps.Keys(ses.open))
	require.Len(t, q, 1)

	other := protocol.Reply{ID: uuid.NewV7(), Session: sid, Question: uuid.NewV7(), Options: []int64{0}}
	c.inbox(r, []protocol.Message{other})
	assert.Empty(t, r.in, "a line for a reply that Codex does not get")

	reply := protocol.Reply{ID: uuid.NewV7(), Session: sid, Question: q[0], Options: []int64{1}}
	s.forward(t.Context(), reply)
	assert.True(t, s.waitsForPerson(ses), "the session waits before Codex gets the answer")
	c.inbox(r, s.take(ses))
	assert.False(t, s.waitsForPerson(ses), "the session waits after Codex got the answer")
	assert.Contains(t, string(<-r.in), `"text":"Which?: b"`)
}
