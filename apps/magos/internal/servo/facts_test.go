package servo

import (
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// factQuestion gives a question of the call callID with one option.
func factQuestion(callID, text string) protocol.Question {
	_, evs := newQuestionCall(callID, []askedQuestion{{Header: "Pick", Text: text, Options: []askedOption{{Label: "yes"}}}})
	evs[0].Attachments = []protocol.Attachment{} // JSON gives an empty list, not nil
	return evs[0]
}

// foldAll folds facts into a state: fact i gets the seq i+1.
func foldAll(facts []fact) *factState {
	s := &factState{}
	for i, f := range facts {
		s.apply(int64(i+1), f)
	}
	return s
}

type factCase struct {
	name  string
	facts []fact
	cut   bool
	waits bool
	text  string
	open  int
	end   protocol.Ended
}

func factCases() []factCase {
	p, s := uuid.NewV7(), uuid.NewV7()
	q, q1, q2 := factQuestion("c", "Q?"), factQuestion("c1", "Q1?"), factQuestion("c2", "Q2?")
	r := factQuestion("c", "R?") // a second question of the call of q
	text := func(id uuid.UUID, words string) fact { return fact{Kind: kindText, ID: id, Text: words} }
	wrote := func(ids ...uuid.UUID) fact { return fact{Kind: kindWrote, IDs: ids} }
	ask := func(q protocol.Question, inTurn bool) fact {
		return fact{Kind: kindQuestion, Question: &q, InTurn: inTurn}
	}
	reply := func(q protocol.Question) fact {
		return fact{Kind: kindReply, Reply: &protocol.Reply{ID: uuid.NewV7(), Question: q.ID, Options: []int64{0}}}
	}
	withdrawn := func(q protocol.Question) fact { return fact{Kind: kindWithdrawn, IDs: []uuid.UUID{q.ID}} }
	bare := func(k factKind) fact { return fact{Kind: k} }
	stopped := protocol.Ended{Outcome: protocol.EndingCancelled, Text: "stopped"}
	done := protocol.Ended{Outcome: protocol.EndingDone}
	return []factCase{
		{"new run", []fact{text(p, "P")}, false, false, sentText + "\n\nP", 0, stopped},
		{"prompt written", []fact{text(p, "P"), wrote(p)}, true, false, cutTurnText + "\n\n" + sentText + "\n\nP", 0, stopped},
		{"turn ended", []fact{text(p, "P"), wrote(p), bare(kindTurnEnded)}, false, true, "", 0, done},
		{"text unread at a turn end", []fact{text(p, "P"), wrote(p), text(s, "S"), bare(kindTurnEnded)}, false, false,
			sentText + "\n\nS", 0, stopped},
		{"stale question", []fact{ask(q1, true), bare(kindResume), text(s, "S"), wrote(s), ask(q2, true), reply(q2), wrote(q2.ID)},
			true, false, cutTurnText + "\n\n" + sentText + "\n\nQ2?: yes", 1, stopped},
		{"resume message written", []fact{ask(q, true), reply(q), bare(kindResume), wrote(q.ID)}, true, false,
			cutTurnText + "\n\n" + sentText + "\n\nQ?: yes", 0, stopped},
		{"resume message not written", []fact{ask(q, true), reply(q), bare(kindResume)}, false, false,
			sentText + "\n\nQ?: yes", 0, stopped},
		{"order", []fact{ask(q, false), bare(kindTurnEnded), reply(q), text(s, "S")}, false, false,
			sentText + "\n\nQ?: yes\n\nS", 0, stopped},
		{"send during a question", []fact{ask(q, true), text(s, "S"), wrote(s)}, false, false, sentText + "\n\nS", 1, stopped},
		{"stop, text unwritten", []fact{bare(kindTurnEnded), text(s, "S"), bare(kindStop)}, false, false, sentText + "\n\nS", 0, stopped},
		{"stop, prompt only", []fact{text(p, "P"), bare(kindStop)}, false, false, sentText + "\n\nP", 0, stopped},
		{"stop, idle", []fact{text(p, "P"), wrote(p), bare(kindTurnEnded), bare(kindStop)}, false, true, "", 0, done},
		{"script prompt again", []fact{text(p, "P"), wrote(p), bare(kindTurnEnded), bare(kindResume), wrote(p)}, false, true, "", 0, done},
		{"withdrawn while waiting", []fact{ask(q, true), withdrawn(q)}, true, false, cutTurnText, 0, stopped},
		{"withdrawn after the turn", []fact{ask(q, true), bare(kindTurnEnded), withdrawn(q)}, false, true, "", 0, done},
		{"codex question", []fact{text(p, "P"), wrote(p), ask(q, false)}, true, false, cutTurnText, 1, stopped},
		{"codex question after the turn", []fact{text(p, "P"), wrote(p), ask(q, false), bare(kindTurnEnded)}, false, false, "", 1, stopped},
		{"resume resets written", []fact{ask(q, true), text(s, "S"), wrote(s), bare(kindResume), wrote(s)}, true, false,
			cutTurnText + "\n\n" + sentText + "\n\nS", 1, stopped},
		{"answer read at a turn end", []fact{text(p, "P"), wrote(p), ask(q, false), reply(q), bare(kindTurnEnded)}, false, false,
			sentText + "\n\nQ?: yes", 0, stopped},
		{"stop before a turn end", []fact{text(p, "P"), wrote(p), bare(kindStop), bare(kindTurnEnded)}, false, true, "", 0, done},
		{"answer takes the order of its reply", []fact{ask(q, false), bare(kindTurnEnded), text(s, "S"), reply(q)}, false, false,
			sentText + "\n\nS\n\nQ?: yes", 0, stopped},
		{"active while idle", []fact{bare(kindTurnEnded), bare(kindActive)}, true, false, cutTurnText, 0, stopped},
		{"cut resume", []fact{text(p, "P"), wrote(p), bare(kindResume)}, true, false, cutTurnText + "\n\n" + sentText + "\n\nP", 0, stopped},
		{"open question", []fact{ask(q, true)}, false, false, "", 1, stopped},
		{"send after a question that no turn waits for", []fact{ask(q, false), text(s, "S")}, true, false,
			cutTurnText + "\n\n" + sentText + "\n\nS", 1, stopped},
		{"call with each reply", []fact{ask(q, true), ask(r, true), text(s, "S"), reply(q), reply(r)}, false, false,
			sentText + "\n\nS\n\nQ?: yes\nR?: yes", 0, stopped},
	}
}

func TestFacts(t *testing.T) {
	for _, tc := range factCases() {
		t.Run(tc.name, func(t *testing.T) {
			s := foldAll(tc.facts)
			re := s.resumption(afterRestart)
			assert.Equal(t, tc.cut, s.cut(), "cut")
			assert.Equal(t, tc.waits, s.waitsForPerson(), "waitsForPerson")
			want := tc.text
			if tc.open > 0 && want != "" {
				want += "\n\n" + stillOpenText
			}
			assert.Equal(t, want, re.text, "text")
			assert.Len(t, re.calls, tc.open, "open calls")
			assert.Equal(t, tc.end, s.stopEnd(), "stopEnd")
		})
	}
}

// A call with 1 reply of 2 stays open with that reply, and its last reply
// gives the answer of the call.
func TestResumptionKeepsTheReplyOfAnOpenCall(t *testing.T) {
	first, second := waiting(entryOf("call-3", "Color?", "red", "blue")), waiting(entryOf("call-3", "Greeting?", "hello (Recommended)", "hi"))
	reply := replied(first, 1)
	re := foldAll([]fact{first, second, reply}).resumption(afterRestart)
	assert.Empty(t, re.text)
	require.Len(t, re.calls, 1)
	call := re.calls[0]
	assert.Equal(t, []uuid.UUID{first.Question.ID, second.Question.ID}, call.ids)
	assert.Equal(t, map[uuid.UUID]protocol.Reply{first.Question.ID: *reply.Reply}, call.replies)
	assert.True(t, call.answer(*replied(second, 0).Reply), "the last reply completes the call")
	assert.Equal(t, "Color?: blue\nGreeting?: hello (Recommended)", answerText(call), "the full label of a marked option")
}

func TestFactsTrimGivesTheSameState(t *testing.T) {
	for _, tc := range factCases() {
		for i, f := range tc.facts {
			if f.Kind != kindTurnEnded {
				continue
			}
			t.Run(tc.name, func(t *testing.T) {
				full := foldAll(tc.facts)
				keep := foldAll(tc.facts[:i+1]).keep()
				seqs := map[int64]bool{}
				for _, seq := range keep {
					seqs[seq] = true
				}
				trimmed := &factState{}
				for j, g := range tc.facts {
					if j >= i || seqs[int64(j+1)] {
						trimmed.apply(int64(j+1), g)
					}
				}
				assert.Equal(t, full.cut(), trimmed.cut())
				assert.Equal(t, full.waitsForPerson(), trimmed.waitsForPerson())
				assert.Equal(t, full.resumption(afterRestart), trimmed.resumption(afterRestart))
				assert.Equal(t, full.stopEnd(), trimmed.stopEnd())
			})
		}
	}
}

func TestFactJSON(t *testing.T) {
	const one, two = "00000000-0000-7000-8000-000000000001", "00000000-0000-7000-8000-000000000002"
	id := uuid.MustParse(one)
	q := factQuestion("c", "Q?")
	q.ID = uuid.MustParse(two)
	text := "because"
	tests := []struct {
		fact fact
		json string
	}{
		{fact{Kind: kindText, ID: id, Text: "hello"}, `{"kind":"text","id":"` + one + `","text":"hello"}`},
		{fact{Kind: kindReply, Reply: &protocol.Reply{ID: id, Session: id, Question: q.ID, Options: []int64{0}, Text: &text}},
			`{"kind":"reply","reply":{"t":"reply","id":"` + one + `",` +
				`"session":"` + one + `","question":"` + two + `","options":[0],"text":"because"}}`},
		{fact{Kind: kindStop}, `{"kind":"stop"}`},
		{fact{Kind: kindWrote, IDs: []uuid.UUID{id, q.ID}}, `{"kind":"wrote","ids":["` + one + `","` + two + `"]}`},
		{fact{Kind: kindQuestion, Question: &q, InTurn: true},
			`{"kind":"question","question":{"kind":"question","id":"` + two + `","header":"Pick","text":"Q?",` +
				`"form":{"kind":"choice","options":[{"label":"yes","description":"","recommended":false}],"multiple":false,"freeText":true},` +
				`"secret":false,"attachments":[],"callId":"c"},"inTurn":true}`},
		{fact{Kind: kindWithdrawn, IDs: []uuid.UUID{q.ID}}, `{"kind":"withdrawn","ids":["` + two + `"]}`},
		{fact{Kind: kindTurnEnded}, `{"kind":"turnEnded"}`},
		{fact{Kind: kindActive}, `{"kind":"active"}`},
		{fact{Kind: kindResume}, `{"kind":"resume"}`},
	}
	for _, tc := range tests {
		t.Run(string(tc.fact.Kind), func(t *testing.T) {
			data, err := protocol.Marshal(tc.fact)
			require.NoError(t, err)
			assert.Equal(t, tc.json, string(data))
			var got fact
			require.NoError(t, protocol.Unmarshal(data, &got))
			assert.Equal(t, tc.fact, got)
		})
	}
}

func TestFactKnown(t *testing.T) {
	q := factQuestion("c", "Q?")
	id := uuid.NewV7()
	for name, f := range map[string]fact{
		"text":                 {Kind: kindText, ID: id},
		"a text with a nil id": {Kind: kindText, Text: "hello"},
		"reply":                {Kind: kindReply, Reply: &protocol.Reply{}},
		"question":             {Kind: kindQuestion, Question: &q},
		"wrote":                {Kind: kindWrote},
		"withdrawn":            {Kind: kindWithdrawn},
	} {
		assert.True(t, f.known(), name)
	}
	for name, f := range map[string]fact{
		"a kind of a later build": {Kind: "later"},
		"a reply with no reply":   {Kind: kindReply},
		"a question with none":    {Kind: kindQuestion},
	} {
		assert.False(t, f.known(), name)
	}
}

func TestFactStateReaders(t *testing.T) {
	p := uuid.NewV7()
	open, answered := factQuestion("a", "A?"), factQuestion("b", "B?")
	s := foldAll([]fact{
		{Kind: kindText, ID: p, Text: "P"},
		{Kind: kindQuestion, Question: &open},
		{Kind: kindQuestion, Question: &answered},
		{Kind: kindReply, Reply: &protocol.Reply{ID: uuid.NewV7(), Question: answered.ID, Options: []int64{0}}},
	})
	assert.True(t, s.open(open.ID))
	assert.False(t, s.open(answered.ID))
	assert.Equal(t, []uuid.UUID{p, answered.ID}, s.keptIDs())
}
