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

// The two texts of the first message of a resume, word for word.
const (
	cutTurnWords = "Magos restarted this session, and your last turn was cut. Before you do a step again, check what you " +
		"already did, such as a commit, a push, a pull request or a comment. Then go on with the task."
	sentWords = "Before the restart the person sent these messages. Some of them can be in your history already:"
)

// runResumed makes the session of r in s, and runs its harness h from the
// state of r, as a resume does. The session ends with the test, as at a stop
// of the Servo.
func runResumed(t *testing.T, s *servo, h harness, r run) {
	t.Helper()
	re := resumeOf(r.state)
	ctx, stop := context.WithCancelCause(t.Context())
	ses := &session{anytime: true, run: r, got: make(chan struct{}, 1), stop: stop}
	s.mu.Lock()
	s.sessions[r.start.Session] = ses
	s.mu.Unlock()
	s.running.Go(func() {
		defer stop(nil)
		s.runProcess(ctx, ses, h, re)
	})
}

// testRun makes the session of the start m in s, as a start does, and gives
// it with a harnessRun whose lines for stdin wait in its channel.
func testRun(t *testing.T, s *servo, m protocol.Start) (*session, *harnessRun) {
	t.Helper()
	ses := &session{anytime: true, run: newRun(m), got: make(chan struct{}, 1), stop: func(error) {}}
	s.mu.Lock()
	s.sessions[m.Session] = ses
	s.mu.Unlock()
	return ses, &harnessRun{s: s, sid: m.Session, in: make(chan []byte, 16)}
}

// stateOf gives a copy of the state of the run of ses.
func stateOf(s *servo, ses *session) runState {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := ses.run.state
	st.Texts, st.Asked = slices.Clone(st.Texts), slices.Clone(st.Asked)
	return st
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

// entryOf gives the open entry of a question text of the call callID, with
// an option for each label, as the Servo emitted it.
func entryOf(callID, text string, labels ...string) askedEntry {
	q := askedQuestion{Header: "Pick", Text: text}
	for _, l := range labels {
		q.Options = append(q.Options, askedOption{Label: l})
	}
	_, evs := newQuestionCall(callID, []askedQuestion{q})
	return askedEntry{Question: evs[0]}
}

// replied gives e with the reply of the options.
func replied(e askedEntry, options ...int64) askedEntry {
	e.Reply = &protocol.Reply{ID: uuid.NewV7(), Question: e.Question.ID, Options: options}
	return e
}

// waiting gives e as a question that the turn that runs waits for.
func waiting(e askedEntry) askedEntry {
	e.Waits = true
	return e
}

func TestResumeOf(t *testing.T) {
	prompt := keptText{ID: uuid.NewV7(), Text: "Fix the bug.", Wrote: true}
	send := keptText{ID: uuid.NewV7(), Text: "Also the docs."}
	open := entryOf("call-1", "Greeting?", "hello (Recommended)", "hi")
	color, fruit := replied(entryOf("call-2", "Color?", "red", "blue"), 1), replied(entryOf("call-2", "Fruit?", "pear"), 0)
	tests := []struct {
		name  string
		state runState
		text  string
		ids   []uuid.UUID
		calls int
	}{
		{"an idle run with no text gives no text", runState{Own: true, Idle: true}, "", nil, 0},
		{"a cut turn gives the message of a cut turn", runState{Own: true}, cutTurnWords, nil, 0},
		{"a cut turn with a send gives the message, the line and the send", runState{Own: true, Texts: []keptText{send}},
			cutTurnWords + "\n\n" + sentWords + "\n\nAlso the docs.", []uuid.UUID{send.ID}, 0},
		{"an open question with no later send gives no text and its call",
			runState{Own: true, Asked: []askedEntry{waiting(open)}}, "", nil, 1},
		{"an open question and a later send give the line and the send",
			runState{Own: true, Asked: []askedEntry{waiting(open)}, Texts: []keptText{send}},
			sentWords + "\n\nAlso the docs.", []uuid.UUID{send.ID}, 1},
		{"an open question that no turn waits for and a later send give the message of a cut turn",
			runState{Own: true, Asked: []askedEntry{open}, Texts: []keptText{send}},
			cutTurnWords + "\n\n" + sentWords + "\n\nAlso the docs.", []uuid.UUID{send.ID}, 1},
		{"an idle run gives a send that no turn read", runState{Own: true, Idle: true, Texts: []keptText{send}},
			sentWords + "\n\nAlso the docs.", []uuid.UUID{send.ID}, 0},
		{"a call with each reply gives its answer after the texts",
			runState{Own: true, Asked: []askedEntry{color, fruit}, Texts: []keptText{send}},
			cutTurnWords + "\n\n" + sentWords + "\n\nAlso the docs.\n\nColor?: blue\nFruit?: pear",
			[]uuid.UUID{send.ID, color.Question.ID, fruit.Question.ID}, 0},
		{"a Codex run with its thread and only its prompt gives the prompt", runState{Own: true, Texts: []keptText{prompt}},
			cutTurnWords + "\n\n" + sentWords + "\n\nFix the bug.", []uuid.UUID{prompt.ID}, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			re := resumeOf(tc.state)
			assert.Equal(t, tc.text, re.text)
			assert.Equal(t, tc.ids, re.ids)
			assert.Len(t, re.calls, tc.calls)
		})
	}

	t.Run("a call with 1 reply of 2 keeps that reply", func(t *testing.T) {
		first, second := replied(entryOf("call-3", "Color?", "red", "blue"), 1), entryOf("call-3", "Greeting?", "hello (Recommended)", "hi")
		re := resumeOf(runState{Own: true, Asked: []askedEntry{first, waiting(second)}})
		assert.Empty(t, re.text)
		require.Len(t, re.calls, 1)
		call := re.calls[0]
		assert.Equal(t, []uuid.UUID{first.Question.ID, second.Question.ID}, call.ids)
		assert.Equal(t, map[uuid.UUID]protocol.Reply{first.Question.ID: *first.Reply}, call.replies)
		assert.True(t, call.answer(*replied(second, 0).Reply), "the last reply completes the call")
		assert.Equal(t, "Color?: blue\nGreeting?: hello (Recommended)", answerText(call),
			"the full label of a marked option")
	})
}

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

	c.begin(r, m, nil)
	assert.True(t, stateOf(s, ses).Texts[0].Wrote, "the prompt went")
	feed(initText)
	first := sendText("First.")
	c.inbox(r, s.take(ses))
	assert.Equal(t, []keptText{{ID: m.ID, Text: "Hello.", Wrote: true}, {ID: first.ID, Text: "First.", Wrote: true, Order: 1}},
		rowOf(t, s, m.Session).state.Texts, "servo.db holds the texts that went")
	feed(resultText)
	assert.Empty(t, stateOf(s, ses).Texts, "the turn read the prompt and the send during it")

	second := sendText("Second.")
	feed(resultText)
	assert.Equal(t, []keptText{{ID: second.ID, Text: "Second.", Order: 2}}, stateOf(s, ses).Texts, "a send before its write stays")
	c.inbox(r, s.take(ses))
	feed(initText, resultText)
	assert.Empty(t, stateOf(s, ses).Texts, "the send left at the end of its turn")

	feed(askRequest)
	asked := stateOf(s, ses).Asked
	require.Len(t, asked, 2)
	for _, e := range asked {
		s.forward(t.Context(), protocol.Reply{ID: uuid.NewV7(), Session: m.Session, Question: e.Question.ID, Options: []int64{0}})
	}
	c.inbox(r, s.take(ses))
	for _, e := range stateOf(s, ses).Asked {
		assert.True(t, e.Wrote, "the answer of %s went", e.Question.Text)
	}
	feed(resultText)
	assert.Empty(t, stateOf(s, ses).Asked, "the answer left at the end of the turn after it")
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
	assert.Empty(t, st.Texts, "the turn that asked read the prompt")
	re := resumeOf(st)
	assert.Empty(t, re.text, "the first message of a resume")
	assert.Len(t, re.calls, 1, "the open calls of a resume")

	send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Also the docs."}
	s.forward(t.Context(), send)
	c.inbox(r, s.take(ses))
	re = resumeOf(stateOf(s, ses))
	assert.Equal(t, sentWords+"\n\nAlso the docs.", re.text, "the first message of a resume")
	assert.Equal(t, []uuid.UUID{send.ID}, re.ids, "the ids of the texts of a resume")
	assert.Len(t, re.calls, 1, "the open calls of a resume")

	// The answer of the call goes as its control_response, and the model asks
	// again in the same turn.
	for _, e := range stateOf(s, ses).Asked {
		s.forward(t.Context(), protocol.Reply{ID: uuid.NewV7(), Session: m.Session, Question: e.Question.ID, Options: []int64{0}})
	}
	c.inbox(r, s.take(ses))
	require.True(t, c.line(r, []byte(strings.NewReplacer(`"r1"`, `"r2"`, `"q1"`, `"q2"`).Replace(askRequest))))
	re = resumeOf(stateOf(s, ses))
	assert.Empty(t, re.text, "the first message of a resume after the second call")
	assert.Len(t, re.calls, 1, "the open calls of a resume after the second call")
}

// A Codex question ends its turn, so a send after it starts a turn that a
// restart cuts: the resume gives the message of a cut turn, the send and the
// open call, and counts as a quick resume. A question of Claude Code waits
// inside its turn: the resume gives the send and the open call, and no
// message of a cut turn.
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
			require.True(t, s.emit(m.Session, open.Question))
			for _, b := range tc.after {
				require.True(t, s.emit(m.Session, b))
			}
			send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Also the docs."}
			s.forward(t.Context(), send)

			re := prepared(t, s, ses)
			require.NotNil(t, re, "the resumption")
			text, quick := sentWords+"\n\nAlso the docs.", 0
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
// send after the resume, or the text that the resume wrote, starts a turn
// that the next restart cuts, and a run that still waits on its question
// cuts no turn at a second restart. Codex never waits inside its turn: a
// restart after its question, with no turnEnded, cuts the turn, as the model
// can work on after the question.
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
		require.True(t, s.emit(m.Session, entryOf("call-1", "Color?", "red", "blue").Question))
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
	send := func(t *testing.T, s *servo, ses *session, text string) {
		t.Helper()
		s.forward(t.Context(), protocol.Send{ID: uuid.NewV7(), Session: ses.run.start.Session, Text: text})
	}
	sent := sentWords + "\n\nAlso the docs."

	t.Run("a send after a resume of Claude Code starts a turn that a restart cuts", func(t *testing.T) {
		s, ses, _ := asked(t, "claude")
		text, quick := resumed(t, s, ses)
		assert.Empty(t, text, "the first message of the first resume")
		assert.Zero(t, quick, "the quick resumes after the first resume")
		send(t, s, ses, "Also the docs.")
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
		assert.Equal(t, cutTurnWords, text, "the first message of the resume")
		assert.Equal(t, 1, quick, "the quick resumes")
	})
}

// prepared decides the resume of ses as the first welcome does, and gives
// its resumption.
func prepared(t *testing.T, s *servo, ses *session) *resumption {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	re, ok := s.prepareResume(ses)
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
	require.True(t, s.emit(m.Session, entryOf("call-1", "Color?", "red", "blue").Question))
	assert.Empty(t, prepared(t, s, ses).text, "the first resume, at which the question stays open")
	send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Do the docs."}
	s.forward(t.Context(), send)
	r.wrote(send.ID)
	later := entryOf("call-2", "Size?", "s", "m").Question
	require.True(t, s.emit(m.Session, later))
	s.forward(t.Context(), protocol.Reply{ID: uuid.NewV7(), Session: m.Session, Question: later.ID, Options: []int64{0}})
	r.wrote(later.ID)
	require.True(t, s.emit(m.Session, protocol.ToolCall{CallID: "t1", Name: "Bash", Arg: "git push", Input: "{}"}))
	assert.Equal(t, cutTurnWords+"\n\n"+sentWords+"\n\nSize?: s", prepared(t, s, ses).text,
		"the first message of the second resume")
	assert.Equal(t, 1, rowOf(t, s, m.Session).quick, "the quick resumes")
}

// A resume that writes a message to a run that waited on its question saves
// the row as busy, as the turn of the message runs.
func TestResumeMessageSavesABusyRow(t *testing.T) {
	s, _, _ := connected(t, Config{})
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Ask me."}
	ses, r := testRun(t, s, m)
	r.own("h")
	r.wrote(m.ID)
	require.True(t, s.emit(m.Session, entryOf("call-1", "Color?", "red", "blue").Question))
	send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Also the docs."}
	s.forward(t.Context(), send)
	// Claude Code takes a send at once.
	r.wrote(send.ID)
	(&claudeHarness{calls: map[string]*askCall{}}).begin(r, m, prepared(t, s, ses))
	assert.Contains(t, string(<-r.in), "Also the docs.", "the message of the resume")
	assert.False(t, rowOf(t, s, m.Session).state.Idle, "the row of the run while the turn of the message runs")
}

// The first message of a resume gives the texts and the answers in the
// order in which they came: an answer, and then a send that corrects it.
func TestResumeKeepsTheOrderOfTheTexts(t *testing.T) {
	s, _, _ := connected(t, Config{})
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Ask me."}
	ses, r := testRun(t, s, m)
	r.own("h")
	r.wrote(m.ID)
	q := entryOf("call-1", "Color?", "red", "blue").Question
	require.True(t, s.emit(m.Session, q))
	s.forward(t.Context(), protocol.Reply{ID: uuid.NewV7(), Session: m.Session, Question: q.ID, Options: []int64{1}})
	s.forward(t.Context(), protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Use green, not blue."})
	assert.Equal(t, cutTurnWords+"\n\n"+sentWords+"\n\nColor?: blue\n\nUse green, not blue.", resumeOf(stateOf(s, ses)).text)
}

// The first welcome decides the resume of each run before the read loop
// forwards a message that the core held while the Servo was down: a send to
// an idle run starts a turn, and cuts none.
func TestSendAtTheFirstWelcomeCutsNoTurn(t *testing.T) {
	captureLog(t)
	dir := t.TempDir()
	r := savedRun(t, dir, runState{Own: true, Idle: true})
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

// savedRun writes a run of Claude Code with the state st into servo.db of
// dir, as a Servo that stopped leaves it, and makes the folder of its
// session.
func savedRun(t *testing.T, dir string, st runState) run {
	t.Helper()
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Hello."}
	r := run{start: m, hid: uuid.NewV7().String(), state: st}
	require.NoError(t, os.MkdirAll(sessionFolder(dir, m.Session), 0o700))
	putRuns(t, dir, r)
	return r
}

// putRuns writes the rows of runs into servo.db of dir.
func putRuns(t *testing.T, dir string, runs ...run) {
	t.Helper()
	store := openTestStore(t, dir)
	for _, r := range runs {
		require.NoError(t, store.saveRun(r))
	}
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
	r := savedRun(t, dir, runState{Own: true})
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
	r := savedRun(t, dir, runState{Own: true, Asked: []askedEntry{waiting(open)}})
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
	for _, tc := range []struct {
		name  string
		state runState
		want  protocol.Ended
	}{
		{"an idle run ends as done", runState{Own: true, Idle: true, Stopped: true}, protocol.Ended{Outcome: protocol.EndingDone}},
		{"a cut turn ends as cancelled", runState{Own: true, Stopped: true},
			protocol.Ended{Outcome: protocol.EndingCancelled, Text: "stopped"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			r := savedRun(t, dir, tc.state)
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
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Hello."}
	send := keptText{ID: uuid.NewV7(), Text: "And the docs."}
	r := run{start: m, hid: m.Session.String(), state: runState{Texts: []keptText{{ID: m.ID, Text: m.Prompt, Wrote: true}, send}}}
	putRuns(t, dir, r)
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
	assert.True(t, row.state.Own, "the run owns its new session")
}

// The third quick resume of a cut turn ends the run as failed. An idle run
// adds nothing to the count, and lives through 4 restarts.
func TestCrashLoopEnds(t *testing.T) {
	t.Run("a cut turn", func(t *testing.T) {
		dir, f := t.TempDir(), listen(t)
		r := savedRun(t, dir, runState{Own: true})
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
		got.p.bodies(1, sid, failed("Magos restarted this session 3 times within a minute each, and stopped it"))
		got.stop()
		assert.Empty(t, loaded(t, openTestStore(t, dir)).runs, "the runs")
	})
	t.Run("an idle run", func(t *testing.T) {
		dir, f := t.TempDir(), listen(t)
		r := savedRun(t, dir, runState{Own: true, Idle: true})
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

// A resume makes the trees of the skills and plugins of the session again:
// the start of the Servo emptied extensions/sessions.
func TestResumeMakesTheTreesAgain(t *testing.T) {
	skills := gitRepo(t)
	skill := skills.item(skills.commit(map[string]string{"sketch/SKILL.md": sketchSkill}), "sketch", "sketch")
	dir := t.TempDir()
	m := startItems("claude", skill)
	r := run{start: m, hid: uuid.NewV7().String(), state: runState{Own: true, Idle: true}}
	require.NoError(t, os.MkdirAll(sessionFolder(dir, m.Session), 0o700))
	putRuns(t, dir, r)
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
	r := savedRun(t, dir, runState{Own: true, Idle: true})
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
		r := savedRun(t, dir, runState{Own: true})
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
	r := savedRun(t, dir, runState{Own: true})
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
	r.wrote(m.ID) // The row of the run goes to servo.db.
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
	rowOf(t, s, m.Session)
}

// A harness that ends by itself just before a stop of the Servo ends as
// failed, with its error: the stop began after its stdout closed, during the
// signals to its group.
func TestHarnessThatFailsBeforeTheStopOfTheServoFails(t *testing.T) {
	s, _, _ := connected(t, Config{})
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Hello."}
	ses, r := testRun(t, s, m)
	r.wrote(m.ID) // The row of the run goes to servo.db.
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
	r := savedRun(t, dir, runState{Own: true})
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

// A script that took a send after its turn, and marked it as written, goes
// on at the resume with no new send: the run keeps the send, as no turn
// ended after it.
func TestScriptGoesOnWithAWrittenSend(t *testing.T) {
	dir := t.TempDir()
	steps := []Step{{Step: "text", Text: "Over to you."}, {Step: "turn"}, {Step: "text", Text: "Thanks."}, {Step: "end"}}
	prompt, err := protocol.Marshal(steps)
	require.NoError(t, err)
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "script", Prompt: string(prompt)}
	putRuns(t, dir, run{start: m, state: runState{
		Step:  2,
		Texts: []keptText{{ID: m.ID, Text: m.Prompt, Wrote: true}, {ID: uuid.NewV7(), Text: "Go on.", Wrote: true}},
	}})
	got := restart(t, dir, listen(t), func(s *servo) { s.cfg.Script = true })
	assert.Equal(t, []uuid.UUID{m.Session}, got.hello.Live, "the live sessions of the hello")
	got.p.bodies(1, m.Session, protocol.AgentText{Text: "Thanks."}, protocol.Ended{Outcome: protocol.EndingDone})
}
