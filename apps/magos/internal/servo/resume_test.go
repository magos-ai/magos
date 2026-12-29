package servo

import (
	"context"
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

// The texts of a resume, word for word: the two of its first message, and the
// end of a crash loop.
const (
	cutTurnWords = "Magos restarted this session, and your last turn was cut. Before you do a step again, check what you " +
		"already did, such as a commit, a push, a pull request or a comment. Then go on with the task."
	sentWords     = "Before the restart these messages came for you. Some of them can be in your history already:"
	crashEndWords = "Magos restarted this session 3 times within a minute each, and stopped it"
)

// runResumed records a resume fact of the session ses in s, and runs its
// harness h from the state of its run, as a resume does. The session ends
// with the test, as at a stop of the Servo.
func runResumed(t *testing.T, s *servo, h harness, ses *session) {
	t.Helper()
	ctx, stop := context.WithCancelCause(t.Context())
	s.mu.Lock()
	ses.stop = stop
	ok := s.record(ses, fact{Kind: kindResume})
	re := ses.run.state.resumption(afterRestart)
	s.mu.Unlock()
	require.True(t, ok, "the resume fact goes to servo.db")
	s.running.Go(func() {
		defer stop(nil)
		s.runProcess(ctx, ses, h, re)
	})
}

// testRun makes the session of the start m in s, as a start does, and gives
// it with a harnessRun whose lines for stdin wait in its channel.
func testRun(t *testing.T, s *servo, m protocol.Start) (*session, *harnessRun) {
	t.Helper()
	ses := addRun(t, s, newRun(m), fact{Kind: kindText, ID: m.ID, Text: m.Prompt})
	return ses, &harnessRun{s: s, sid: m.Session, in: make(chan []byte, 16)}
}

// addRun makes the session of r in s, and records the facts of its run: its
// row and the facts go to servo.db.
func addRun(t *testing.T, s *servo, r run, facts ...fact) *session {
	t.Helper()
	ses := newSession(r)
	ses.dirty = true
	s.mu.Lock()
	s.sessions[r.start.Session] = ses
	ok := s.record(ses, facts...)
	s.mu.Unlock()
	require.True(t, ok, "the facts of the run go to servo.db")
	return ses
}

// stateOf gives a copy of the state of the run of ses.
func stateOf(s *servo, ses *session) *factState {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := ses.run.state
	st.waits, st.texts, st.asked = slices.Clone(st.waits), slices.Clone(st.texts), slices.Clone(st.asked)
	return &st
}

// rowOf gives the run of the session sid as servo.db holds it.
func rowOf(t *testing.T, s *servo, sid uuid.UUID) run {
	t.Helper()
	s.mu.Lock()
	sv, err := s.store.load()
	s.mu.Unlock()
	require.NoError(t, err)
	i := slices.IndexFunc(sv.runs, func(r run) bool { return r.start.Session == sid })
	require.GreaterOrEqual(t, i, 0, "servo.db holds no run of the session %v", sid)
	return sv.runs[i]
}

// factsOf gives the count of the facts of the session sid in servo.db.
func factsOf(t *testing.T, s *servo, sid uuid.UUID) int {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int
	require.NoError(t, s.store.db.QueryRow(`SELECT count(*) FROM facts WHERE session = ?`, sid.String()).Scan(&n))
	return n
}

// entryOf gives the fact of a question text of the call callID, with an
// option for each label, as the Servo emitted it.
func entryOf(callID, text string, labels ...string) fact {
	q := askedQuestion{Header: "Pick", Text: text}
	for _, l := range labels {
		q.Options = append(q.Options, askedOption{Label: l})
	}
	_, evs := newQuestionCall(callID, []askedQuestion{q})
	return fact{Kind: kindQuestion, Question: &evs[0]}
}

// replied gives the fact of the reply of the options to the question of q.
func replied(q fact, options ...int64) fact {
	return fact{Kind: kindReply, Reply: &protocol.Reply{ID: uuid.NewV7(), Question: q.Question.ID, Options: options}}
}

// waiting gives q as a question that the turn that runs waits for.
func waiting(q fact) fact {
	q.InTurn = true
	return q
}

// claudeStart gives a new start of Claude Code with the prompt "Hello.".
func claudeStart() protocol.Start {
	return protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Hello."}
}

// The facts of a run in a state: a turn that runs, and a run that waits for
// the person.
var (
	cutFact  = fact{Kind: kindActive}
	idleFact = fact{Kind: kindTurnEnded}
)

// A text leaves the state at the first turnEnded after the Claude adapter
// wrote it: a send during a turn at the end of that turn, and the answer of
// a call at the end of the turn after its control_response. A send that
// comes after a turnEnded, before its write, stays.
func TestTextLeavesAtTheEndOfTheTurnThatGotIt(t *testing.T) {
	s, _, _ := connected(t, Config{})
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Hello."}
	ses, r := testRun(t, s, m)
	c := &claudeHarness{calls: map[string]*askCall{}}
	_, err := c.command(t.TempDir(), sessionItems{}, m.Session.String(), nil)
	require.NoError(t, err)
	const (
		initText   = `{"type":"system","subtype":"init","model":"fake","plugins":[],"mcp_servers":[]}`
		resultText = `{"type":"result","subtype":"success"}`
	)
	feed := func(lines ...string) {
		t.Helper()
		for _, l := range lines {
			require.True(t, c.line(r, []byte(l)))
		}
	}
	sendText := func(text string) protocol.Send {
		t.Helper()
		send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: text}
		s.forward(t.Context(), send)
		return send
	}

	// The facts of the run: the prompt is fact 1, and its wrote fact 2.
	c.begin(r, m, nil)
	assert.True(t, stateOf(s, ses).texts[0].wrote, "the prompt went")
	feed(initText)
	first := sendText("First.")
	c.inbox(r, s.take(ses))
	assert.Equal(t, []textItem{{seq: 1, id: m.ID, text: "Hello.", wrote: true}, {seq: 3, id: first.ID, text: "First.", wrote: true}},
		rowOf(t, s, m.Session).state.texts, "servo.db holds the texts that went")
	feed(resultText)
	assert.Empty(t, stateOf(s, ses).texts, "the turn read the prompt and the send during it")

	second := sendText("Second.")
	feed(resultText)
	assert.Equal(t, []textItem{{seq: 6, id: second.ID, text: "Second."}}, stateOf(s, ses).texts, "a send before its write stays")
	c.inbox(r, s.take(ses))
	feed(initText, resultText)
	assert.Empty(t, stateOf(s, ses).texts, "the send left at the end of its turn")

	feed(askRequest)
	asked := stateOf(s, ses).asked
	require.Len(t, asked, 2)
	for _, q := range asked {
		s.forward(t.Context(), protocol.Reply{ID: uuid.NewV7(), Session: m.Session, Question: q.question.ID, Options: []int64{0}})
	}
	c.inbox(r, s.take(ses))
	for _, q := range stateOf(s, ses).asked {
		assert.True(t, q.wrote, "the answer of %s went", q.question.Text)
	}
	feed(resultText)
	assert.Empty(t, stateOf(s, ses).asked, "the answer left at the end of the turn after it")
}

// A question drops the texts and the answers that went to the harness before
// it, as the turn that asked read them: a resume gives its call and no text.
// A send after the question stays, and goes at the resume after the line.
func TestQuestionDropsWhatWentBeforeIt(t *testing.T) {
	s, _, _ := connected(t, Config{})
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Hello."}
	ses, r := testRun(t, s, m)
	c := &claudeHarness{calls: map[string]*askCall{}}
	_, err := c.command(t.TempDir(), sessionItems{}, m.Session.String(), nil)
	require.NoError(t, err)
	c.begin(r, m, nil)
	require.True(t, c.line(r, []byte(askRequest)))
	st := stateOf(s, ses)
	assert.Empty(t, st.texts, "the turn that asked read the prompt")
	re := st.resumption(afterRestart)
	assert.Empty(t, re.text, "the first message of a resume")
	assert.Len(t, re.calls, 1, "the open calls of a resume")

	send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Also the docs."}
	s.forward(t.Context(), send)
	c.inbox(r, s.take(ses))
	re = stateOf(s, ses).resumption(afterRestart)
	assert.Equal(t, sentWords+"\n\nAlso the docs.\n\n"+stillOpenText, re.text, "the first message of a resume")
	assert.Equal(t, []uuid.UUID{send.ID}, re.ids, "the ids of the texts of a resume")
	assert.Len(t, re.calls, 1, "the open calls of a resume")

	// The answer of the call goes as its control_response, and the model asks
	// again in the same turn.
	for _, q := range stateOf(s, ses).asked {
		s.forward(t.Context(), protocol.Reply{ID: uuid.NewV7(), Session: m.Session, Question: q.question.ID, Options: []int64{0}})
	}
	c.inbox(r, s.take(ses))
	require.True(t, c.line(r, []byte(strings.NewReplacer(`"r1"`, `"r2"`, `"q1"`, `"q2"`).Replace(askRequest))))
	re = stateOf(s, ses).resumption(afterRestart)
	assert.Empty(t, re.text, "the first message of a resume after the second call")
	assert.Len(t, re.calls, 1, "the open calls of a resume after the second call")
}

// A Codex question ends its turn, so a send after it starts a turn once the
// adapter wrote it, and a restart cuts that turn: the resume gives the message
// of a cut turn, the send and the open call, and counts as a quick resume. A
// question of Claude Code waits inside its turn: the resume gives the send and
// the open call, and no message of a cut turn.
func TestTurnAfterAQuestionIsCut(t *testing.T) {
	for _, tc := range []struct {
		name    string
		harness string
		after   []protocol.EventBody // the events between the question and the send
		cut     bool
	}{
		{"a turn of Codex after its question", "codex", []protocol.EventBody{protocol.TurnEnded{}}, true},
		{"a turn of Claude Code that asks", "claude", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _, _ := connected(t, Config{})
			m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: tc.harness, Prompt: "Ask me."}
			ses, r := testRun(t, s, m)
			r.own("h")
			r.wrote(m.ID)
			open := entryOf("call-1", "Color?", "red", "blue")
			require.True(t, s.emit(m.Session, *open.Question))
			for _, b := range tc.after {
				require.True(t, s.emit(m.Session, b))
			}
			send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Also the docs."}
			s.forward(t.Context(), send)
			r.wrote(send.ID)

			re := prepared(t, s, ses)
			require.NotNil(t, re, "the resumption")
			text, quick := sentWords+"\n\nAlso the docs.\n\n"+stillOpenText, 0
			if tc.cut {
				text, quick = cutTurnWords+"\n\n"+text, 1
			}
			assert.Equal(t, text, re.text, "the first message of the resume")
			assert.Equal(t, []uuid.UUID{send.ID}, re.ids, "the ids of the texts of the resume")
			require.Len(t, re.calls, 1, "the open calls of the resume")
			assert.Equal(t, []uuid.UUID{open.Question.ID}, re.calls[0].ids, "the questions of the open call")
			assert.Equal(t, quick, rowOf(t, s, m.Session).quick, "the quick resumes")
		})
	}
}

// A resumed Claude Code waits for a user message, not inside its turn: a
// send after the resume, once written, or the text that the resume wrote,
// starts a turn that the next restart cuts, and a run that still waits on
// its question cuts no turn at a second restart. Codex never waits inside
// its turn: a restart after its question, with no turnEnded, cuts the turn,
// as the model can work on after the question.
func TestResumeEndsTheWaitOfAQuestion(t *testing.T) {
	// asked gives a session of harness whose turn read its prompt and asked
	// one question, with its harnessRun.
	asked := func(t *testing.T, harness string) (*servo, *session, *harnessRun) {
		t.Helper()
		s, _, _ := connected(t, Config{})
		m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: harness, Prompt: "Ask me."}
		ses, r := testRun(t, s, m)
		r.own("h")
		r.wrote(m.ID)
		require.True(t, s.emit(m.Session, *entryOf("call-1", "Color?", "red", "blue").Question))
		return s, ses, r
	}
	// resumed resumes ses as a restart does, and gives its first message and
	// the quick resumes in its row.
	resumed := func(t *testing.T, s *servo, ses *session) (string, int) {
		t.Helper()
		re := prepared(t, s, ses)
		require.NotNil(t, re, "the resumption")
		assert.Len(t, re.calls, 1, "the open calls of the resume")
		return re.text, rowOf(t, s, ses.run.start.Session).quick
	}
	send := func(t *testing.T, s *servo, ses *session, text string) uuid.UUID {
		t.Helper()
		m := protocol.Send{ID: uuid.NewV7(), Session: ses.run.start.Session, Text: text}
		s.forward(t.Context(), m)
		return m.ID
	}
	sent := sentWords + "\n\nAlso the docs.\n\n" + stillOpenText

	t.Run("a send after a resume of Claude Code starts a turn that a restart cuts", func(t *testing.T) {
		s, ses, r := asked(t, "claude")
		text, quick := resumed(t, s, ses)
		assert.Empty(t, text, "the first message of the first resume")
		assert.Zero(t, quick, "the quick resumes after the first resume")
		r.wrote(send(t, s, ses, "Also the docs."))
		text, quick = resumed(t, s, ses)
		assert.Equal(t, cutTurnWords+"\n\n"+sent, text, "the first message of the second resume")
		assert.Equal(t, 1, quick, "the quick resumes after the second resume")
	})
	t.Run("the text of a resume of Claude Code starts a turn that a restart cuts", func(t *testing.T) {
		s, ses, r := asked(t, "claude")
		send(t, s, ses, "Also the docs.")
		re := prepared(t, s, ses)
		assert.Equal(t, sent, re.text, "the first message of the first resume")
		// begin writes the message, as it does at a resume.
		r.wrote(re.ids...)
		text, quick := resumed(t, s, ses)
		assert.Equal(t, cutTurnWords+"\n\n"+sent, text, "the first message of the second resume")
		assert.Equal(t, 1, quick, "the quick resumes after the second resume")
	})
	t.Run("Claude Code that still waits on its question cuts no turn at a second restart", func(t *testing.T) {
		s, ses, _ := asked(t, "claude")
		for i := range 2 {
			text, quick := resumed(t, s, ses)
			assert.Empty(t, text, "the first message of resume %d", i+1)
			assert.Zero(t, quick, "the quick resumes after resume %d", i+1)
		}
	})
	t.Run("a Codex question with no turnEnded leaves a turn that a restart cuts", func(t *testing.T) {
		s, ses, _ := asked(t, "codex")
		text, quick := resumed(t, s, ses)
		assert.Equal(t, cutTurnWords+"\n\n"+stillOpenText, text, "the first message of the resume")
		assert.Equal(t, 1, quick, "the quick resumes")
	})
}

// prepared decides the resume of ses as the first welcome does, and gives
// its resumption.
func prepared(t *testing.T, s *servo, ses *session) *resumption {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	re, ok := s.prepareResume(ses, afterRestart)
	require.True(t, ok, "the resume goes on")
	return re
}

// A question that a resume found open waits no more: the turn of a later
// send that asks, gets its reply and works on is cut at the next restart.
func TestOldQuestionHidesNoCutTurn(t *testing.T) {
	s, _, _ := connected(t, Config{})
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Ask me."}
	ses, r := testRun(t, s, m)
	r.own("h")
	r.wrote(m.ID)
	require.True(t, s.emit(m.Session, *entryOf("call-1", "Color?", "red", "blue").Question))
	assert.Empty(t, prepared(t, s, ses).text, "the first resume, at which the question stays open")
	send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Do the docs."}
	s.forward(t.Context(), send)
	r.wrote(send.ID)
	later := *entryOf("call-2", "Size?", "s", "m").Question
	require.True(t, s.emit(m.Session, later))
	s.forward(t.Context(), protocol.Reply{ID: uuid.NewV7(), Session: m.Session, Question: later.ID, Options: []int64{0}})
	r.wrote(later.ID)
	require.True(t, s.emit(m.Session, protocol.ToolCall{CallID: "t1", Name: "Bash", Arg: "git push", Input: "{}"}))
	assert.Equal(t, cutTurnWords+"\n\n"+sentWords+"\n\nSize?: s\n\n"+stillOpenText, prepared(t, s, ses).text,
		"the first message of the second resume")
	assert.Equal(t, 1, rowOf(t, s, m.Session).quick, "the quick resumes")
}

// A resume that writes a message to a run that waited on its question leaves
// a running turn in servo.db, as the turn of the message runs.
func TestResumeMessageSavesABusyRow(t *testing.T) {
	s, _, _ := connected(t, Config{})
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Ask me."}
	ses, r := testRun(t, s, m)
	r.own("h")
	r.wrote(m.ID)
	require.True(t, s.emit(m.Session, *entryOf("call-1", "Color?", "red", "blue").Question))
	send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Also the docs."}
	s.forward(t.Context(), send)
	// Claude Code takes a send at once.
	r.wrote(send.ID)
	(&claudeHarness{calls: map[string]*askCall{}}).begin(r, m, prepared(t, s, ses))
	assert.Contains(t, string(<-r.in), "Also the docs.", "the message of the resume")
	assert.Equal(t, turnRunning, rowOf(t, s, m.Session).state.turn, "the turn in the row of the run while the turn of the message runs")
}

// The first message of a resume gives the texts and the answers in the
// order in which they came: an answer, and then a send that corrects it. No
// harness had either, so no turn was cut.
func TestResumeKeepsTheOrderOfTheTexts(t *testing.T) {
	s, _, _ := connected(t, Config{})
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Ask me."}
	ses, r := testRun(t, s, m)
	r.own("h")
	r.wrote(m.ID)
	q := *entryOf("call-1", "Color?", "red", "blue").Question
	require.True(t, s.emit(m.Session, q))
	s.forward(t.Context(), protocol.Reply{ID: uuid.NewV7(), Session: m.Session, Question: q.ID, Options: []int64{1}})
	s.forward(t.Context(), protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Use green, not blue."})
	assert.Equal(t, sentWords+"\n\nColor?: blue\n\nUse green, not blue.", stateOf(s, ses).resumption(afterRestart).text)
}

// The first welcome decides the resume of each run before the read loop
// forwards a message that the core held while the Servo was down: a send to
// an idle run starts a turn, and cuts none.
func TestSendAtTheFirstWelcomeCutsNoTurn(t *testing.T) {
	captureLog(t)
	dir := t.TempDir()
	r := savedRun(t, dir, claudeStart(), idleFact)
	s := newTestServo(t, Config{Dir: dir})
	s.termWait = 200 * time.Millisecond
	fakeHarness(t, "claude", "chat")(s)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(func() {
		cancel()
		s.running.Wait()
	})
	// The read loop calls welcome and forward one after the other.
	require.True(t, s.welcome(ctx, &conn{done: make(chan struct{})}, protocol.Welcome{Version: protocol.Version, Core: uuid.NewV7()}))
	s.forward(ctx, protocol.Send{ID: uuid.NewV7(), Session: r.start.Session, Text: "Go on."})
	var text string
	require.Eventually(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, ev := range s.queue {
			if b, ok := ev.Body.(protocol.AgentText); ok {
				text = b.Text
				return true
			}
		}
		return false
	}, waitLimit, time.Millisecond, "the harness says nothing")
	assert.Equal(t, "echo: Go on.", text, "the first text of the harness")
}

// restarted is a Servo that started on a data folder that a Servo used
// before, with its connection after the welcome and the hello before it.
type restarted struct {
	s     *servo
	stop  func()
	p     *peer
	hello protocol.Hello
}

// restart runs a Servo on the data folder dir and the fake core f, changed
// by sets, as a start after a restart. The welcome stores each event up to
// last of the hello, so the next event is last + 1.
func restart(t *testing.T, dir string, f *fakeCore, sets ...func(*servo)) restarted {
	t.Helper()
	s, stop := startServo(t, Config{Dir: dir, Core: f.sock}, sets...)
	p, h := f.accept()
	stored := int64(0)
	if h.Last != nil {
		stored = *h.Last
	}
	p.welcome(s, stored)
	return restarted{s: s, stop: stop, p: p, hello: h}
}

// savedRun writes a run of the start m whose harness has its own session,
// with its facts, into servo.db of dir, as a Servo that stopped leaves it,
// and makes the folder of its session.
func savedRun(t *testing.T, dir string, m protocol.Start, facts ...fact) run {
	t.Helper()
	r := run{start: m, hid: uuid.NewV7().String(), own: true}
	require.NoError(t, os.MkdirAll(sessionFolder(dir, m.Session), 0o700))
	putRun(t, dir, r, facts...)
	return r
}

// putRun writes the row of r and its facts into servo.db of dir, after the
// facts that servo.db holds.
func putRun(t *testing.T, dir string, r run, facts ...fact) {
	t.Helper()
	store := openTestStore(t, dir)
	rw := runWrite{sid: r.start.Session, row: &r, facts: storedFacts(loaded(t, store).factSeq+1, facts...)}
	require.NoError(t, store.saveRun(rw))
	require.NoError(t, store.Close())
}

// sessionFolder is the folder of the session sid with no repository, in
// the data folder dir.
func sessionFolder(dir string, sid uuid.UUID) string {
	return filepath.Join(dir, "sessions", sid.String())
}

// newHarness waits for fake.json of the harness that the next start of the
// session sid starts: it removes the one of the last harness first.
func newHarness(t *testing.T, dir string, sid uuid.UUID) func() fakeInfo {
	t.Helper()
	path := filepath.Join(sessionFolder(dir, sid), "fake.json")
	require.NoError(t, os.RemoveAll(path))
	return func() fakeInfo { return fakeInfoIn(t, sessionFolder(dir, sid)) }
}

// A run that is not idle resumes its session of Claude Code with --resume,
// and its first message tells that the turn was cut. The hello lists the
// run as live.
func TestCutTurnGetsTheMessage(t *testing.T) {
	dir := t.TempDir()
	r := savedRun(t, dir, claudeStart(), cutFact)
	harness := newHarness(t, dir, r.start.Session)
	got := restart(t, dir, listen(t), fakeHarness(t, "claude", "chat"))
	assert.Equal(t, []uuid.UUID{r.start.Session}, got.hello.Live, "the live sessions of the hello")
	got.p.bodies(1, r.start.Session, claudeStarted, protocol.AgentText{Text: "echo: " + cutTurnWords}, protocol.TurnEnded{})
	args := harness().Args
	assert.Equal(t, []string{"--resume", r.hid}, args[len(args)-2:])
}

// A run whose turn asks resumes with no message, and the reply to the
// question reaches Claude Code as a user message.
func TestOpenQuestionStaysOpen(t *testing.T) {
	dir := t.TempDir()
	open := entryOf("toolu_1", "Color?", "red", "blue")
	r := savedRun(t, dir, claudeStart(), waiting(open))
	harness := newHarness(t, dir, r.start.Session)
	got := restart(t, dir, listen(t), fakeHarness(t, "claude", "chat"))
	assert.Equal(t, []uuid.UUID{r.start.Session}, got.hello.Live, "the live sessions of the hello")
	// The reply goes once the harness runs, so the resume found the question open.
	harness()
	reply := protocol.Reply{ID: uuid.NewV7(), Session: r.start.Session, Question: open.Question.ID, Options: []int64{1}}
	got.p.send(reply)
	got.p.bodies(1, r.start.Session, protocol.Taken{Command: reply.ID}, claudeStarted,
		protocol.AgentText{Text: "echo: Color?: blue"}, protocol.TurnEnded{})
}

// A run whose stop the Servo took ends as a stop ends it, and starts no
// process: done when it waited for the person, else cancelled.
func TestTakenStopEndsWithNoResume(t *testing.T) {
	stop := fact{Kind: kindStop}
	for _, tc := range []struct {
		name  string
		facts []fact
		want  protocol.Ended
	}{
		{"an idle run ends as done", []fact{idleFact, stop}, protocol.Ended{Outcome: protocol.EndingDone}},
		{"a cut turn ends as cancelled", []fact{cutFact, stop}, protocol.Ended{Outcome: protocol.EndingCancelled, Text: "stopped"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			r := savedRun(t, dir, claudeStart(), tc.facts...)
			got := restart(t, dir, listen(t), fakeHarness(t, "claude", "chat"))
			got.p.bodies(1, r.start.Session, tc.want)
			got.stop()
			assert.NoFileExists(t, filepath.Join(sessionFolder(dir, r.start.Session), "fake.json"), "the run started a process")
			assert.Empty(t, loaded(t, openTestStore(t, dir)).runs, "the runs")
		})
	}
}

// A run of Claude Code with no session of its harness yet starts again with
// a new session id, which its row keeps, with its prompt and then the sends
// that it kept.
func TestRunWithNoSessionStartsAgain(t *testing.T) {
	dir := t.TempDir()
	m := claudeStart()
	putRun(t, dir, run{start: m, hid: m.Session.String()}, fact{Kind: kindText, ID: m.ID, Text: m.Prompt},
		fact{Kind: kindWrote, IDs: []uuid.UUID{m.ID}}, fact{Kind: kindText, ID: uuid.NewV7(), Text: "And the docs."})
	harness := newHarness(t, dir, m.Session)
	got := restart(t, dir, listen(t), fakeHarness(t, "claude", "chat"))
	got.p.bodies(1, m.Session, claudeStarted, protocol.AgentText{Text: "echo: Hello."}, protocol.TurnEnded{},
		claudeStarted, protocol.AgentText{Text: "echo: And the docs."}, protocol.TurnEnded{})
	args := harness().Args
	require.Equal(t, "--session-id", args[len(args)-2])
	hid := args[len(args)-1]
	assert.NotEqual(t, m.Session.String(), hid, "the session id of the new start")
	row := rowOf(t, got.s, m.Session)
	assert.Equal(t, hid, row.hid, "the session id in the row")
	assert.True(t, row.own, "the run owns its new session")
}

// The third quick resume of a cut turn ends the run as failed. An idle run
// adds nothing to the count, and lives through 4 restarts.
func TestCrashLoopEnds(t *testing.T) {
	t.Run("a cut turn", func(t *testing.T) {
		dir, f := t.TempDir(), listen(t)
		r := savedRun(t, dir, claudeStart(), cutFact)
		sid := r.start.Session
		short := func(s *servo) { s.stopWait = time.Millisecond }
		for quick := 1; quick < maxQuickResumes; quick++ {
			harness := newHarness(t, dir, sid)
			got := restart(t, dir, f, fakeHarness(t, "claude", "deaf"), short)
			harness()
			assert.Equal(t, quick, rowOf(t, got.s, sid).quick, "the quick resumes")
			got.stop()
		}
		got := restart(t, dir, f, fakeHarness(t, "claude", "deaf"), short)
		got.p.bodies(1, sid, failed(crashEndWords))
		got.stop()
		assert.Empty(t, loaded(t, openTestStore(t, dir)).runs, "the runs")
	})
	t.Run("an idle run", func(t *testing.T) {
		dir, f := t.TempDir(), listen(t)
		r := savedRun(t, dir, claudeStart(), idleFact)
		sid := r.start.Session
		var got restarted
		for i := range 4 {
			if i > 0 {
				got.stop()
			}
			harness := newHarness(t, dir, sid)
			got = restart(t, dir, f, fakeHarness(t, "claude", "chat"))
			assert.Equal(t, []uuid.UUID{sid}, got.hello.Live, "the live sessions of hello %d", i+1)
			harness()
		}
		send := protocol.Send{ID: uuid.NewV7(), Session: sid, Text: "Go on."}
		got.p.send(send)
		got.p.bodies(1, sid, protocol.Taken{Command: send.ID}, claudeStarted, protocol.AgentText{Text: "echo: Go on."}, protocol.TurnEnded{})
		assert.Zero(t, rowOf(t, got.s, sid).quick, "the quick resumes")
	})
}

// A cut turn that resumes after more than a quick resume's time starts the
// count again: its row holds 1, not the old count plus 1.
func TestSlowResumeResetsTheQuickCount(t *testing.T) {
	s, _, _ := connected(t, Config{})
	r := newRun(claudeStart())
	r.quick, r.resume = maxQuickResumes-1, time.Now().Add(-2*time.Minute).UnixMilli()
	ses := addRun(t, s, r, cutFact)
	s.mu.Lock()
	_, ok := s.prepareResume(ses, afterRestart)
	s.mu.Unlock()
	require.True(t, ok, "the run resumes, and does not end as a crash loop")
	assert.Equal(t, 1, rowOf(t, s, r.start.Session).quick, "the quick resumes")
}

// Another event of a harness after a turn ended makes the run active: a
// restart cuts that turn.
func TestEventAfterTheEndOfATurnMakesTheRunActive(t *testing.T) {
	s, _, _ := connected(t, Config{})
	r := newRun(claudeStart())
	r.own = true
	ses := addRun(t, s, r, idleFact)
	require.True(t, s.emit(r.start.Session, protocol.AgentText{Text: "More."}))
	assert.Equal(t, turnRunning, rowOf(t, s, r.start.Session).state.turn, "the turn of the run")
	s.mu.Lock()
	re, ok := s.prepareResume(ses, afterRestart)
	s.mu.Unlock()
	require.True(t, ok)
	assert.True(t, strings.HasPrefix(re.text, cutTurnText), "the first message of the resume")
}

// A resume makes the trees of the skills and plugins of the session again:
// the start of the Servo emptied extensions/sessions.
func TestResumeMakesTheTreesAgain(t *testing.T) {
	skills := gitRepo(t)
	skill := skills.item(skills.commit(map[string]string{"sketch/SKILL.md": sketchSkill}), "sketch", "sketch")
	dir := t.TempDir()
	m := startItems("claude", skill)
	r := savedRun(t, dir, m, idleFact)
	ext := filepath.Join(dir, "extensions", "sessions", m.Session.String())
	left := filepath.Join(ext, skill.ID.String(), "left")
	require.NoError(t, os.MkdirAll(filepath.Dir(left), 0o700))
	require.NoError(t, os.WriteFile(left, nil, 0o600))
	harness := newHarness(t, dir, m.Session)
	restart(t, dir, listen(t), fakeHarness(t, "claude", "chat"), skills.allowFile)
	want := append(slices.Clone(claudeArgs), "--settings", claudeSettings(nil), "--add-dir", filepath.Join(ext, "skills"), "--resume", r.hid)
	assert.Equal(t, want, harness().Args)
	assert.NoFileExists(t, left, "a file of the tree before the restart")
	assert.FileExists(t, filepath.Join(ext, skill.ID.String(), "SKILL.md"), "the new tree of the skill")
}

// A run whose folder is gone fails once, and its row goes: the next start
// does not try again.
func TestResumeWithNoFolderFails(t *testing.T) {
	dir, f := t.TempDir(), listen(t)
	r := savedRun(t, dir, claudeStart(), idleFact)
	folder := sessionFolder(dir, r.start.Session)
	require.NoError(t, os.Remove(folder))
	got := restart(t, dir, f, fakeHarness(t, "claude", "chat"))
	got.p.bodies(1, r.start.Session, failed("the folder "+folder+" of the session is gone"))
	got.stop()
	got = restart(t, dir, f, fakeHarness(t, "claude", "chat"))
	assert.Empty(t, got.hello.Live, "the live sessions of the next hello")
	assert.NoDirExists(t, folder, "the folder of the session")
}

// Three runs resume at once: each gets its own harness, and the numbers of
// their events run on with no gap and no copy.
func TestThreeRunsResume(t *testing.T) {
	dir := t.TempDir()
	runs := map[uuid.UUID][]protocol.EventBody{}
	harnesses := make([]func() fakeInfo, 0, 3)
	for range 3 {
		r := savedRun(t, dir, claudeStart(), cutFact)
		runs[r.start.Session] = nil
		harnesses = append(harnesses, newHarness(t, dir, r.start.Session))
	}
	got := restart(t, dir, listen(t), fakeHarness(t, "claude", "chat"))
	for seq := range int64(9) {
		ev := got.p.event(seq + 1)
		require.Contains(t, runs, ev.Session, "the session of event %d", ev.Seq)
		runs[ev.Session] = append(runs[ev.Session], ev.Body)
	}
	for sid, bodies := range runs {
		assert.Equal(t, []protocol.EventBody{claudeStarted, protocol.AgentText{Text: "echo: " + cutTurnWords}, protocol.TurnEnded{}},
			bodies, "the events of the session %v", sid)
	}
	pids := map[int]bool{}
	for _, harness := range harnesses {
		pids[harness().Pid] = true
	}
	assert.Len(t, pids, 3, "the harness processes")
}

// A Servo that is killed while its resumes run leaves their harnesses: the
// next start kills each one by its new record before it resumes the run, so
// the run never has two harness processes.
func TestRestartDuringAResumeLeavesOneHarness(t *testing.T) {
	dir, f := t.TempDir(), listen(t)
	r := savedRun(t, dir, claudeStart(), cutFact)
	sid := r.start.Session
	harness := newHarness(t, dir, sid)
	first := servoProcess(t, dir, f.sock, "deaf")
	p, h := f.accept()
	assert.Equal(t, []uuid.UUID{sid}, h.Live, "the live sessions of the hello")
	p.send(protocol.Welcome{Version: protocol.Version, Core: p.core})
	old := harness()
	store := openTestStore(t, dir)
	require.Eventually(t, func() bool {
		sv, err := store.load()
		return err == nil && len(sv.runs) == 1 && sv.runs[0].pid == old.Pid
	}, waitLimit, 10*time.Millisecond, "the record of the resumed harness")
	require.NoError(t, store.Close())
	require.NoError(t, first.Process.Kill())
	require.NoError(t, syscall.Kill(old.Pid, 0), "the harness of the killed Servo runs on")

	harness = newHarness(t, dir, sid)
	restart(t, dir, f, fakeHarness(t, "claude", "chat"))
	info := harness()
	assert.NotEqual(t, old.Pid, info.Pid, "the harness of the second start")
	require.Error(t, syscall.Kill(-old.Pid, 0), "the group of the old harness while the new one runs")
	for _, pid := range old.Children {
		ended(t, pid)
	}
}

// A scripted run that waits at its turn waits again after a restart, with
// no event, and a send ends it as done.
func TestIdleRunWaitsAfterARestart(t *testing.T) {
	dir, f := t.TempDir(), listen(t)
	script := func(s *servo) { s.cfg.Script = true }
	got := restart(t, dir, f, script)
	m := got.p.start(Step{Step: "text", Text: "Over to you."}, Step{Step: "turn"}, Step{Step: "end"})
	got.p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, scriptStarted, protocol.AgentText{Text: "Over to you."}, protocol.TurnEnded{})
	got.stop()

	got = restart(t, dir, f, script)
	assert.Equal(t, []uuid.UUID{m.Session}, got.hello.Live, "the live sessions of the hello")
	send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Go on."}
	got.p.send(send)
	got.p.bodies(5, m.Session, protocol.Taken{Command: send.ID}, protocol.Ended{Outcome: protocol.EndingDone})
}

// A harness that a signal ends, as at a restart of the Mac, waits for the
// stop of the Servo: then it emits nothing, and its run resumes at the next
// start. So does a harness that handles SIGTERM and exits with 143, as
// Claude Code does, or with 0, as Codex does. When the Servo does not stop,
// it ends as failed after the wait. An exit with another code at a SIGTERM
// ends the session as failed at once.
func TestHarnessEndedBySignalResumes(t *testing.T) {
	// startTerm starts a session of the fake claude on got, and ends its
	// harness with SIGTERM once its turn ended.
	startTerm := func(t *testing.T, got restarted) protocol.Start {
		t.Helper()
		m := got.p.startHarness("claude", "Hello.", nil)
		got.p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, claudeStarted, protocol.AgentText{Text: "echo: Hello."}, protocol.TurnEnded{})
		pid := fakeInfoOf(t, got.s, m.Session).Pid
		require.NoError(t, syscall.Kill(pid, syscall.SIGTERM))
		ended(t, pid)
		return m
	}
	for _, tc := range []struct {
		name string
		code string // the exit code of the fake at SIGTERM, and "" for the end by the signal
	}{
		{"the Servo stops", ""},
		{"the Servo stops after an exit with 143", "143"},
		{"the Servo stops after an exit with 0", "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.code != "" {
				t.Setenv("MAGOS_FAKE_TERM_CODE", tc.code)
			}
			dir, f := t.TempDir(), listen(t)
			got := restart(t, dir, f, fakeHarness(t, "claude", "chat"))
			m := startTerm(t, got)
			harness := newHarness(t, dir, m.Session)
			got.stop()

			got = restart(t, dir, f, fakeHarness(t, "claude", "chat"))
			assert.Equal(t, []uuid.UUID{m.Session}, got.hello.Live, "the live sessions of the hello")
			require.NotNil(t, got.hello.Last, "last of the hello")
			assert.EqualValues(t, 4, *got.hello.Last, "last of the hello")
			args := harness().Args
			assert.Equal(t, []string{"--resume", m.Session.String()}, args[len(args)-2:])
			send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Go on."}
			got.p.send(send)
			got.p.bodies(5, m.Session, protocol.Taken{Command: send.ID}, claudeStarted, protocol.AgentText{Text: "echo: Go on."},
				protocol.TurnEnded{})
		})
	}
	t.Run("the Servo runs on", func(t *testing.T) {
		got := restart(t, t.TempDir(), listen(t), fakeHarness(t, "claude", "chat"),
			func(s *servo) { s.signalWait = 100 * time.Millisecond })
		m := startTerm(t, got)
		got.p.bodies(5, m.Session, failed("claude ended with code -1"))
	})
	t.Run("an exit with 1 fails at once", func(t *testing.T) {
		t.Setenv("MAGOS_FAKE_TERM_CODE", "1")
		got := restart(t, t.TempDir(), listen(t), fakeHarness(t, "claude", "chat"),
			func(s *servo) { s.signalWait = time.Hour })
		m := startTerm(t, got)
		got.p.bodies(5, m.Session, failed("claude ended with code 1"))
	})
}

// A harness whose stdout closes after the Servo stopped ends as at that
// stop, whatever its exit: it emits nothing, and its run stays for the next
// start.
func TestHarnessThatEndsAtTheStopOfTheServoResumes(t *testing.T) {
	s, _, _ := connected(t, Config{})
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Hello."}
	ses, r := testRun(t, s, m)
	r.bin = "claude"
	r.p = harnessProc{wait: func() error { return exitError(1) }, kill: func(syscall.Signal) error { return nil }}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	lastErr := make(chan string, 1)
	lastErr <- ""
	r.exited(ctx, ses, lastErr)
	s.mu.Lock()
	gone := ses.ended
	s.mu.Unlock()
	assert.False(t, gone, "the session ended")
	s.mu.Lock()
	queued := len(s.queue)
	s.mu.Unlock()
	assert.Zero(t, queued, "the events of the session")
}

// A harness that ends by itself just before a stop of the Servo ends as
// failed, with its error: the stop began after its stdout closed, during the
// signals to its group.
func TestHarnessThatFailsBeforeTheStopOfTheServoFails(t *testing.T) {
	s, _, _ := connected(t, Config{})
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Hello."}
	ses, r := testRun(t, s, m)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r.bin = "claude"
	r.p = harnessProc{wait: func() error { return exitError(1) }, kill: func(sig syscall.Signal) error {
		if sig == syscall.SIGTERM {
			cancel() // The Servo stops during finish.
		}
		return nil
	}}
	lastErr := make(chan string, 1)
	lastErr <- "boom"
	r.exited(ctx, ses, lastErr)
	s.mu.Lock()
	bodies := make([]protocol.EventBody, 0, len(s.queue))
	for _, ev := range s.queue {
		bodies = append(bodies, ev.Body)
	}
	s.mu.Unlock()
	assert.Equal(t, []protocol.EventBody{failed("claude ended with code 1: boom")}, bodies, "the events of the session")
}

// A first welcome of another core drops the runs of servo.db: none of them
// resumes, and the next hello has no live session.
func TestWelcomeOfAnotherCoreResumesNoRun(t *testing.T) {
	dir, f := t.TempDir(), listen(t)
	r := savedRun(t, dir, claudeStart(), cutFact)
	store := openTestStore(t, dir)
	require.NoError(t, store.welcomed(uuid.NewV7()))
	require.NoError(t, store.Close())
	startServo(t, Config{Dir: dir, Core: f.sock}, fakeHarness(t, "claude", "chat"))
	p, h := f.accept()
	assert.Equal(t, []uuid.UUID{r.start.Session}, h.Live, "the live sessions of the first hello")
	p.send(protocol.Welcome{Version: protocol.Version, Core: p.core})
	_, h = f.accept()
	assert.Empty(t, h.Live, "the live sessions of the next hello")
	assert.NoFileExists(t, filepath.Join(sessionFolder(dir, r.start.Session), "fake.json"), "the run started a harness")
}

// scriptOf gives a new start of the script of steps.
func scriptOf(t *testing.T, steps ...Step) protocol.Start {
	t.Helper()
	prompt, err := protocol.Marshal(steps)
	require.NoError(t, err)
	return protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "script", Prompt: string(prompt)}
}

// tookSend gives the facts of a script of m that took a send after the turn
// of its prompt.
func tookSend(m protocol.Start) []fact {
	send := uuid.NewV7()
	return []fact{
		{Kind: kindText, ID: m.ID, Text: m.Prompt}, {Kind: kindWrote, IDs: []uuid.UUID{m.ID}}, {Kind: kindTurnEnded},
		{Kind: kindText, ID: send, Text: "Go on."}, {Kind: kindWrote, IDs: []uuid.UUID{send}},
	}
}

// A script that took a send after its turn, and marked it as written, goes
// on at the resume with no new send: the run keeps the send, as no turn
// ended after it.
func TestScriptGoesOnWithAWrittenSend(t *testing.T) {
	dir := t.TempDir()
	m := scriptOf(t, Step{Step: "text", Text: "Over to you."}, Step{Step: "turn"}, Step{Step: "text", Text: "Thanks."}, Step{Step: "end"})
	putRun(t, dir, run{start: m, step: 2}, tookSend(m)...)
	got := restart(t, dir, listen(t), func(s *servo) { s.cfg.Script = true })
	assert.Equal(t, []uuid.UUID{m.Session}, got.hello.Live, "the live sessions of the hello")
	got.p.bodies(1, m.Session, protocol.AgentText{Text: "Thanks."}, protocol.Ended{Outcome: protocol.EndingDone})
}

// A script that took a send at its first turn, and was killed during a later
// step of the turn of that send, waits at its second turn for a new send: the
// send that it took counts for its first turn only.
func TestScriptAfterACutTurnWaitsForANewSend(t *testing.T) {
	dir := t.TempDir()
	m := scriptOf(t, Step{Step: "turn"}, Step{Step: "text", Text: "Working."}, Step{Step: "file", Size: 1}, Step{Step: "turn"},
		Step{Step: "end"})
	// The Servo was killed during the file step: the text step was the last
	// step that ended.
	putRun(t, dir, run{start: m, step: 2}, tookSend(m)...)
	got := restart(t, dir, listen(t), func(s *servo) { s.cfg.Script = true })
	body[protocol.FileRef](got.p, 1, m.Session)
	got.p.bodies(2, m.Session, protocol.TurnEnded{})
	send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Finish."}
	got.p.send(send)
	got.p.bodies(3, m.Session, protocol.Taken{Command: send.ID}, protocol.Ended{Outcome: protocol.EndingDone})
}

// A Servo that is killed after the resume of a cut turn, before the harness
// got the first message, leaves the turn cut: the next start gives the same
// first message and counts one more quick resume, and the third quick resume
// ends the run.
func TestRestartBeforeTheFirstMessageSendsItAgain(t *testing.T) {
	dir := t.TempDir()
	m := claudeStart()
	savedRun(t, dir, m, fact{Kind: kindText, ID: m.ID, Text: m.Prompt}, fact{Kind: kindWrote, IDs: []uuid.UUID{m.ID}})
	for quick := 1; quick < maxQuickResumes; quick++ {
		// The Servo decides the resume, and is killed before a harness runs:
		// no wrote of the first message is in servo.db.
		s := newTestServo(t, Config{Dir: dir})
		re := prepared(t, s, s.loaded[0])
		assert.Equal(t, cutTurnWords+"\n\n"+sentWords+"\n\nHello.", re.text, "the first message of resume %d", quick)
		assert.Equal(t, quick, rowOf(t, s, m.Session).quick, "the quick resumes after resume %d", quick)
	}
	got := restart(t, dir, listen(t), fakeHarness(t, "claude", "chat"))
	got.p.bodies(1, m.Session, failed(crashEndWords))
}

// The facts of a long run stay few: each turnEnded deletes the facts that
// the state no longer needs.
func TestFactsStaySmall(t *testing.T) {
	s, _, p := connected(t, Config{Script: true})
	steps := make([]Step, 0, 52)
	for range 51 {
		steps = append(steps, Step{Step: "turn"})
	}
	m := p.start(append(steps, Step{Step: "end"})...)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, scriptStarted, protocol.TurnEnded{})
	for i := range int64(50) {
		send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Go on."}
		p.send(send)
		p.bodies(4+2*i, m.Session, protocol.Taken{Command: send.ID}, protocol.TurnEnded{})
	}
	assert.LessOrEqual(t, factsOf(t, s, m.Session), 2, "the facts of the run after 50 turns that each took a send")
}

// A stop that the Servo took during a turn stays in servo.db when the turn
// ends: a restart ends the run as the stop does, and does not resume it.
func TestStopSurvivesTheTrim(t *testing.T) {
	dir, f := t.TempDir(), listen(t)
	first := restart(t, dir, f)
	m := claudeStart()
	_, r := testRun(t, first.s, m)
	r.wrote(m.ID)
	stop := protocol.Stop{ID: uuid.NewV7(), Session: m.Session}
	first.p.send(stop)
	first.p.bodies(1, m.Session, protocol.Taken{Command: stop.ID})
	require.True(t, first.s.emit(m.Session, protocol.TurnEnded{}))
	assert.Equal(t, 2, factsOf(t, first.s, m.Session), "the facts after the trim: the stop and the turnEnded")
	first.stop()

	got := restart(t, dir, f, fakeHarness(t, "claude", "chat"))
	got.p.bodies(3, m.Session, protocol.Ended{Outcome: protocol.EndingDone})
	got.stop()
	assert.NoFileExists(t, filepath.Join(sessionFolder(dir, m.Session), "fake.json"), "the run started a process")
	assert.Empty(t, loaded(t, openTestStore(t, dir)).runs, "the runs")
}
