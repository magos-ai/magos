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
	// anytime is true for a harness that takes a send at any time: each one
	// but the script of the tests.
	anytime bool
	// idle is true while the last event of the session, past each Taken, is
	// a TurnEnded, and no send or reply came after it.
	idle bool
	// open holds the ids of the open questions of the session.
	open map[uuid.UUID]bool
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
// logs it, and skips an id that this process has seen. Else it emits taken
// for the session of the forward, and then hands the forward on: a start
// makes the session and runs its harness in a goroutine, a stop stops the
// session, and a send or a reply goes to the session when the session waits
// for it. The goroutine that reads calls forward, so forward never waits for
// a session.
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
	s.number(sid, protocol.Taken{Command: id})
	switch m := m.(type) {
	case protocol.Start:
		sctx, stop := context.WithCancelCause(ctx)
		ses = &session{anytime: m.Harness != "script", open: map[uuid.UUID]bool{}, got: make(chan struct{}, 1), stop: stop}
		s.sessions[sid] = ses
		s.running.Go(func() {
			defer stop(nil)
			s.runHarness(sctx, sid, ses, m)
		})
	case protocol.Stop:
		ses.stop(errStopped)
	default:
		if !ses.awaits(m) {
			log.Printf("[INFO] %s %v changes nothing: the session %v does not wait for it", kind, id, sid)
			return
		}
		ses.inbox = append(ses.inbox, m)
		switch m := m.(type) {
		case protocol.Send:
			ses.idle = false
		case protocol.Reply:
			// A reply after a turn ends starts work too: Codex ends its turn
			// after a question.
			delete(ses.open, m.Question)
			ses.idle = false
		}
		select {
		case ses.got <- struct{}{}:
		default:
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
	return ses.idle && len(ses.open) == 0
}

// follow keeps the session in step with body, an event of it that gets its
// number. The caller holds s.mu.
func (ses *session) follow(body protocol.EventBody) {
	switch b := body.(type) {
	case protocol.Taken:
	case protocol.Ended:
		ses.ended, ses.idle = true, false
		clear(ses.open)
	case protocol.TurnEnded:
		ses.idle = true
	case protocol.Question:
		ses.open[b.ID] = true
		ses.idle = false
	default:
		ses.idle = false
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
		return ses.anytime || ses.idle
	case protocol.Reply:
		return ses.open[m.Question]
	}
	return false
}

// runHarness runs the harness of the session sid until the session ends. ctx
// ends at a stop of the session, with the cause errStopped, and when the
// Servo stops.
func (s *servo) runHarness(ctx context.Context, sid uuid.UUID, ses *session, m protocol.Start) {
	switch {
	case m.Harness == "claude":
		s.runProcess(ctx, ses, m, &claudeHarness{calls: map[string]*askCall{}})
		return
	case m.Harness == "codex":
		s.runProcess(ctx, ses, m, newCodexHarness())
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

// failed is the end of a session that failed, with why.
func failed(why string) protocol.Ended {
	return protocol.Ended{Outcome: protocol.EndingFailed, Text: why}
}
