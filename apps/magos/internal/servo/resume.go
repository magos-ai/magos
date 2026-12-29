package servo

import (
	"context"
	"fmt"
	"log"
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
	// sentText comes before the texts of the person and of the steps in the first
	// message of a resume.
	sentText = "Before the restart these messages came for you. Some of them can be in your history already:"
	// stillOpenText ends the first message of a resume while a question of the
	// session is open: the harness lost the call that waited for its answer.
	stillOpenText = "A question that you asked the person is still open, and its answer comes later as a message. " +
		"Do not ask it again, and do not choose the answer yourself: do only work that does not need it, or end your turn."
	// crashLoopText ends a run at its maxQuickResumes-th quick resume of a cut
	// turn.
	crashLoopText = "Magos restarted this session 3 times within a minute each, and stopped it"
	// quickResume is the longest time between two resumes of a run that
	// count as quick, and maxQuickResumes the count of quick resumes of a cut
	// turn at which the run does not resume.
	quickResume     = 60 * time.Second
	maxQuickResumes = 3
)

// resumeCause is why a run resumes.
type resumeCause int

const (
	afterRestart resumeCause = iota // the Servo started again
	afterPause                      // the person went on after a pause
)

// resumption is what the adapter of a harness gets at a resume, from the
// state of its run.
type resumption struct {
	calls []*questionCall // the calls with an open question, with the replies that the state holds
	text  string          // the first message, and "" for none
	ids   []uuid.UUID     // the ids of the texts and of the questions in text
}

// resumeLoaded resumes each run of servo.db that is not paused. The first welcome calls it,
// under s.mu, so it decides each resume before the read loop forwards a
// message that the core held while the Servo was down. The harness of each
// run that resumes runs in a goroutine of its own, whose ctx is the ctx of
// the session.
func (s *servo) resumeLoaded(ctx context.Context) {
	for _, ses := range s.loaded {
		if ses.run.paused {
			continue
		}
		re, ok := s.prepareResume(ses, afterRestart)
		if !ok {
			continue
		}
		s.launch(ctx, ses, func(sctx context.Context) { s.resume(sctx, ses, re) })
	}
	s.loaded = nil
}

// resume runs the harness of the session ses again, from the resumption re
// that prepareResume gave. A harness session resumes in the folder of the
// session, which must exist.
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

// prepareResume decides the resume of ses as a restart or a pause, which why
// tells, cut its harness. A run whose stop the Servo took ends as stopEnd
// says, and a cut turn that a restart resumes quickly for the
// maxQuickResumes-th time ends as failed: prepareResume numbers the Ended. Else it records the resume fact with the
// row of the run, which holds the count of quick resumes and a new harness
// id, and gives the resumption of the harness session of the run: nil for
// the script, which resumes from its step, and for a harness that has no
// session of its own yet, which starts again as at its start, with the texts
// of the run but its prompt in the inbox. It reports false when the run does
// not resume: it ended already or now, or a write failed. It empties the
// inbox: the texts and the replies in it are in the state. The caller holds
// s.mu.
func (s *servo) prepareResume(ses *session, why resumeCause) (*resumption, bool) {
	if s.failed || ses.ended {
		return nil, false
	}
	rn := &ses.run
	st := &rn.state
	sid := rn.start.Session
	if st.stopSeq > 0 {
		s.number(sid, st.stopEnd())
		return nil, false
	}
	if why == afterRestart && st.cut() {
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
	if rn.start.Harness != "script" && !rn.own {
		// Claude Code refuses a --session-id that an old process can have
		// made.
		if hid := startHid(rn.start, uuid.NewV7()); hid != "" {
			rn.hid = hid
		}
	}
	ses.dirty = true
	if !s.record(ses, fact{Kind: kindResume}) {
		return nil, false
	}
	ses.inbox = nil
	switch {
	case rn.start.Harness == "script":
		return nil, true
	case rn.own:
		return st.resumption(why), true
	}
	// The harness starts again with its prompt, and then the texts that the
	// run keeps.
	for _, t := range st.texts {
		if t.id != rn.start.ID {
			ses.inbox = append(ses.inbox, protocol.Send{ID: t.id, Session: sid, Text: t.text})
		}
	}
	if len(ses.inbox) > 0 {
		select {
		case ses.got <- struct{}{}:
		default:
			// A signal of a forward waits already.
		}
	}
	return nil, true
}

// killOld stops the processes of the session of r that a killed Servo left, as
// a harness is stopped: SIGTERM, and SIGKILL termWait later. It stops the
// group of the harness only when the process r.pid has the start time of the
// record: another one took the id of a process that ended. The mark of the
// session tells the others (signalMarked), also when the harness ended or has
// no record. They are no children of this Servo, so killOld checks with
// signal 0 until they are gone, and returns then, or termWait after the
// SIGKILL with a warning: a process in uninterruptible sleep, a zombie that no
// process reaps on Linux, or a new group with the same id can stay, and the
// start of the Servo goes on.
func (s *servo) killOld(r run) {
	sid := r.start.Session
	pgid, what := 0, fmt.Sprintf("the old processes of the session %v", sid)
	if r.pid > 0 && r.since != "" {
		since, err := procStart(r.pid)
		if err != nil {
			log.Printf("[WARN] session %v: %v", sid, err)
		} else if since == r.since {
			pgid, what = r.pid, fmt.Sprintf("the old harness %d of the session %v", r.pid, sid)
		}
	}
	groups := &sessionGroups{harness: pgid, sid: sid}
	if !oldRuns(groups) {
		return
	}
	log.Printf("[INFO] stop %s", what)
	g := newGroupStop(groups.signal, what, s.termWait)
	defer g.timer.Stop()
	tick := time.NewTicker(s.goneWait)
	defer tick.Stop()
	for oldRuns(groups) {
		select {
		case <-g.timer.C:
			if g.next == 0 {
				log.Printf("[WARN] %s: a process is there %v after its SIGKILL: its run resumes", what, s.termWait)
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

// oldRuns reports whether a process of the groups g of a session is there. On macOS signal 0
// fails for a group of a zombie alone: it runs no more.
func oldRuns(g *sessionGroups) bool {
	if g.harness > 0 && syscall.Kill(-g.harness, 0) == nil {
		return true
	}
	n, err := g.signalMarked(0)
	if err != nil {
		log.Printf("[WARN] session %v: %v", g.sid, err)
	}
	return n > 0
}
