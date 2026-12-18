package servo

import (
	"strings"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

const (
	// cutTurnText starts the first message of a resume whose restart cut a
	// turn.
	cutTurnText = "Magos restarted this session, and your last turn was cut. Before you do a step again, check what you " +
		"already did, such as a commit, a push, a pull request or a comment. Then go on with the task."
	// sentText comes before the texts of the person in the first message of a
	// resume.
	sentText = "Before the restart the person sent these messages. Some of them can be in your history already:"
)

// resumption is what the adapter of a harness gets at a resume, from the
// state of its run.
type resumption struct {
	calls []*questionCall // the calls with an open question, with the replies that the state holds
	text  string          // the first message, and "" for none
	ids   []uuid.UUID     // the ids of the texts and of the questions in text
}

// resumeOf gives the resumption of the state st. Its first message starts
// with cutTurnText when the session is not idle and has no open question.
// Then, after sentText, come the texts of the person that the harness can
// lack: each text of st, and the answer of each call whose questions all have
// their replies. The parts are joined with a blank line. A call with an open
// question stays open.
func resumeOf(st runState) *resumption {
	re := &resumption{}
	var texts []string
	for _, t := range st.Texts {
		texts = append(texts, t.Text)
		re.ids = append(re.ids, t.ID)
	}
	for _, call := range callsOf(st.Asked) {
		if len(call.replies) < len(call.ids) {
			re.calls = append(re.calls, call)
			continue
		}
		texts = append(texts, answerText(call))
		re.ids = append(re.ids, call.ids...)
	}
	var parts []string
	if !st.Idle && !st.hasOpen() {
		parts = append(parts, cutTurnText)
	}
	if len(texts) > 0 {
		parts = append(append(parts, sentText), texts...)
	}
	re.text = strings.Join(parts, "\n\n")
	return re
}

// callsOf gives the calls of entries, by the call ids of their questions, in
// order, each with the replies of its entries.
func callsOf(entries []askedEntry) []*questionCall {
	var calls []*questionCall
	byID := map[string]*questionCall{}
	for _, e := range entries {
		id := ""
		if e.Question.CallID != nil {
			id = *e.Question.CallID
		}
		call := byID[id]
		if call == nil {
			call = &questionCall{replies: map[uuid.UUID]protocol.Reply{}}
			byID[id] = call
			calls = append(calls, call)
		}
		call.questions = append(call.questions, askedOfQuestion(e.Question))
		call.ids = append(call.ids, e.Question.ID)
		if e.Reply != nil {
			call.replies[e.Question.ID] = *e.Reply
		}
	}
	return calls
}
