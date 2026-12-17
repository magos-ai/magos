package servo

import (
	"path/filepath"
	"testing"
	"time"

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
