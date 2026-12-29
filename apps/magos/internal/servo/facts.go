package servo

import (
	"cmp"
	"slices"
	"strings"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// factKind names a kind of fact. The names are a stored contract: a later
// build adds a kind and never changes one.
type factKind string

const (
	kindText      factKind = "text"      // the prompt, or a send that the Servo took
	kindReply     factKind = "reply"     // a reply that the Servo took
	kindStop      factKind = "stop"      // a stop that the Servo took
	kindWrote     factKind = "wrote"     // an adapter wrote a message or an answer to the harness
	kindQuestion  factKind = "question"  // the harness asked
	kindWithdrawn factKind = "withdrawn" // Claude Code took its call back
	kindTurnEnded factKind = "turnEnded" // the harness ended its turn
	kindActive    factKind = "active"    // another event of the harness while the turn is idle
	kindResume    factKind = "resume"    // the Servo resumes the run
)

// fact is one row of the journal of a run: what happened, and nothing of what
// it means. Its JSON is the column fact of the table facts.
type fact struct {
	Kind     factKind           `json:"kind"`
	ID       uuid.UUID          `json:"id,omitzero"`       // text: the id of the start or of the send
	Text     string             `json:"text,omitzero"`     // text: the words
	Reply    *protocol.Reply    `json:"reply,omitzero"`    // reply
	Question *protocol.Question `json:"question,omitzero"` // question
	InTurn   bool               `json:"inTurn,omitzero"`   // question: the turn waits inside itself for the reply
	IDs      []uuid.UUID        `json:"ids,omitzero"`      // wrote and withdrawn: the ids of the texts and of the questions
}

// known reports whether f is a fact that this build can apply: its kind is
// known, and it has the field that its kind needs. A text with a nil id is
// valid: the id is only a key to match a wrote. So is a wrote or a withdrawn
// with no ids.
func (f fact) known() bool {
	switch f.Kind {
	case kindReply:
		return f.Reply != nil
	case kindQuestion:
		return f.Question != nil
	case kindText, kindStop, kindWrote, kindWithdrawn, kindTurnEnded, kindActive, kindResume:
		return true
	}
	return false
}

// turn is what the harness of a run does.
type turn int

const (
	turnIdle    turn = iota // the harness waits for a message
	turnRunning             // a turn runs
	turnWaiting             // a turn runs, and waits inside itself for the reply to a question
)

// textItem is a text of the person that the harness can still lack.
type textItem struct {
	seq   int64     // the seq of its fact
	id    uuid.UUID // the id of the start or of the send
	text  string
	wrote bool // the text went to the harness
}

// questionItem is a question that is open, or whose answer the harness has not
// read.
type questionItem struct {
	seq      int64 // the seq of its fact
	question protocol.Question
	reply    *protocol.Reply // nil while the question is open
	replySeq int64           // the seq of the fact of its reply
	wrote    bool            // the answer went to the harness
}

// factState is the state of a run that its facts give. Only apply changes it.
type factState struct {
	turn    turn
	waits   []uuid.UUID // the questions that the turn waits on, while it waits
	texts   []textItem
	asked   []questionItem
	stopSeq int64 // the seq of the stop, and 0 for none
}

// apply changes the state by the fact f, which has the seq seq.
func (s *factState) apply(seq int64, f fact) {
	switch f.Kind {
	case kindText:
		s.texts = append(s.texts, textItem{seq: seq, id: f.ID, text: f.Text})
	case kindReply:
		if f.Reply == nil {
			return
		}
		if i := slices.IndexFunc(s.asked, func(q questionItem) bool { return q.question.ID == f.Reply.Question && q.reply == nil }); i >= 0 {
			s.asked[i].reply, s.asked[i].replySeq = f.Reply, seq
		}
	case kindStop:
		s.stopSeq = seq
	case kindWrote:
		s.wrote(f.IDs)
	case kindQuestion:
		if f.Question == nil {
			return
		}
		s.dropRead()
		s.asked = append(s.asked, questionItem{seq: seq, question: *f.Question})
		if f.InTurn {
			s.turn = turnWaiting
			s.waits = append(s.waits, f.Question.ID)
		} else {
			s.turn = turnRunning
		}
	case kindWithdrawn:
		s.asked = slices.DeleteFunc(s.asked, func(q questionItem) bool { return slices.Contains(f.IDs, q.question.ID) })
		s.waits = slices.DeleteFunc(s.waits, func(id uuid.UUID) bool { return slices.Contains(f.IDs, id) })
		if s.turn == turnWaiting && len(s.waits) == 0 {
			s.turn = turnRunning
		}
	case kindTurnEnded:
		s.dropRead()
		s.turn, s.waits = turnIdle, nil
	case kindActive:
		s.turn = turnRunning
	case kindResume:
		if s.turn == turnWaiting {
			s.turn = turnIdle
		}
		s.waits = nil
		for i := range s.texts {
			s.texts[i].wrote = false
		}
		for i := range s.asked {
			s.asked[i].wrote = false
		}
	}
}

// wrote marks each unwritten text and each unwritten answer of ids as written.
// It also changes turn and waits: a marked item starts a turn from idle, and an
// answer that is written ends its wait.
func (s *factState) wrote(ids []uuid.UUID) {
	marked := false
	for i := range s.texts {
		if t := &s.texts[i]; !t.wrote && slices.Contains(ids, t.id) {
			t.wrote, marked = true, true
		}
	}
	for i := range s.asked {
		if q := &s.asked[i]; !q.wrote && q.reply != nil && slices.Contains(ids, q.question.ID) {
			q.wrote, marked = true, true
		}
	}
	switch s.turn {
	case turnIdle:
		if marked {
			s.turn = turnRunning
		}
	case turnWaiting:
		s.waits = slices.DeleteFunc(s.waits, func(id uuid.UUID) bool {
			return slices.Contains(ids, id) && !s.open(id)
		})
		if len(s.waits) == 0 {
			s.turn = turnRunning
		}
	case turnRunning:
		// A turn that runs stays running.
	}
}

// dropRead drops the texts and the answers that were written: the harness read
// them.
func (s *factState) dropRead() {
	s.texts = slices.DeleteFunc(s.texts, func(t textItem) bool { return t.wrote })
	s.asked = slices.DeleteFunc(s.asked, func(q questionItem) bool { return q.wrote && q.reply != nil })
}

// cut reports whether a restart cuts a turn of the run.
func (s *factState) cut() bool {
	return s.turn == turnRunning
}

// waitsForPerson reports whether the run waits for the person: no turn runs,
// no question is open, and no text or answer is unwritten.
func (s *factState) waitsForPerson() bool {
	return s.turn == turnIdle && !s.hasOpen() &&
		!slices.ContainsFunc(s.asked, func(q questionItem) bool { return !q.wrote }) &&
		!slices.ContainsFunc(s.texts, func(t textItem) bool { return !t.wrote })
}

// hasOpen reports whether a question has no reply.
func (s *factState) hasOpen() bool {
	return slices.ContainsFunc(s.asked, func(q questionItem) bool { return q.reply == nil })
}

// open reports whether the question q has no reply.
func (s *factState) open(q uuid.UUID) bool {
	return slices.ContainsFunc(s.asked, func(i questionItem) bool { return i.question.ID == q && i.reply == nil })
}

// keptIDs gives the ids of each text and of each question with a reply.
func (s *factState) keptIDs() []uuid.UUID {
	var ids []uuid.UUID
	for _, t := range s.texts {
		ids = append(ids, t.id)
	}
	for _, q := range s.asked {
		if q.reply != nil {
			ids = append(ids, q.question.ID)
		}
	}
	return ids
}

// keep gives, in order, the seq of each fact that the state needs to be
// folded again after a turn ended: each text, each question and its reply, and
// the stop.
func (s *factState) keep() []int64 {
	var seqs []int64
	for _, t := range s.texts {
		seqs = append(seqs, t.seq)
	}
	for _, q := range s.asked {
		seqs = append(seqs, q.seq)
		if q.reply != nil {
			seqs = append(seqs, q.replySeq)
		}
	}
	if s.stopSeq > 0 {
		seqs = append(seqs, s.stopSeq)
	}
	slices.Sort(seqs)
	return seqs
}

// stopEnd gives the end of a run whose stop the Servo took: done when the run
// waits for the person, else cancelled.
func (s *factState) stopEnd() protocol.Ended {
	if s.waitsForPerson() {
		return protocol.Ended{Outcome: protocol.EndingDone}
	}
	return protocol.Ended{Outcome: protocol.EndingCancelled, Text: "stopped"}
}

// resumption gives the resumption of the state, as a restart or a pause, which
// why tells, left it. Its first message starts with cutTurnText or
// pausedTurnText when a turn was cut. Then, after sentText or
// sentWhilePausedText, come the texts of the person that the harness can lack, in the
// order of their seq: each text, and the answer of each call whose questions
// all have their replies, at its last reply. The parts are joined with a blank
// line. A call with an open question stays open, and stillOpenText
// ends a message that is not empty then.
func (s *factState) resumption(why resumeCause) *resumption {
	type text struct {
		seq  int64
		text string
		ids  []uuid.UUID
	}
	texts := make([]text, 0, len(s.texts)+len(s.asked))
	for _, t := range s.texts {
		texts = append(texts, text{t.seq, t.text, []uuid.UUID{t.id}})
	}
	re := &resumption{}
	for _, call := range s.calls() {
		if len(call.replies) < len(call.ids) {
			re.calls = append(re.calls, call)
			continue
		}
		texts = append(texts, text{call.order, answerText(call), call.ids})
	}
	slices.SortStableFunc(texts, func(a, b text) int { return cmp.Compare(a.seq, b.seq) })
	parts := make([]string, 0, len(texts)+2)
	cut, sent := cutTurnText, sentText
	if why == afterPause {
		cut, sent = pausedTurnText, sentWhilePausedText
	}
	if s.cut() {
		parts = append(parts, cut)
	}
	if len(texts) > 0 {
		parts = append(parts, sent)
	}
	for _, t := range texts {
		parts = append(parts, t.text)
		re.ids = append(re.ids, t.ids...)
	}
	if len(parts) > 0 && len(re.calls) > 0 {
		parts = append(parts, stillOpenText)
	}
	re.text = strings.Join(parts, "\n\n")
	return re
}

// calls gives the calls of the questions, by their call ids, in the order of
// their first question.
func (s *factState) calls() []*questionCall {
	var calls []*questionCall
	byID := map[string]*questionCall{}
	for _, q := range s.asked {
		id := ""
		if q.question.CallID != nil {
			id = *q.question.CallID
		}
		call := byID[id]
		if call == nil {
			call = &questionCall{replies: map[uuid.UUID]protocol.Reply{}}
			byID[id] = call
			calls = append(calls, call)
		}
		call.questions = append(call.questions, askedOfQuestion(q.question))
		call.ids = append(call.ids, q.question.ID)
		if q.reply != nil {
			call.replies[q.question.ID] = *q.reply
			call.order = max(call.order, q.replySeq)
		}
	}
	return calls
}
