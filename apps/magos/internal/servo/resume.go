package servo

import (
	"context"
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
	// crashLoopText ends a run at its maxQuickResumes-th quick resume of a cut
	// turn.
	crashLoopText = "Magos restarted this session 3 times within a minute each, and stopped it"
	// quickResume is the longest time between two resumes of a run that
	// count as quick, and maxQuickResumes the count of quick resumes of a cut
	// turn at which the run does not resume.
	quickResume     = 60 * time.Second
	maxQuickResumes = 3
)

// resumption is what the adapter of a harness gets at a resume, from the
// state of its run.
type resumption struct {
	calls []*questionCall // the calls with an open question, with the replies that the state holds
	text  string          // the first message, and "" for none
	ids   []uuid.UUID     // the ids of the texts and of the questions in text
}

// resumeLoaded resumes each run of servo.db, each in a goroutine of its own,
// whose ctx is the ctx of the session. The first welcome calls it, under
// s.mu.
func (s *servo) resumeLoaded(ctx context.Context) {
	for _, ses := range s.loaded {
		sctx, stop := context.WithCancelCause(ctx)
		ses.stop = stop
		s.running.Go(func() {
			defer stop(nil)
			s.resume(sctx, ses)
		})
	}
	s.loaded = nil
}

// resume runs the session ses again from its run, as a restart cut its
// harness. A run whose stop the Servo took ends as a stop ends it. A cut turn
// that resumes quickly for the maxQuickResumes-th time ends as failed. A run
// whose harness has no session of its own yet starts again as at its start.
// Else the harness resumes its session in the folder of the session, which
// must exist, with the first message and the open calls of resumeOf. #143
// can call it too, for a harness that ends while the Servo runs.
func (s *servo) resume(ctx context.Context, ses *session) {
	m := ses.run.start
	re, end, ok := s.prepareResume(ses)
	switch {
	case !ok:
		return
	case end != nil:
		s.emit(m.Session, end)
		return
	case re != nil:
		if err := s.checkFolder(m); err != nil {
			s.emit(m.Session, failed(err.Error()))
			return
		}
	}
	s.runHarness(ctx, ses, m, re)
}

// prepareResume takes the steps of the resume of ses that change its run,
// under s.mu, and saves the row. It gives the end of a run that does not
// resume, and else the resumption of its harness session: nil for the
// script, which resumes from its step, and for a harness that starts again.
// It reports false when the session ended already, or when a write failed.
// It empties the inbox: the texts and the replies in it are in the state.
// After it decides whether the turn was cut, it ends the wait inside the
// turn: the new process of the harness waits for a user message.
func (s *servo) prepareResume(ses *session) (*resumption, protocol.EventBody, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed || ses.ended {
		return nil, nil, false
	}
	rn := &ses.run
	st := &rn.state
	if st.Stopped {
		if st.Idle && !st.hasOpen() {
			return nil, protocol.Ended{Outcome: protocol.EndingDone}, true
		}
		return nil, protocol.Ended{Outcome: protocol.EndingCancelled, Text: "stopped"}, true
	}
	save := false
	cut := st.cut()
	if cut {
		// A cut turn: a crash loop has one.
		now := time.Now().UnixMilli()
		if now-rn.resume < quickResume.Milliseconds() {
			rn.quick++
		} else {
			rn.quick = 1
		}
		if rn.quick >= maxQuickResumes {
			return nil, failed(crashLoopText), true
		}
		rn.resume, save = now, true
	}
	if st.Asking {
		// The new process waits for a user message, not inside a turn: a run
		// that waited inside its turn is idle now. A message of the resume
		// makes it busy again.
		st.Idle, st.Asking, save = !cut, false, true
	}
	var re *resumption
	ses.inbox = nil
	switch {
	case rn.start.Harness == "script":
	case st.Own:
		re = resumeOf(*st)
	default:
		// The harness starts again with its prompt, and then the sends that
		// it kept. Claude Code refuses a --session-id that an old process
		// can have made.
		for _, t := range st.Texts {
			if t.ID != rn.start.ID {
				ses.inbox = append(ses.inbox, protocol.Send{ID: t.ID, Session: rn.start.Session, Text: t.Text})
			}
		}
		if len(ses.inbox) > 0 {
			select {
			case ses.got <- struct{}{}:
			default:
				// A signal of a forward waits already.
			}
		}
		if hid := startHid(rn.start, uuid.NewV7()); hid != "" {
			rn.hid, save = hid, true
		}
	}
	if save {
		if err := s.store.saveRun(*rn); err != nil {
			s.fail(err)
			return nil, nil, false
		}
	}
	return re, nil, true
}

// killOld stops the process group of the harness of r that a killed Servo
// left, as a harness is stopped: SIGTERM, and SIGKILL termWait later. It
// stops it only when the process r.pid has the start time of the record:
// another one took the id of a process that ended. The group is no child of
// this Servo, so killOld checks with signal 0 until it is gone, and returns
// then, or termWait after the SIGKILL with a warning: a process in
// uninterruptible sleep, a zombie that no process reaps on Linux, or a new
// group with the same id can stay, and the start of the Servo goes on.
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
	what := fmt.Sprintf("the old harness %d of the session %v", r.pid, r.start.Session)
	log.Printf("[INFO] stop %s", what)
	g := newGroupStop(func(sig syscall.Signal) error { return signalGroup(r.pid, sig) }, what, s.termWait)
	defer g.timer.Stop()
	tick := time.NewTicker(s.goneWait)
	defer tick.Stop()
	// On macOS signal 0 fails for a group of a zombie alone: it runs no more.
	for syscall.Kill(-r.pid, 0) == nil {
		select {
		case <-g.timer.C:
			if g.next == 0 {
				log.Printf("[WARN] %s is there %v after its SIGKILL: its run resumes", what, s.termWait)
				return
			}
			g.send()
			if g.next == 0 {
				g.timer.Reset(s.termWait)
			}
		case <-tick.C:
		}
	}
}

// resumeOf gives the resumption of the state st. Its first message starts
// with cutTurnText when the restart cut the turn, as st.cut says.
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
	if st.cut() {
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
