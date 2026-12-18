package servo

import (
	"fmt"
	"log"
	"strings"
	"syscall"
	"time"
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
	// goneWait is the pause between two checks that the old group of a run
	// is gone.
	goneWait = 10 * time.Millisecond
)

// resumption is what the adapter of a harness gets at a resume, from the
// state of its run.
type resumption struct {
	calls []*questionCall // the calls with an open question, with the replies that the state holds
	text  string          // the first message, and "" for none
	ids   []uuid.UUID     // the ids of the texts and of the questions in text
}

// killOld stops the process group of the harness of r that a killed Servo
// left, as a harness is stopped: SIGTERM, and SIGKILL termWait later. It
// stops it only when the process r.pid has the start time of the record:
// another one took the id of a process that ended. The group is no child of
// this Servo, so killOld checks with signal 0 until it is gone, and returns
// then.
func (s *servo) killOld(r run) {
	if r.pid <= 0 || r.since == "" {
		return
	}
	since, err := procStart(r.pid)
	if err != nil {
		log.Printf("[WARN] session %v: %v", r.start.Session, err)
		return
	}
	if since != r.since {
		return
	}
	g := newGroupStop(func(sig syscall.Signal) error { return signalGroup(r.pid, sig) },
		fmt.Sprintf("the old harness %d of the session %v", r.pid, r.start.Session), s.termWait)
	defer g.timer.Stop()
	tick := time.NewTicker(goneWait)
	defer tick.Stop()
	// On macOS signal 0 fails for a group of a zombie alone: it runs no more.
	for syscall.Kill(-r.pid, 0) == nil {
		select {
		case <-g.timer.C:
			g.send()
		case <-tick.C:
		}
	}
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
