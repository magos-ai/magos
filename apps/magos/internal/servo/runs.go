package servo

import (
	"slices"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// runState is the state of a run that a resume needs. Its JSON is the
// column state of the table runs.
type runState struct {
	Own     bool         `json:"own"`     // the harness has its own session
	Idle    bool         `json:"idle"`    // the session waits for the person after a turn
	Stopped bool         `json:"stopped"` // a stop was taken
	Asking  bool         `json:"asking"`  // a Question came after the last TurnEnded: the harness waits inside its turn
	Asked   []askedEntry `json:"asked"`   // each question that is open, or whose reply is not read yet
	Texts   []keptText   `json:"texts"`   // the prompt and the sends that a turn has not read
	Step    int          `json:"step"`    // the script of the tests: the next step
}

// askedEntry is a question that the Servo emitted, with the reply that it
// took for it, if any.
type askedEntry struct {
	Question protocol.Question `json:"question"`
	Reply    *protocol.Reply   `json:"reply,omitzero"` // nil while the question is open
	Wrote    bool              `json:"wrote"`          // the answer went to the harness
}

// keptText is a text of the person that the harness can still lack.
type keptText struct {
	ID    uuid.UUID `json:"id"` // the id of the start or of the send
	Text  string    `json:"text"`
	Wrote bool      `json:"wrote"` // the text went to the harness
}

// run is one row of the table runs.
type run struct {
	start  protocol.Start // the start that made the run
	hid    string         // the session id of Claude Code, the thread id of Codex
	state  runState
	pid    int    // the process id of the harness, and 0 before its start
	since  string // the start time of the process pid, as procStart gives it
	quick  int    // the count of quick resumes
	resume int64  // the time of the last resume, in Unix ms
}

// openEntry gives the entry of the question q while it has no reply, and nil
// when there is none.
func (st *runState) openEntry(q uuid.UUID) *askedEntry {
	for i := range st.Asked {
		if e := &st.Asked[i]; e.Question.ID == q && e.Reply == nil {
			return e
		}
	}
	return nil
}

// hasOpen reports whether a question has no reply.
func (st *runState) hasOpen() bool {
	return slices.ContainsFunc(st.Asked, func(e askedEntry) bool { return e.Reply == nil })
}

// cut reports whether a restart cuts the turn of the run: the session is not
// idle, and its harness does not wait inside its turn for the reply to an
// open question. A question of Claude Code waits so. A question of Codex
// ends its turn, so a send after it starts a turn that a restart cuts.
func (st *runState) cut() bool {
	return !st.Idle && (!st.Asking || !st.hasOpen())
}

// markWrote marks as written each text and each question whose id match
// takes, and reports whether it marked any. With answered, a question counts
// only when it has a reply.
func (st *runState) markWrote(match func(uuid.UUID) bool, answered bool) bool {
	changed := false
	for i := range st.Texts {
		if t := &st.Texts[i]; !t.Wrote && match(t.ID) {
			t.Wrote, changed = true, true
		}
	}
	for i := range st.Asked {
		if e := &st.Asked[i]; !e.Wrote && (!answered || e.Reply != nil) && match(e.Question.ID) {
			e.Wrote, changed = true, true
		}
	}
	return changed
}

// dropWritten drops each text, and each answered question, that went to the
// harness.
func (st *runState) dropWritten() {
	st.Texts = slices.DeleteFunc(st.Texts, func(t keptText) bool { return t.Wrote })
	st.Asked = slices.DeleteFunc(st.Asked, func(e askedEntry) bool { return e.Reply != nil && e.Wrote })
}
