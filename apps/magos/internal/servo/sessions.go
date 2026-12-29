package servo

import (
	"context"
	"errors"
	"fmt"
	"log"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// session is one session of the Servo. Its fields change under s.mu.
type session struct {
	// ended is true once the Ended of the session has a number: a hello
	// lists only the sessions that have not ended.
	ended bool
	// dropped is true once a welcome of another core dropped the run of the
	// session: its events get no number.
	dropped bool
	// anytime is true for a harness that takes a send at any time: each one
	// but the script of the tests.
	anytime bool
	// run is the run of the session, whose row and facts servo.db keeps.
	// Only record and number change its state, by its facts.
	run run
	// dirty is true when the row of the run changed since its last write:
	// the next write of the run writes the row too.
	dirty bool
	// inbox holds the sends and the replies that the harness has not taken,
	// in order.
	inbox []protocol.Message
	// got gets a signal when inbox gets a message. It holds one, so the
	// goroutine that reads never waits for the session.
	got chan struct{}
	// stop ends the context of the session with errStopped or errPaused.
	stop context.CancelCauseFunc
	// done closes when the last runner of the session ended, and its harness
	// with it: the next runner waits for it.
	done chan struct{}
}

// errStopped is the cause that ends the context of a session at a stop.
var errStopped = errors.New("stopped")

// newSession gives the session of the run r, with no runner yet.
func newSession(r run) *session {
	done := make(chan struct{})
	close(done)
	return &session{
		anytime: r.start.Harness != "script", run: r, got: make(chan struct{}, 1), stop: func(error) {}, done: done,
	}
}

// launch runs the runner f of ses in a goroutine of its own, with the context
// of the session, which ctx ends too. The last runner of ses must have ended.
// The caller holds s.mu.
func (s *servo) launch(ctx context.Context, ses *session, f func(context.Context)) {
	sctx, stop := context.WithCancelCause(ctx)
	done := make(chan struct{})
	ses.stop, ses.done = stop, done
	s.running.Go(func() {
		defer close(done)
		defer stop(nil)
		f(sctx)
	})
}

// forward takes a forward of the core: a start, a send, a reply, a stop, a
// pause or a continue. It logs it, and skips an id that this process has
// seen. Else it numbers taken for it with its fact, so both go to servo.db in
// one transaction: the text of a start or of a send, a reply or a stop. A
// send or a reply that the session does not wait for gets its taken alone.
// Once the taken is stored, it hands the forward on: a start runs the harness
// of its session in a goroutine, a stop stops the session, a pause ends its
// harness, and a send or a reply goes to the session. A paused run goes on at
// a continue, a send of the person or a stop, and keeps a reply and the message of
// a step until then. The goroutine
// that reads calls forward, so forward never waits for a session.
func (s *servo) forward(ctx context.Context, m protocol.Message) {
	kind, id, sid := idsOf(m)
	log.Printf("[INFO] got %s %v", kind, id)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seen[id] {
		return
	}
	s.seen[id] = true
	ses := s.sessions[sid]
	if _, start := m.(protocol.Start); !start && ses == nil {
		log.Printf("[WARN] skipped: %s %v: this Servo holds no session %v", kind, id, sid)
		return
	}
	taken := protocol.Taken{Command: id}
	switch m := m.(type) {
	case protocol.Start:
		ses = newSession(newRun(m))
		ses.dirty = true
		s.sessions[sid] = ses
		if !s.number(sid, taken, fact{Kind: kindText, ID: m.ID, Text: m.Prompt}) {
			return
		}
		s.launch(ctx, ses, func(sctx context.Context) { s.runHarness(sctx, ses, m, nil) })
	case protocol.Stop:
		paused := ses.wake()
		if !s.number(sid, taken, fact{Kind: kindStop}) {
			return
		}
		ses.stop(errStopped)
		if paused {
			s.goOn(ctx, ses)
		}
	case protocol.Pause:
		paused := ses.pause()
		if s.number(sid, taken) && paused {
			ses.stop(errPaused)
		}
	case protocol.Continue:
		paused := ses.wake()
		if s.number(sid, taken) && paused {
			s.goOn(ctx, ses)
		}
	default:
		s.hand(ctx, ses, m)
	}
}

// idsOf gives the kind of the forward m for the log, its id and its session.
func idsOf(m protocol.Message) (kind string, id, sid uuid.UUID) {
	switch m := m.(type) {
	case protocol.Start:
		return "start", m.ID, m.Session
	case protocol.Send:
		return "send", m.ID, m.Session
	case protocol.Reply:
		return "reply", m.ID, m.Session
	case protocol.Stop:
		return "stop", m.ID, m.Session
	case protocol.Pause:
		return "pause", m.ID, m.Session
	case protocol.Continue:
		return "continue", m.ID, m.Session
	}
	return "", id, sid
}

// hand takes the send or the reply m to ses, as forward says. The caller holds
// s.mu.
func (s *servo) hand(ctx context.Context, ses *session, m protocol.Message) {
	kind, id, sid := idsOf(m)
	taken := protocol.Taken{Command: id}
	if !ses.awaits(m) {
		s.number(sid, taken)
		log.Printf("[INFO] %s %v changes nothing: the session %v does not wait for it", kind, id, sid)
		return
	}
	var f fact
	woken := false
	switch m := m.(type) {
	case protocol.Send:
		// A message of a step wakes nobody: the pause of the person holds.
		woken = m.Step == nil && ses.wake()
		f = fact{Kind: kindText, ID: m.ID, Text: m.Text}
	case protocol.Reply:
		f = fact{Kind: kindReply, Reply: &m}
	}
	if !s.number(sid, taken, f) {
		return
	}
	if woken {
		s.goOn(ctx, ses)
	}
	if woken || ses.run.paused {
		// The harness gets it from the state of the run when it resumes.
		return
	}
	ses.inbox = append(ses.inbox, m)
	select {
	case ses.got <- struct{}{}:
	default:
		// A signal waits already: the loop takes each message at it.
	}
}

// take gives the messages of the inbox of ses, in order, and empties it.
func (s *servo) take(ses *session) []protocol.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	in := ses.inbox
	ses.inbox = nil
	return in
}

// waitsForPerson reports whether the run of ses waits for the person.
func (s *servo) waitsForPerson(ses *session) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return ses.run.state.waitsForPerson()
}

// awaits reports whether the session takes m: a send when its harness takes
// one at any time or the run waits for the person, and the reply to an open
// question. The caller holds s.mu.
func (ses *session) awaits(m protocol.Message) bool {
	if ses.ended {
		return false
	}
	switch m := m.(type) {
	case protocol.Send:
		return ses.anytime || ses.run.state.waitsForPerson()
	case protocol.Reply:
		return ses.run.state.open(m.Question)
	}
	return false
}

// record changes the state of the run of ses by the facts fs, and stores
// them with the row of the run when it changed, in one transaction. It
// records nothing after a failed write, as servo.db stays at its last commit
// then, nor for a session that ended, whose row is gone: a welcome of another
// core ends the sessions that it drops too. A write that fails stops the
// Servo. record reports whether the facts are in servo.db. The caller holds
// s.mu.
func (s *servo) record(ses *session, fs ...fact) bool {
	if s.failed || ses == nil || ses.ended {
		return false
	}
	rw := runWrite{sid: ses.run.start.Session}
	s.put(&rw, ses, fs...)
	if len(rw.facts) == 0 && rw.row == nil {
		return true
	}
	if err := s.store.saveRun(rw); err != nil {
		s.fail(err)
		return false
	}
	ses.dirty = false
	return true
}

// put applies each fact of fs to the state of the run of ses with the next
// seq, and adds it to rw, with the row of the run when it changed. A
// turnEnded trims the earlier facts that the state no longer needs. The
// caller holds s.mu.
func (s *servo) put(rw *runWrite, ses *session, fs ...fact) {
	for _, f := range fs {
		s.factSeq++
		ses.run.state.apply(s.factSeq, f)
		rw.facts = append(rw.facts, storedFact{seq: s.factSeq, fact: f})
		if f.Kind == kindTurnEnded {
			rw.trim, rw.keep = s.factSeq, ses.run.state.keep()
		}
	}
	if ses.dirty {
		rw.row = &ses.run
	}
}

// factOf gives the fact of body, an event of the session ses: a question, a
// turnEnded, or active for another event while no turn runs. It reports
// false for a Taken, an Ended, and another event while a turn runs, which
// give no fact.
func factOf(ses *session, body protocol.EventBody) (fact, bool) {
	switch b := body.(type) {
	case protocol.Taken, protocol.Ended:
		return fact{}, false
	case protocol.Question:
		return fact{Kind: kindQuestion, Question: &b, InTurn: asksInTurn(ses.run.start)}, true
	case protocol.TurnEnded:
		return fact{Kind: kindTurnEnded}, true
	}
	return fact{Kind: kindActive}, ses.run.state.turn == turnIdle
}

// runHarness runs the harness of the session m starts until it ends. re is
// nil at a start, and else the resume of the harness session of the run; the
// script resumes from the step of its run. ctx ends at a stop of the
// session, with the cause errStopped, and when the Servo stops.
func (s *servo) runHarness(ctx context.Context, ses *session, m protocol.Start, re *resumption) {
	sid := m.Session
	switch {
	case m.Harness == "claude":
		s.runProcess(ctx, ses, &claudeHarness{calls: map[string]*askCall{}, start: m, self: s.self, core: s.cfg.Core}, re)
		return
	case m.Harness == "codex":
		s.runProcess(ctx, ses, newCodexHarness(), re)
		return
	case !s.cfg.Script || m.Harness != "script":
		s.emit(sid, failed(fmt.Sprintf("this Servo has no harness %q", m.Harness)))
		return
	}
	steps, err := parseScript(m.Prompt)
	if err != nil {
		s.emit(sid, failed("the prompt is not a script: "+err.Error()))
		return
	}
	s.script(ctx, sid, ses, steps)
}

// stopped reports whether the session sid must end, as its ctx has ended. At
// a stop it emits Ended{cancelled, "stopped"} first. When the Servo stops it
// emits nothing, as the session ends with the process.
func (s *servo) stopped(ctx context.Context, sid uuid.UUID) bool {
	if ctx.Err() == nil {
		return false
	}
	if errors.Is(context.Cause(ctx), errStopped) {
		s.emit(sid, protocol.Ended{Outcome: protocol.EndingCancelled, Text: "stopped"})
	}
	return true
}

// newRun gives the run that the start m makes, with the id of the session as
// the id of startHid. Its first fact, the text of the prompt, goes with the
// taken of m.
func newRun(m protocol.Start) run {
	return run{start: m, hid: startHid(m, m.Session)}
}

// leads reports whether m starts the agent of a task: its first session, which
// gives the task its id.
func leads(m protocol.Start) bool { return m.Task != nil && *m.Task == m.Session }

// isStep reports whether m starts a step that the agent of its task gives. A
// start of an older core names no task, and is neither.
func isStep(m protocol.Start) bool { return m.Task != nil && *m.Task != m.Session }

// failed is the end of a session that failed, with why.
func failed(why string) protocol.Ended {
	return protocol.Ended{Outcome: protocol.EndingFailed, Text: why}
}
