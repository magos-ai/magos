package servo

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"slices"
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

// resumeLoaded resumes each run of servo.db. The first welcome calls it,
// under s.mu, so it decides each resume before the read loop forwards a
// message that the core held while the Servo was down. The harness of each
// run that resumes runs in a goroutine of its own, whose ctx is the ctx of
// the session.
func (s *servo) resumeLoaded(ctx context.Context) {
	for _, ses := range s.loaded {
		re, ok := s.prepareResume(ses)
		if !ok {
			continue
		}
		sctx, stop := context.WithCancelCause(ctx)
		ses.stop = stop
		s.running.Go(func() {
			defer stop(nil)
			s.resume(sctx, ses, re)
		})
	}
	s.loaded = nil
}

// resume runs the harness of the session ses again, from the resumption re
// that prepareResume gave. A harness session resumes in the folder of the
// session, which must exist. #143 can call prepareResume and resume too, for
// a harness that ends while the Servo runs.
func (s *servo) resume(ctx context.Context, ses *session, re *resumption) {
	m := ses.run.start
	if re != nil {
		if err := s.checkFolder(m); err != nil {
			s.emit(m.Session, failed(err.Error()))
			return
		}
	}
	s.runHarness(ctx, ses, m, re)
}

// prepareResume decides the resume of ses as a restart cut its harness, and
// saves the row of its run. A run whose stop the Servo took ends as a stop
// ends it, and a cut turn that resumes quickly for the maxQuickResumes-th
// time ends as failed: prepareResume numbers the Ended. Else it gives the
// resumption of the harness session of the run: nil for the script, which
// resumes from its step, and for a harness that has no session of its own
// yet, which starts again as at its start. It reports false when the run
// does not resume: it ended already or now, or a write failed. It empties
// the inbox: the texts and the replies in it are in the state. The new
// process of the harness waits for a user message, not inside a turn: no
// question waits any more. The run is busy when the resume writes a message
// to the harness, and else idle when its turn waited on a question. The
// caller holds s.mu.
func (s *servo) prepareResume(ses *session) (*resumption, bool) {
	if s.failed || ses.ended {
		return nil, false
	}
	rn := &ses.run
	st := &rn.state
	sid := rn.start.Session
	if st.Stopped {
		end := protocol.Ended{Outcome: protocol.EndingCancelled, Text: "stopped"}
		if st.Idle && !st.hasOpen() {
			end = protocol.Ended{Outcome: protocol.EndingDone}
		}
		s.number(sid, end)
		return nil, false
	}
	if st.cut() {
		// A cut turn: a crash loop has one.
		now := time.Now().UnixMilli()
		if now-rn.resume < quickResume.Milliseconds() {
			rn.quick++
		} else {
			rn.quick = 1
		}
		if rn.quick >= maxQuickResumes {
			s.number(sid, failed(crashLoopText))
			return nil, false
		}
		rn.resume = now
	}
	var re *resumption
	// The new process gets a message: the prompt of a start again, or the
	// first message of a resume when it has one. The script gets none.
	writes := rn.start.Harness != "script"
	ses.inbox = nil
	switch {
	case rn.start.Harness == "script":
	case st.Own:
		re = resumeOf(*st)
		writes = re.text != ""
	default:
		// The harness starts again with its prompt, and then the sends that
		// it kept. Claude Code refuses a --session-id that an old process
		// can have made.
		for _, t := range st.Texts {
			if t.ID != rn.start.ID {
				ses.inbox = append(ses.inbox, protocol.Send{ID: t.ID, Session: sid, Text: t.Text})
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
			rn.hid = hid
		}
	}
	if writes {
		st.Idle = false
	} else if st.waits() {
		st.Idle = true
	}
	st.endWaits()
	if err := s.store.saveRun(*rn); err != nil {
		s.fail(err)
		return nil, false
	}
	return re, true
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

// resumeOf gives the resumption of the state st, as a restart left it. Its
// first message starts with cutTurnText when the restart cut the turn, as
// st.cut says. Then, after sentText, come the texts of the person that the
// harness can lack, in the order in which they came: each text of st, and
// the answer of each call whose questions all have their replies, at its
// last reply. The parts are joined with a blank line. A call with an open
// question stays open.
func resumeOf(st runState) *resumption {
	type text struct {
		order int
		text  string
		ids   []uuid.UUID
	}
	texts := make([]text, 0, len(st.Texts)+len(st.Asked))
	for _, t := range st.Texts {
		texts = append(texts, text{t.Order, t.Text, []uuid.UUID{t.ID}})
	}
	re := &resumption{}
	for _, call := range callsOf(st.Asked) {
		if len(call.replies) < len(call.ids) {
			re.calls = append(re.calls, call)
			continue
		}
		texts = append(texts, text{int(call.order), answerText(call), call.ids})
	}
	slices.SortStableFunc(texts, func(a, b text) int { return cmp.Compare(a.order, b.order) })
	parts := make([]string, 0, len(texts)+2)
	if st.cut() {
		parts = append(parts, cutTurnText)
	}
	if len(texts) > 0 {
		parts = append(parts, sentText)
	}
	for _, t := range texts {
		parts = append(parts, t.text)
		re.ids = append(re.ids, t.ids...)
	}
	re.text = strings.Join(parts, "\n\n")
	return re
}

// callsOf gives the calls of entries, by the call ids of their questions, in
// order, each with the replies of its entries and the order number of its
// last reply.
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
			call.order = max(call.order, int64(e.Order))
		}
	}
	return calls
}
