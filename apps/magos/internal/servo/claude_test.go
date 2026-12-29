package servo

import (
	json "encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

var claudeStarted = protocol.Started{Harness: "claude", Model: "fake"}

// startHarness sends the start of a new session of harness.
func (p *peer) startHarness(harness, prompt string, repository *string) protocol.Start {
	p.t.Helper()
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: harness, Prompt: prompt, Repository: repository}
	p.send(m)
	return m
}

// stopSession sends a stop of the session sid, and checks its taken at seq.
func (p *peer) stopSession(seq int64, sid uuid.UUID) {
	p.t.Helper()
	stop := protocol.Stop{ID: uuid.NewV7(), Session: sid}
	p.send(stop)
	p.bodies(seq, sid, protocol.Taken{Command: stop.ID})
}

// fakeFile reads the file name in the folder of the session sid.
func fakeFile(t *testing.T, s *servo, sid uuid.UUID, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(s.cfg.Dir, "sessions", sid.String(), name))
	require.NoError(t, err)
	return b
}

// fakeInfoOf waits for fake.json of the session sid, and reads it.
func fakeInfoOf(t *testing.T, s *servo, sid uuid.UUID) fakeInfo {
	t.Helper()
	return fakeInfoIn(t, filepath.Join(s.cfg.Dir, "sessions", sid.String()))
}

// fakeInfoIn waits for fake.json in the folder dir of a session, and reads
// it.
func fakeInfoIn(t *testing.T, dir string) fakeInfo {
	t.Helper()
	path := filepath.Join(dir, "fake.json")
	require.Eventually(t, func() bool { _, err := os.Stat(path); return err == nil }, waitLimit, 10*time.Millisecond, "fake.json")
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	var info fakeInfo
	require.NoError(t, json.Unmarshal(b, &info))
	return info
}

// gone checks that the process pid has ended and was waited for.
func gone(t *testing.T, pid int) {
	t.Helper()
	require.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH, "the process %d", pid)
}

// ended waits until the process pid, a child of a child, has ended: the
// system waits for it after its parent ends, not the test.
func ended(t *testing.T, pid int) {
	t.Helper()
	require.NotZero(t, pid, "the pid of the child")
	require.Eventually(t, func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }, waitLimit, 10*time.Millisecond,
		"the process %d", pid)
}

// The session runs in its own folder, with the flags of isolation, the id of
// the session, and none of the variables of a Claude Code session. The process
// leads a session of processes of its own, with no terminal. The signals to
// its group at its end log nothing.
func TestClaudeStartsIsolated(t *testing.T) {
	t.Setenv("CLAUDECODE", "1")
	logs := captureLog(t)
	s, _, p := connected(t, Config{}, fakeHarness(t, "claude", "chat"))
	m := p.startHarness("claude", "Hello.", nil)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, claudeStarted, protocol.AgentText{Text: "echo: Hello."}, protocol.TurnEnded{})
	info := fakeInfoOf(t, s, m.Session)
	assert.Equal(t, append(slices.Clone(claudeArgs), "--settings", claudeSettings(nil), "--session-id", m.Session.String()), info.Args)
	want, err := filepath.EvalSymlinks(filepath.Join(s.cfg.Dir, "sessions", m.Session.String()))
	require.NoError(t, err)
	got, err := filepath.EvalSymlinks(info.Dir)
	require.NoError(t, err)
	assert.Equal(t, want, got, "the folder of the process")
	assert.Equal(t, m.Session.String(), info.Session, "MAGOS_SESSION")
	assert.False(t, info.ClaudeCode, "CLAUDECODE is set")
	assert.Equal(t, info.Pid, info.Sid, "the process leads its session")
	p.stopSession(5, m.Session)
	p.bodies(6, m.Session, protocol.Ended{Outcome: protocol.EndingDone})
	gone(t, info.Pid)
	assert.Zero(t, logs.count("[WARN]"), "warnings in the log")
}

// A long send while Claude Code writes much output holds neither side: the
// session takes both, and a stop ends it.
func TestClaudeLongSendDuringOutput(t *testing.T) {
	_, _, p := connected(t, Config{}, fakeHarness(t, "claude", "chat"))
	m := p.startHarness("claude", "flood", nil)
	long := strings.Repeat("y", 1<<20)
	p.send(protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: long})
	d := &driver{t: t, p: p, sid: m.Session, next: 1}
	d.until("turnEnded")
	d.until("turnEnded")
	d.stop()
	assert.Equal(t, protocol.Ended{Outcome: protocol.EndingDone}, d.kept[len(d.kept)-1])
	flood, n := protocol.AgentText{Text: strings.Repeat("x", 256<<10)}, 0
	for _, b := range d.kept {
		if b == flood {
			n++
		}
	}
	assert.Equal(t, 16, n, "the long texts come whole")
	assert.Contains(t, d.kept, protocol.AgentText{Text: "echo: " + long}, "the long send came whole")
}

// A process that does not end at the end of stdin gets SIGTERM after the wait,
// with its group and its strays, and each process that outlives it gets
// SIGKILL.
func TestClaudeKilledAfterTheWait(t *testing.T) {
	s, _, p := connected(t, Config{}, fakeHarness(t, "claude", "deaf"), func(s *servo) { s.stopWait = time.Millisecond })
	m := p.startHarness("claude", "Hello.", nil)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID})
	info := fakeInfoOf(t, s, m.Session)
	start := time.Now()
	p.stopSession(2, m.Session)
	p.bodies(3, m.Session, protocol.Ended{Outcome: protocol.EndingCancelled, Text: "stopped"})
	assert.Less(t, time.Since(start), 3*time.Second, "the kill comes after the stop wait, not after quitWait")
	gone(t, info.Pid)
	require.Len(t, info.Children, 4, "the children of the fake")
	for _, pid := range info.Children {
		ended(t, pid)
	}
	assert.Equal(t, "\n", string(fakeFile(t, s, m.Session, "termed")), "the child got SIGTERM first")
	assert.Equal(t, "\n", string(fakeFile(t, s, m.Session, "stray-termed")), "the stray got SIGTERM first")
}

// A process that ends by itself ends its strays too, the processes in an OS
// session of their own, as the Bash tool of Claude Code starts them: each
// gets SIGTERM, and SIGKILL when it ignores it.
func TestClaudeEndsItsStraysWhenItEnds(t *testing.T) {
	s, _, p := connected(t, Config{}, fakeHarness(t, "claude", "strays"))
	m := p.startHarness("claude", "Hello.", nil)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID})
	info := fakeInfoOf(t, s, m.Session)
	body[protocol.Ended](p, 2, m.Session)
	require.Len(t, info.Children, 2, "the strays of the fake")
	for _, pid := range info.Children {
		ended(t, pid)
	}
	assert.Equal(t, "\n", string(fakeFile(t, s, m.Session, "stray-termed")), "the stray cleaned up")
}

// A process that ends by itself ends its group too: its child, which ignores
// SIGTERM and holds stderr, gets SIGKILL, and the session ends.
func TestClaudeEndsItsGroupWhenItEnds(t *testing.T) {
	s, _, p := connected(t, Config{}, fakeHarness(t, "claude", "leaves"))
	m := p.startHarness("claude", "Hello.", nil)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID})
	info := fakeInfoOf(t, s, m.Session)
	e := body[protocol.Ended](p, 2, m.Session)
	assert.Equal(t, protocol.EndingFailed, e.Outcome, "the outcome of a process that ends by itself")
	require.Len(t, info.Children, 1, "the children of the fake")
	ended(t, info.Children[0])
}

// At the end of a process by itself, its child gets SIGTERM and the time to
// clean up before the SIGKILL, also when no process holds stderr.
func TestClaudeGroupCleansUpAtItsEnd(t *testing.T) {
	s, _, p := connected(t, Config{}, fakeHarness(t, "claude", "tidy"))
	m := p.startHarness("claude", "Hello.", nil)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID})
	info := fakeInfoOf(t, s, m.Session)
	body[protocol.Ended](p, 2, m.Session)
	require.Len(t, info.Children, 1, "the children of the fake")
	ended(t, info.Children[0])
	assert.Equal(t, "\n", string(fakeFile(t, s, m.Session, "termed")), "the child cleaned up")
}

// A process that ignores SIGTERM and keeps stdout open gets SIGKILL termWait
// after the SIGTERM.
func TestClaudeIgnoringSIGTERMIsKilled(t *testing.T) {
	s, _, p := connected(t, Config{}, fakeHarness(t, "claude", "numb"), func(s *servo) { s.stopWait = time.Millisecond })
	m := p.startHarness("claude", "Hello.", nil)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID})
	info := fakeInfoOf(t, s, m.Session)
	p.stopSession(2, m.Session)
	p.bodies(3, m.Session, protocol.Ended{Outcome: protocol.EndingCancelled, Text: "stopped"})
	gone(t, info.Pid)
}

// A process that ends by itself ends the session as failed, with its code
// and the last line of stderr. A send after it changes nothing.
func TestClaudeEndsWithACode(t *testing.T) {
	logs := captureLog(t)
	_, _, p := connected(t, Config{}, fakeHarness(t, "claude", "exit3"))
	m := p.startHarness("claude", "Hello.", nil)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID},
		protocol.Ended{Outcome: protocol.EndingFailed, Text: "claude ended with code 3: boom"})
	send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Hello."}
	p.send(send)
	p.bodies(3, m.Session, protocol.Taken{Command: send.ID})
	assert.Equal(t, 1, logs.count("[INFO] send "+send.ID.String()+" changes nothing"), "lines in the log")
}

func TestClaudeNotFound(t *testing.T) {
	_, _, p := connected(t, Config{}, loginOn(t, t.TempDir()))
	m := p.startHarness("claude", "Hello.", nil)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID},
		protocol.Ended{Outcome: protocol.EndingFailed, Text: "claude is not on the PATH of the login shell"})
}

func TestStartWithNoCloneAddress(t *testing.T) {
	_, _, p := connected(t, Config{}, fakeHarness(t, "claude", "chat"))
	m := p.startHarness("claude", "Hello.", new("a/b"))
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, protocol.Ended{Outcome: protocol.EndingFailed,
		Text: "the core sent no clone address: update the core"})
}

// A resume gives --resume with the session of Claude Code, and a start
// --session-id.
func TestClaudeResumeArgs(t *testing.T) {
	dir := t.TempDir()
	argv, err := (&claudeHarness{}).command(dir, sessionItems{}, "h", &resumption{})
	require.NoError(t, err)
	assert.Equal(t, []string{"--resume", "h"}, argv[len(argv)-2:])
	assert.NotContains(t, argv, "--session-id")
	argv, err = (&claudeHarness{}).command(dir, sessionItems{}, "h", nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"--session-id", "h"}, argv[len(argv)-2:])
	assert.NotContains(t, argv, "--resume")
}

// A call of the process before a restart gets its answer as a user message
// once its last reply comes, with the reply that it had before the restart,
// and the answer leaves the state at the end of its turn.
func TestClaudeResumedAnswerIsAUserMessage(t *testing.T) {
	s, _, p := connected(t, Config{}, fakeHarness(t, "claude", "chat"))
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Ask me."}
	color := waiting(entryOf("toolu_1", "Color?", "red", "blue"))
	greeting := waiting(entryOf("toolu_1", "Greeting?", "hello (Recommended)", "hi"))
	hid := uuid.NewV7().String()
	ses := addRun(t, s, run{start: m, hid: hid, own: true}, color, greeting, replied(color, 1))
	runResumed(t, s, &claudeHarness{calls: map[string]*askCall{}}, ses)
	info := fakeInfoOf(t, s, m.Session)
	assert.Equal(t, []string{"--resume", hid}, info.Args[len(info.Args)-2:])
	reply := protocol.Reply{
		ID: uuid.NewV7(), Session: m.Session, Question: greeting.Question.ID, Options: []int64{0}, Text: new("say it twice"),
	}
	p.send(reply)
	// The fake echoes a user message only.
	p.bodies(1, m.Session, protocol.Taken{Command: reply.ID}, claudeStarted,
		protocol.AgentText{Text: "echo: Color?: blue\nGreeting?: hello (Recommended)\nNote: say it twice"}, protocol.TurnEnded{})
	assert.Empty(t, rowOf(t, s, m.Session).state.asked, "the answer left at the end of its turn")
}

// Claude Code lost the call that waited for the person, so each message before
// the answer says that the question is open: the first one of the resume, and
// one that comes later.
func TestClaudeResumedMessageNamesTheOpenQuestion(t *testing.T) {
	s, _, p := connected(t, Config{}, fakeHarness(t, "claude", "chat"))
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Ask me."}
	color, size := waiting(entryOf("toolu_1", "Color?", "red", "blue")), waiting(entryOf("toolu_2", "Size?", "s", "m"))
	kept := fact{Kind: kindText, ID: uuid.NewV7(), Text: "The step ended."}
	runResumed(t, s, &claudeHarness{calls: map[string]*askCall{}}, addRun(t, s, run{start: m, hid: "h", own: true}, color, size, kept))
	echo := func(text string) protocol.AgentText { return protocol.AgentText{Text: "echo: " + text} }
	p.bodies(1, m.Session, claudeStarted, echo(sentWords+"\n\nThe step ended.\n\n"+stillOpenText), protocol.TurnEnded{})
	later := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Another step ended."}
	p.send(later)
	p.bodies(4, m.Session, protocol.Taken{Command: later.ID}, claudeStarted, echo("Another step ended.\n\n"+stillOpenText),
		protocol.TurnEnded{})
	for i, q := range []fact{color, size} {
		reply := protocol.Reply{ID: uuid.NewV7(), Session: m.Session, Question: q.Question.ID, Options: []int64{0}}
		p.send(reply)
		want := []string{"Color?: red\n\n" + stillOpenText, "Size?: s"}[i]
		p.bodies(int64(8+4*i), m.Session, protocol.Taken{Command: reply.ID}, claudeStarted, echo(want), protocol.TurnEnded{})
	}
	last := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Thanks."}
	p.send(last)
	p.bodies(16, m.Session, protocol.Taken{Command: last.ID}, claudeStarted, echo("Thanks."), protocol.TurnEnded{})
}

// The first init line shows that Claude Code has its session: the run owns
// it from then on.
func TestClaudeOwnAtFirstInit(t *testing.T) {
	s, _, _ := connected(t, Config{})
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Hello."}
	_, r := testRun(t, s, m)
	c := &claudeHarness{calls: map[string]*askCall{}}
	_, err := c.command(t.TempDir(), sessionItems{}, "h", nil)
	require.NoError(t, err)
	c.begin(r, m, nil)
	assert.False(t, rowOf(t, s, m.Session).own, "the run owns a session before the init")
	require.True(t, c.line(r, []byte(`{"type":"system","subtype":"init","model":"fake","plugins":[],"mcp_servers":[]}`)))
	row := rowOf(t, s, m.Session)
	assert.True(t, row.own, "the run owns its session after the init")
	assert.Equal(t, "h", row.hid)
}

// A resume that Claude Code refuses ends the session as failed, with the last
// line of its stderr.
func TestClaudeResumeRefusedFails(t *testing.T) {
	s, _, p := connected(t, Config{}, fakeHarness(t, "claude", "lost"))
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Hello."}
	runResumed(t, s, &claudeHarness{calls: map[string]*askCall{}}, addRun(t, s, run{start: m, hid: "gone", own: true}, cutFact))
	p.bodies(1, m.Session, failed("claude ended with code 1: No conversation found with session ID: gone"))
}

// A reply to a question that Claude Code took back changes nothing, as in a
// live session: the Servo takes it, the adapter writes nothing, and the run
// waits for the person after the turn.
func TestReplyToAWithdrawnQuestionChangesNothing(t *testing.T) {
	s, _, p := connected(t, Config{})
	m := claudeStart()
	ses, r := testRun(t, s, m)
	c := &claudeHarness{calls: map[string]*askCall{}}
	c.begin(r, m, nil)
	<-r.in // The prompt.
	require.True(t, c.line(r, []byte(askRequest)))
	asked := stateOf(s, ses).asked
	require.Len(t, asked, 2)
	require.True(t, c.line(r, []byte(`{"type":"control_cancel_request","request_id":"r1"}`)))
	reply := protocol.Reply{ID: uuid.NewV7(), Session: m.Session, Question: asked[0].question.ID, Options: []int64{0}}
	s.forward(t.Context(), reply)
	c.inbox(r, s.take(ses))
	assert.Empty(t, r.in, "the lines for Claude Code after the reply")
	require.True(t, c.line(r, []byte(`{"type":"result","subtype":"success"}`)))
	p.bodies(1, m.Session, asked[0].question, asked[1].question, protocol.Taken{Command: reply.ID}, protocol.TurnEnded{})
	assert.True(t, s.waitsForPerson(ses), "the run waits for the person after the turn")
}

// When the Servo stops, the process of each session ends.
func TestServoStopEndsClaude(t *testing.T) {
	f := listen(t)
	s, stop := startServo(t, Config{Core: f.sock}, fakeHarness(t, "claude", "chat"))
	p, _ := f.accept()
	p.welcome(s, 0)
	m := p.startHarness("claude", "Hello.", nil)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, claudeStarted, protocol.AgentText{Text: "echo: Hello."}, protocol.TurnEnded{})
	info := fakeInfoOf(t, s, m.Session)
	stop()
	gone(t, info.Pid)
}
