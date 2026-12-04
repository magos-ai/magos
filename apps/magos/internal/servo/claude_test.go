package servo

import (
	json "encoding/json/v2"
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

// slowCall is the call of Bash that the fake claude makes for "slow".
var slowCall = protocol.ToolCall{CallID: "slow", Name: "Bash", Arg: "sleep 30", Input: `{"command":"sleep 30"}`}

// startClaude sends the start of a new session of the harness claude.
func (p *peer) startClaude(prompt string, repository *string) protocol.Start {
	p.t.Helper()
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: prompt, Repository: repository}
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
	path := filepath.Join(s.cfg.Dir, "sessions", sid.String(), "fake.json")
	require.Eventually(t, func() bool { _, err := os.Stat(path); return err == nil }, waitLimit, 10*time.Millisecond, "fake.json")
	var info fakeInfo
	require.NoError(t, json.Unmarshal(fakeFile(t, s, sid, "fake.json"), &info))
	return info
}

// gone checks that the process pid has ended and was waited for.
func gone(t *testing.T, pid int) {
	t.Helper()
	require.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH, "the process %d", pid)
}

// stdinLines gives the lines that the fake claude of the session sid read.
func stdinLines(t *testing.T, s *servo, sid uuid.UUID) []string {
	t.Helper()
	return strings.Split(strings.TrimSuffix(string(fakeFile(t, s, sid, "stdin.txt")), "\n"), "\n")
}

// The session runs in its own folder, with the flags of isolation, the id of
// the session, and none of the variables of a Claude Code session.
func TestClaudeStartsIsolated(t *testing.T) {
	t.Setenv("CLAUDECODE", "1")
	s, _, p := connected(t, Config{}, fakeClaude(t, "chat"))
	m := p.startClaude("Hello.", nil)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, claudeStarted, protocol.AgentText{Text: "echo: Hello."}, protocol.TurnEnded{})
	info := fakeInfoOf(t, s, m.Session)
	assert.Equal(t, append(slices.Clone(claudeArgs), "--session-id", m.Session.String()), info.Args)
	want, err := filepath.EvalSymlinks(filepath.Join(s.cfg.Dir, "sessions", m.Session.String()))
	require.NoError(t, err)
	got, err := filepath.EvalSymlinks(info.Dir)
	require.NoError(t, err)
	assert.Equal(t, want, got, "the folder of the process")
	assert.Equal(t, m.Session.String(), info.Session, "MAGOS_SESSION")
	assert.False(t, info.ClaudeCode, "CLAUDECODE is set")
	p.stopSession(5, m.Session)
	p.bodies(6, m.Session, protocol.Ended{Outcome: protocol.EndingDone})
	gone(t, info.Pid)
}

// A send during a turn goes to Claude Code at once.
func TestClaudeTakesASendAtAnyTime(t *testing.T) {
	s, _, p := connected(t, Config{}, fakeClaude(t, "chat"))
	m := p.startClaude("slow", nil)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, claudeStarted, slowCall)
	send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Hello."}
	p.send(send)
	p.bodies(4, m.Session, protocol.Taken{Command: send.ID}, claudeStarted, protocol.AgentText{Text: "echo: Hello."}, protocol.TurnEnded{})
	p.stopSession(8, m.Session)
	p.bodies(9, m.Session, protocol.Ended{Outcome: protocol.EndingDone})
	gone(t, fakeInfoOf(t, s, m.Session).Pid)
}

// A stop while the session waits for the person ends it as done, and the
// end of stdin ends the process.
func TestClaudeStopAfterATurnIsDone(t *testing.T) {
	s, _, p := connected(t, Config{}, fakeClaude(t, "chat"))
	m := p.startClaude("Hello.", nil)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, claudeStarted, protocol.AgentText{Text: "echo: Hello."}, protocol.TurnEnded{})
	p.stopSession(5, m.Session)
	p.bodies(6, m.Session, protocol.Ended{Outcome: protocol.EndingDone})
	lines := stdinLines(t, s, m.Session)
	assert.Equal(t, "EOF", lines[len(lines)-1], "the last line that the process read")
	gone(t, fakeInfoOf(t, s, m.Session).Pid)
}

// A stop during a turn interrupts it, closes stdin, and ends the session as
// cancelled.
func TestClaudeStopDuringATurnCancels(t *testing.T) {
	s, _, p := connected(t, Config{}, fakeClaude(t, "chat"))
	m := p.startClaude("slow", nil)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, claudeStarted, slowCall)
	p.stopSession(4, m.Session)
	p.bodies(5, m.Session, protocol.Ended{Outcome: protocol.EndingCancelled, Text: "stopped"})
	lines := stdinLines(t, s, m.Session)
	require.GreaterOrEqual(t, len(lines), 2)
	var interrupt struct {
		Type    string `json:"type"`
		Request struct {
			Subtype string `json:"subtype"`
		} `json:"request"`
	}
	require.NoError(t, json.Unmarshal([]byte(lines[len(lines)-2]), &interrupt))
	assert.Equal(t, "control_request", interrupt.Type)
	assert.Equal(t, "interrupt", interrupt.Request.Subtype)
	assert.Equal(t, "EOF", lines[len(lines)-1], "the end of stdin reached the process")
	gone(t, fakeInfoOf(t, s, m.Session).Pid)
}

// A long send while Claude Code writes much output holds neither side: the
// session takes both, and a stop ends it.
func TestClaudeLongSendDuringOutput(t *testing.T) {
	_, _, p := connected(t, Config{}, fakeClaude(t, "chat"))
	m := p.startClaude("flood", nil)
	p.send(protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: strings.Repeat("y", 1<<20)})
	d := &driver{t: t, p: p, sid: m.Session, next: 1}
	d.until("turnEnded")
	d.until("turnEnded")
	d.stop()
	assert.Equal(t, protocol.Ended{Outcome: protocol.EndingDone}, d.kept[len(d.kept)-1])
}

// A process that does not end at the end of stdin is killed after the wait.
func TestClaudeKilledAfterTheWait(t *testing.T) {
	s, _, p := connected(t, Config{}, fakeClaude(t, "deaf"), func(s *servo) { s.stopWait = 300 * time.Millisecond })
	m := p.startClaude("Hello.", nil)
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
	_, _, p := connected(t, Config{}, fakeClaude(t, "exit3"))
	m := p.startClaude("Hello.", nil)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID},
		protocol.Ended{Outcome: protocol.EndingFailed, Text: "claude ended with code 3: boom"})
	send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Hello."}
	p.send(send)
	p.bodies(3, m.Session, protocol.Taken{Command: send.ID})
	assert.Equal(t, 1, logs.count("[INFO] send "+send.ID.String()+" changes nothing"), "lines in the log")
}

func TestClaudeNotFound(t *testing.T) {
	_, _, p := connected(t, Config{}, loginOn(t, t.TempDir()))
	m := p.startClaude("Hello.", nil)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID},
		protocol.Ended{Outcome: protocol.EndingFailed, Text: "claude is not on the PATH of the login shell"})
}

func TestClaudeNoCheckout(t *testing.T) {
	s, _, p := connected(t, Config{}, fakeClaude(t, "chat"))
	m := p.startClaude("Hello.", new("a/b"))
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, protocol.Ended{Outcome: protocol.EndingFailed,
		Text: "this Servo has no checkout of a/b: add the line `a/b /path/to/checkout` to `" + filepath.Join(s.cfg.Dir, "checkouts") + "`"})
}

// When the Servo stops, the process of each session ends.
func TestServoStopEndsClaude(t *testing.T) {
	f := listen(t)
	s, stop := startServo(t, Config{Core: f.sock}, fakeClaude(t, "chat"))
	p, _ := f.accept()
	p.welcome(s, 0)
	m := p.startClaude("Hello.", nil)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, claudeStarted, protocol.AgentText{Text: "echo: Hello."}, protocol.TurnEnded{})
	info := fakeInfoOf(t, s, m.Session)
	stop()
	gone(t, info.Pid)
}
