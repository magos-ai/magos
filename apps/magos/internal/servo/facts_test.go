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

// foldFacts folds facts into a state: fact i gets the seq i+1.
func foldFacts(facts []fact) *factState {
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
		{"active while idle", []fact{bare(kindTurnEnded), bare(kindActive)}, true, false, cutTurnText, 0, stopped},
		{"cut resume", []fact{text(p, "P"), wrote(p), bare(kindResume)}, true, false, cutTurnText + "\n\n" + sentText + "\n\nP", 0, stopped},
	}
}

func TestFacts(t *testing.T) {
	for _, tc := range factCases() {
		t.Run(tc.name, func(t *testing.T) {
			s := foldFacts(tc.facts)
			re := s.resumption()
			assert.Equal(t, tc.cut, s.cut(), "cut")
			assert.Equal(t, tc.waits, s.waitsForPerson(), "waitsForPerson")
			assert.Equal(t, tc.text, re.text, "text")
			assert.Len(t, re.calls, tc.open, "open calls")
			assert.Equal(t, tc.end, s.stopEnd(), "stopEnd")
		})
	}
}

func TestFactsTrimGivesTheSameState(t *testing.T) {
	for _, tc := range factCases() {
		for i, f := range tc.facts {
			if f.Kind != kindTurnEnded {
				continue
			}
			t.Run(tc.name, func(t *testing.T) {
				full := foldFacts(tc.facts)
				keep := foldFacts(tc.facts[:i+1]).keep()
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
				assert.Equal(t, full.resumption(), trimmed.resumption())
				assert.Equal(t, full.stopEnd(), trimmed.stopEnd())
			})
		}
	}
}

func TestFactJSON(t *testing.T) {
	q := factQuestion("c", "Q?")
	text := "because"
	facts := []fact{
		{Kind: kindText, ID: uuid.NewV7(), Text: "hello"},
		{Kind: kindReply, Reply: &protocol.Reply{ID: uuid.NewV7(), Session: uuid.NewV7(), Question: q.ID, Options: []int64{0}, Text: &text}},
		{Kind: kindStop},
		{Kind: kindWrote, IDs: []uuid.UUID{uuid.NewV7(), uuid.NewV7()}},
		{Kind: kindQuestion, Question: &q, InTurn: true},
		{Kind: kindWithdrawn, IDs: []uuid.UUID{q.ID}},
		{Kind: kindTurnEnded},
		{Kind: kindActive},
		{Kind: kindResume},
	}
	for _, f := range facts {
		t.Run(string(f.Kind), func(t *testing.T) {
			data, err := protocol.Marshal(f)
			require.NoError(t, err)
			var got fact
			require.NoError(t, protocol.Unmarshal(data, &got))
			assert.Equal(t, f, got)
			assert.True(t, f.known())
		})
	}
	assert.False(t, fact{Kind: "later"}.known())
}

func TestFactStateReaders(t *testing.T) {
	p := uuid.NewV7()
	open, answered := factQuestion("a", "A?"), factQuestion("b", "B?")
	s := foldFacts([]fact{
		{Kind: kindText, ID: p, Text: "P"},
		{Kind: kindQuestion, Question: &open},
		{Kind: kindQuestion, Question: &answered},
		{Kind: kindReply, Reply: &protocol.Reply{ID: uuid.NewV7(), Question: answered.ID, Options: []int64{0}}},
	})
	assert.True(t, s.open(open.ID))
	assert.False(t, s.open(answered.ID))
	assert.Equal(t, []uuid.UUID{p, answered.ID}, s.keptIDs())
}
