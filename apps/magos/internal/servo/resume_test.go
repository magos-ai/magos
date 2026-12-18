package servo

import (
	"context"
	"slices"
	"testing"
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
		{"an open question with no later send gives no text and its call", runState{Own: true, Asked: []askedEntry{open}}, "", nil, 1},
		{"an open question and a later send give the line and the send", runState{Own: true, Asked: []askedEntry{open}, Texts: []keptText{send}},
			sentWords + "\n\nAlso the docs.", []uuid.UUID{send.ID}, 1},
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
		re := resumeOf(runState{Own: true, Asked: []askedEntry{first, second}})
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
	assert.Equal(t, []keptText{{ID: m.ID, Text: "Hello.", Wrote: true}, {ID: first.ID, Text: "First.", Wrote: true}},
		rowOf(t, s, m.Session).state.Texts, "servo.db holds the texts that went")
	feed(resultText)
	assert.Empty(t, stateOf(s, ses).Texts, "the turn read the prompt and the send during it")

	second := sendText("Second.")
	feed(resultText)
	assert.Equal(t, []keptText{{ID: second.ID, Text: "Second."}}, stateOf(s, ses).Texts, "a send before its write stays")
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
