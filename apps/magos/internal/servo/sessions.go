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
	// run is the run of the session, whose row servo.db keeps. Its state is
	// idle while the session waits for the person: after a TurnEnded, past
	// each Taken, while no send came after it and the harness started no
	// work; and after a resume that writes no message to a run that waited
	// inside its turn, whose last event is then its Question, until a
	// message or an event makes the session busy.
	run run
	// inbox holds the sends and the replies that the harness has not taken,
	// in order.
	inbox []protocol.Message
	// got gets a signal when inbox gets a message. It holds one, so the
	// goroutine that reads never waits for the session.
	got chan struct{}
	// stop ends the context of the session with errStopped.
	stop context.CancelCauseFunc
}

// errStopped is the cause that ends the context of a session at a stop.
var errStopped = errors.New("stopped")

// forward takes a forward of the core: a start, a send, a reply or a stop. It
// logs it, and skips an id that this process has seen. Else it changes the
// session first, and then emits taken for it, so the taken and the new state
// of the run go to servo.db in one transaction. Once the taken is stored, it
// hands the forward on: a start runs the harness of its session in a
// goroutine, a stop stops the session, and a send or a reply goes to the
// session when the session waits for it. The goroutine that reads calls
// forward, so forward never waits for a session.
func (s *servo) forward(ctx context.Context, m protocol.Message) {
	var kind string
	var id, sid uuid.UUID
	switch m := m.(type) {
	case protocol.Start:
		kind, id, sid = "start", m.ID, m.Session
	case protocol.Send:
		kind, id, sid = "send", m.ID, m.Session
	case protocol.Reply:
		kind, id, sid = "reply", m.ID, m.Session
	case protocol.Stop:
		kind, id, sid = "stop", m.ID, m.Session
	}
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
		sctx, stop := context.WithCancelCause(ctx)
		ses = &session{anytime: m.Harness != "script", run: newRun(m), got: make(chan struct{}, 1), stop: stop}
		s.sessions[sid] = ses
		if !s.number(sid, taken) {
			return
		}
		s.running.Go(func() {
			defer stop(nil)
			s.runHarness(sctx, ses, m, nil)
		})
	case protocol.Stop:
		ses.run.state.Stopped = true
		if !s.number(sid, taken) {
			return
		}
		ses.stop(errStopped)
	default:
		if !ses.awaits(m) {
			s.number(sid, taken)
			log.Printf("[INFO] %s %v changes nothing: the session %v does not wait for it", kind, id, sid)
			return
		}
		st := &ses.run.state
		switch m := m.(type) {
		case protocol.Send:
			st.Idle = false
			st.Texts = append(st.Texts, keptText{ID: m.ID, Text: m.Text, Order: st.next()})
		case protocol.Reply:
			e := st.openEntry(m.Question)
			e.Reply, e.Order = &m, st.next()
		}
		if !s.number(sid, taken) {
			return
		}
		ses.inbox = append(ses.inbox, m)
		select {
		case ses.got <- struct{}{}:
		default:
			// A signal waits already: the loop takes each message at it.
		}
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

// waitsForPerson reports whether ses waits for the person after a turn:
// idle, with no open question.
func (s *servo) waitsForPerson(ses *session) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return ses.run.state.Idle && !ses.run.state.hasOpen()
}

// follow keeps the session in step with body, an event of it that gets its
// number. A TurnEnded drops each text, and each answered question, that went
// to the harness: the turn read them. A Question drops them too, before it
// opens: the turn that asked read them, so a resume sends only the texts
// after it. The turn waits for the question of a harness that asksInTurn,
// until a TurnEnded. The caller holds s.mu.
func (ses *session) follow(body protocol.EventBody) {
	st := &ses.run.state
	switch b := body.(type) {
	case protocol.Taken:
	case protocol.Ended:
		ses.ended, st.Idle = true, false
	case protocol.TurnEnded:
		st.Idle = true
		st.endWaits()
		st.dropWritten()
	case protocol.Question:
		st.dropWritten()
		st.Asked = append(st.Asked, askedEntry{Question: b, Waits: asksInTurn(ses.run.start)})
		st.Idle = false
	default:
		st.Idle = false
	}
}

// awaits reports whether the session takes m: a send when its harness takes
// one at any time or after a TurnEnded, and the reply to an open question.
// The caller holds s.mu.
func (ses *session) awaits(m protocol.Message) bool {
	if ses.ended {
		return false
	}
	switch m := m.(type) {
	case protocol.Send:
		return ses.anytime || ses.run.state.Idle
	case protocol.Reply:
		return ses.run.state.openEntry(m.Question) != nil
	}
	return false
}

// runHarness runs the harness of the session m starts until it ends. re is
// nil at a start, and else the resume of the harness session of the run; the
// script resumes from the step of its state. ctx ends at a stop of the
// session, with the cause errStopped, and when the Servo stops.
func (s *servo) runHarness(ctx context.Context, ses *session, m protocol.Start, re *resumption) {
	sid := m.Session
	switch {
	case m.Harness == "claude":
		s.runProcess(ctx, ses, &claudeHarness{calls: map[string]*askCall{}}, re)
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

// newRun gives the run that the start m makes: the prompt is its first text,
// and the id of the session is the id of startHid.
func newRun(m protocol.Start) run {
	return run{start: m, hid: startHid(m, m.Session), state: runState{Texts: []keptText{{ID: m.ID, Text: m.Prompt}}}}
}

// failed is the end of a session that failed, with why.
func failed(why string) protocol.Ended {
	return protocol.Ended{Outcome: protocol.EndingFailed, Text: why}
}
