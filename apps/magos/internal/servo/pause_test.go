package servo

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// The texts of a resume after a pause, word for word.
const (
	pausedTurnWords = "The person paused this session, and your last turn was cut. Files can have changed since then. Before you " +
		"do a step again, check what you already did, such as a commit, a push, a pull request or a comment. Then go on with the task."
	sentWhilePausedWords = "The person sent these messages. Some of them can be in your history already:"
)

// startedOf gives the started of the fake of each harness.
var startedOf = map[string]protocol.Started{"claude": claudeStarted, "codex": codexStarted}

// pausable is a Servo with one run whose harness has a session, and with the
// fake core.
type pausable struct {
	restarted
	dir string
	sid uuid.UUID
	f   *fakeCore
}

// pausedRun is a Servo that starts on a paused run of harness with its facts.
// The harness is the fake chat.
func pausedRun(t *testing.T, harness string, facts ...fact) *pausable {
	t.Helper()
	return startOn(t, "chat", run{start: protocol.Start{Harness: harness}, paused: true}, facts...)
}

// liveRun is a Servo that starts on a run of harness with its facts, and
// resumes it with the fake in mode.
func liveRun(t *testing.T, harness, mode string, facts ...fact) *pausable {
	t.Helper()
	return startOn(t, mode, run{start: protocol.Start{Harness: harness}}, facts...)
}

// startOn saves the run r, with new ids and a session of its harness, and
// starts a Servo on it whose harness is the fake in mode.
func startOn(t *testing.T, mode string, r run, facts ...fact) *pausable {
	t.Helper()
	harness := r.start.Harness
	r.start = claudeStart()
	r.start.Harness, r.hid, r.own = harness, "t", true
	x := &pausable{dir: t.TempDir(), sid: r.start.Session, f: listen(t)}
	require.NoError(t, os.MkdirAll(sessionFolder(x.dir, x.sid), 0o700))
	putRun(t, x.dir, r, facts...)
	x.restarted = restart(t, x.dir, x.f, fakeHarness(t, harness, mode), quickStop)
	return x
}

// quickStop lets a harness that ignores the end of its stdin get its SIGTERM
// at once.
func quickStop(s *servo) { s.stopWait = time.Millisecond }

// pause sends a pause, whose taken is the event seq.
func (x *pausable) pause(seq int64) {
	x.p.t.Helper()
	m := protocol.Pause{ID: uuid.NewV7(), Session: x.sid}
	x.p.send(m)
	x.p.bodies(seq, x.sid, protocol.Taken{Command: m.ID})
}

// goOn sends a continue, whose taken is the event seq.
func (x *pausable) goOn(seq int64) {
	x.p.t.Helper()
	m := protocol.Continue{ID: uuid.NewV7(), Session: x.sid}
	x.p.send(m)
	x.p.bodies(seq, x.sid, protocol.Taken{Command: m.ID})
}

// starts removes fake.json, and gives the wait for the one of the next harness.
func (x *pausable) starts(t *testing.T) func() fakeInfo {
	t.Helper()
	return newHarness(t, x.dir, x.sid)
}

// noHarness checks that no harness started in the folder of the run, once the
// welcome, which can start one, is done and the last runner of the run ended.
func (x *pausable) noHarness(t *testing.T) {
	t.Helper()
	require.Eventually(t, func() bool {
		x.s.mu.Lock()
		defer x.s.mu.Unlock()
		select {
		case <-x.s.sessions[x.sid].done:
			return x.s.conn != nil
		default:
			return false
		}
	}, waitLimit, time.Millisecond, "the end of the last runner")
	assert.NoFileExists(t, filepath.Join(sessionFolder(x.dir, x.sid), "fake.json"), "a harness ran")
}

func eachHarness(t *testing.T, f func(t *testing.T, harness string)) {
	t.Helper()
	for _, harness := range []string{"claude", "codex"} {
		t.Run(harness, func(t *testing.T) { f(t, harness) })
	}
}

// A pause ends the harness, and the run stays: also a new start of the Servo
// lists it as live and starts nothing.
func TestServo_pause_endsTheHarness(t *testing.T) {
	eachHarness(t, func(t *testing.T, harness string) {
		x := liveRun(t, harness, "deaf", cutFact)
		pid := fakeInfoOf(t, x.s, x.sid).Pid
		x.pause(1)
		ended(t, pid)
		assert.True(t, rowOf(t, x.s, x.sid).paused, "the row of the run")
		x.starts(t)
		x.stop()
		x.restarted = restart(t, x.dir, x.f, fakeHarness(t, harness, "chat"))
		assert.Equal(t, []uuid.UUID{x.sid}, x.hello.Live, "the live sessions of the hello")
		assert.EqualValues(t, 1, *x.hello.Last, "no event but the taken")
		x.noHarness(t)
	})
}

func TestServo_goOn_afterACutTurn(t *testing.T) {
	eachHarness(t, func(t *testing.T, harness string) {
		x := liveRun(t, harness, "deaf", cutFact)
		fakeInfoOf(t, x.s, x.sid)
		x.pause(1)
		t.Setenv("MAGOS_FAKE_"+strings.ToUpper(harness), "chat")
		x.goOn(2)
		x.p.bodies(3, x.sid, startedOf[harness], protocol.AgentText{Text: "echo: " + pausedTurnWords}, protocol.TurnEnded{})
		assert.Equal(t, "t", rowOf(t, x.s, x.sid).hid, "the session of the harness")
	})
}

// A run that waited for the person waits again, with no message.
func TestServo_goOn_afterATurn(t *testing.T) {
	x := pausedRun(t, "claude", idleFact)
	harness := x.starts(t)
	x.goOn(1)
	harness()
	send := protocol.Send{ID: uuid.NewV7(), Session: x.sid, Text: "Go on."}
	x.p.send(send)
	x.p.bodies(2, x.sid, protocol.Taken{Command: send.ID}, claudeStarted, protocol.AgentText{Text: "echo: Go on."}, protocol.TurnEnded{})
}

func TestServo_goOn_withAnOpenQuestion(t *testing.T) {
	open := entryOf("toolu_1", "Color?", "red", "blue")
	x := pausedRun(t, "claude", waiting(open))
	harness := x.starts(t)
	x.goOn(1)
	harness()
	reply := protocol.Reply{ID: uuid.NewV7(), Session: x.sid, Question: open.Question.ID, Options: []int64{1}}
	x.p.send(reply)
	x.p.bodies(2, x.sid, protocol.Taken{Command: reply.ID}, claudeStarted, protocol.AgentText{Text: "echo: Color?: blue"},
		protocol.TurnEnded{})
}

// An answer wakes no paused run: the harness gets it when the run goes on.
func TestServo_forward_replyToAPausedRun(t *testing.T) {
	open := entryOf("toolu_1", "Color?", "red", "blue")
	x := pausedRun(t, "claude", waiting(open))
	reply := protocol.Reply{ID: uuid.NewV7(), Session: x.sid, Question: open.Question.ID, Options: []int64{1}}
	x.p.send(reply)
	x.p.bodies(1, x.sid, protocol.Taken{Command: reply.ID})
	x.noHarness(t)
	x.goOn(2)
	x.p.bodies(3, x.sid, claudeStarted, protocol.AgentText{Text: "echo: " + sentWhilePausedWords + "\n\nColor?: blue"}, protocol.TurnEnded{})
}

func TestServo_forward_sendWakesAPausedRun(t *testing.T) {
	for _, tc := range []struct {
		name string
		fact fact
		want string
	}{
		{"it waited", idleFact, sentWhilePausedWords + "\n\nGo on."},
		{"a cut turn", cutFact, pausedTurnWords + "\n\n" + sentWhilePausedWords + "\n\nGo on."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eachHarness(t, func(t *testing.T, harness string) {
				x := pausedRun(t, harness, tc.fact)
				send := protocol.Send{ID: uuid.NewV7(), Session: x.sid, Text: "Go on."}
				x.p.send(send)
				x.p.bodies(1, x.sid, protocol.Taken{Command: send.ID}, startedOf[harness],
					protocol.AgentText{Text: "echo: " + tc.want}, protocol.TurnEnded{})
				assert.False(t, rowOf(t, x.s, x.sid).paused, "the row of the run")
			})
		})
	}
}

// A step that is paused before its harness starts, as during the clone, gets
// its prompt when it goes on.
func TestServo_pause_duringTheClone(t *testing.T) {
	repo := gitRepo(t)
	repo.commit(map[string]string{"README.md": "# shop\n"})
	s, _, p := connected(t, Config{}, fakeHarness(t, "claude", "chat"), func(s *servo) { s.gitProtocols = "https:file" })
	m := stepIn(uuid.NewV7(), repo.url)
	unlock, err := s.lockKey(t.Context(), "task:"+m.Task.String())
	require.NoError(t, err)
	p.send(m)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID})
	pause := protocol.Pause{ID: uuid.NewV7(), Session: m.Session}
	p.send(pause)
	p.bodies(2, m.Session, protocol.Taken{Command: pause.ID})
	goOn := protocol.Continue{ID: uuid.NewV7(), Session: m.Session}
	p.send(goOn)
	unlock()
	p.bodies(3, m.Session, protocol.Taken{Command: goOn.ID}, claudeStarted, protocol.AgentText{Text: "echo: Go."}, protocol.TurnEnded{})
	assert.FileExists(t, filepath.Join(s.taskPath(*m.Task), "README.md"))
}

// The fake numb ends 200 ms after its SIGTERM, the termWait of startServo. A run
// never has two harnesses: the next one waits for the end of the last
// one, and a pause that comes in the wait wins.
func TestServo_goOn_waitsForTheLastHarness(t *testing.T) {
	x := liveRun(t, "claude", "numb", cutFact)
	first := fakeInfoOf(t, x.s, x.sid).Pid
	next := x.starts(t)
	x.pause(1)
	x.goOn(2)
	second := next().Pid
	require.ErrorIs(t, syscall.Kill(first, 0), syscall.ESRCH, "the first harness while the second one runs")
	x.starts(t)
	x.pause(3)
	x.goOn(4)
	x.pause(5)
	ended(t, second)
	x.noHarness(t)
	assert.True(t, rowOf(t, x.s, x.sid).paused, "the row of the run")
}

// The person can pause as often as they like: only the restarts of the Servo
// count as a crash loop.
func TestServo_goOn_countsNoQuickResume(t *testing.T) {
	x := liveRun(t, "claude", "deaf", cutFact)
	fakeInfoOf(t, x.s, x.sid)
	seq := int64(1)
	for range maxQuickResumes + 1 {
		harness := x.starts(t)
		x.pause(seq)
		x.goOn(seq + 1)
		harness()
		seq += 2
	}
	assert.Equal(t, 1, rowOf(t, x.s, x.sid).quick, "the restart alone")
}

// The welcome names the runs that the person paused while the Servo was away:
// none of them starts a harness.
func TestServo_welcome_pausesBeforeTheResume(t *testing.T) {
	dir, f := t.TempDir(), listen(t)
	r := savedRun(t, dir, claudeStart(), idleFact)
	x := &pausable{dir: dir, sid: r.start.Session, f: f}
	x.s, x.stop = startServo(t, Config{Dir: dir, Core: f.sock}, fakeHarness(t, "claude", "chat"))
	x.p, _ = f.accept()
	x.p.send(protocol.Welcome{Version: protocol.Version, Core: f.core, PausedSessions: &[]uuid.UUID{x.sid, uuid.NewV7()}})
	x.noHarness(t)
	assert.True(t, rowOf(t, x.s, x.sid).paused, "the row of the run")
	harness := x.starts(t)
	x.goOn(1)
	harness()
}

// A Servo that was away gets a pause of a run whose harness runs, as the link
// broke and not the Servo.
func TestServo_welcome_pausesARunningHarness(t *testing.T) {
	x := liveRun(t, "claude", "deaf", cutFact)
	pid := fakeInfoOf(t, x.s, x.sid).Pid
	x.p.conn.Close()
	x.p, _ = x.f.accept()
	x.p.send(protocol.Welcome{Version: protocol.Version, Core: x.f.core, PausedSessions: &[]uuid.UUID{x.sid}})
	ended(t, pid)
	assert.True(t, rowOf(t, x.s, x.sid).paused, "the row of the run")
}

// A restart during the second step of a task resumes it in the folder of the
// task, with the files of the first step that no commit holds.
func TestServo_resume_inTheFolderOfTheTask(t *testing.T) {
	repo := gitRepo(t)
	repo.commit(map[string]string{"README.md": "# shop\n"})
	dir, f := t.TempDir(), listen(t)
	allow := func(s *servo) { s.gitProtocols = "https:file" }
	got := restart(t, dir, f, fakeHarness(t, "claude", "chat"), allow)
	first := stepIn(uuid.NewV7(), repo.url)
	step := func(seq int64, m protocol.Start) {
		got.p.send(m)
		got.p.bodies(seq, m.Session, protocol.Taken{Command: m.ID}, claudeStarted, protocol.AgentText{Text: "echo: Go."}, protocol.TurnEnded{})
	}
	step(1, first)
	folder := sessionFolder(dir, *first.Task)
	write(t, filepath.Join(folder, "new.txt"), "a")
	got.p.stopSession(5, first.Session)
	got.p.bodies(6, first.Session, protocol.Ended{Outcome: protocol.EndingDone})
	second := stepIn(*first.Task, repo.url)
	step(7, second)
	got.stop()
	harness := newHarness(t, dir, *first.Task)
	restart(t, dir, f, fakeHarness(t, "claude", "chat"), allow)
	args := harness().Args
	assert.Equal(t, []string{"--resume", second.Session.String()}, args[len(args)-2:])
	assert.FileExists(t, filepath.Join(folder, "new.txt"))
}

func TestServo_forward_stopOfAPausedRun(t *testing.T) {
	for _, tc := range []struct {
		name string
		fact fact
		want protocol.Ended
	}{
		{"it waited", idleFact, protocol.Ended{Outcome: protocol.EndingDone}},
		{"a cut turn", cutFact, protocol.Ended{Outcome: protocol.EndingCancelled, Text: "stopped"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := pausedRun(t, "claude", tc.fact)
			x.p.stopSession(1, x.sid)
			x.p.bodies(2, x.sid, tc.want)
			x.noHarness(t)
		})
	}
	t.Run("while its harness ends", func(t *testing.T) {
		x := liveRun(t, "claude", "numb", cutFact)
		pid := fakeInfoOf(t, x.s, x.sid).Pid
		x.pause(1)
		x.goOn(2)
		x.p.stopSession(3, x.sid)
		x.p.bodies(4, x.sid, protocol.Ended{Outcome: protocol.EndingCancelled, Text: "stopped"})
		ended(t, pid)
	})
}

// A stop is final: no pause that comes after it keeps the run.
func TestServo_pause_afterAStop(t *testing.T) {
	cancelled := protocol.Ended{Outcome: protocol.EndingCancelled, Text: "stopped"}
	t.Run("while its harness ends", func(t *testing.T) {
		x := liveRun(t, "claude", "numb", cutFact)
		fakeInfoOf(t, x.s, x.sid)
		x.p.conn.Close()
		x.p, _ = x.f.accept()
		x.p.send(protocol.Welcome{Version: protocol.Version, Core: x.f.core, PausedSessions: &[]uuid.UUID{x.sid}})
		x.p.stopSession(1, x.sid)
		x.pause(2)
		x.p.bodies(3, x.sid, cancelled)
	})
	t.Run("after a restart", func(t *testing.T) {
		dir, f := t.TempDir(), listen(t)
		r := savedRun(t, dir, claudeStart(), cutFact, fact{Kind: kindStop})
		_, _ = startServo(t, Config{Dir: dir, Core: f.sock}, fakeHarness(t, "claude", "chat"))
		p, _ := f.accept()
		p.send(protocol.Welcome{Version: protocol.Version, Core: f.core, PausedSessions: &[]uuid.UUID{r.start.Session}})
		p.bodies(1, r.start.Session, cancelled)
	})
}
