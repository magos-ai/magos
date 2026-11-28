package servo

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"unicode/utf8"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// session is one session of the Servo. Its fields change under s.mu.
type session struct {
	// ended is true once the Ended of the session has a number: a hello
	// lists only the sessions that have not ended.
	ended bool
	// waits is the TurnEnded or the Question after which the session waits
	// for a forward: a send, or the reply to that question. It is nil while
	// the session waits for none.
	waits protocol.EventBody
	// got gets a signal when the forward that the session waits for comes. It
	// holds one, so the goroutine that reads never waits for the session.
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
	s.log.Printf("got %s %v", kind, id)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seen[id] {
		return
	}
	s.seen[id] = true
	ses := s.sessions[sid]
	if _, start := m.(protocol.Start); !start && ses == nil {
		s.log.Printf("skipped: %s %v: this Servo holds no session %v", kind, id, sid)
		return
	}
	s.number(sid, protocol.Taken{Command: id})
	switch m := m.(type) {
	case protocol.Start:
		ctx, stop := context.WithCancelCause(ctx)
		ses = &session{got: make(chan struct{}, 1), stop: stop}
		s.sessions[sid] = ses
		s.running.Go(func() {
			defer stop(nil)
			s.runHarness(ctx, sid, ses, m)
		})
	case protocol.Stop:
		ses.stop(errStopped)
	default:
		if !ses.awaits(m) {
			s.log.Printf("%s %v changes nothing: the session %v does not wait for it", kind, id, sid)
			return
		}
		ses.waits = nil
		ses.got <- struct{}{}
	}
}

// follow keeps the session in step with body, an event of it that gets its
// number. The caller holds s.mu.
func (ses *session) follow(body protocol.EventBody) {
	switch body.(type) {
	case protocol.Ended:
		ses.ended, ses.waits = true, nil
	case protocol.TurnEnded, protocol.Question:
		ses.waits = body
	}
}

// awaits reports whether the session waits for m: a send after a TurnEnded,
// or the reply to its Question. The caller holds s.mu.
func (ses *session) awaits(m protocol.Message) bool {
	switch w := ses.waits.(type) {
	case protocol.TurnEnded:
		_, ok := m.(protocol.Send)
		return ok
	case protocol.Question:
		r, ok := m.(protocol.Reply)
		return ok && r.Question == w.ID
	}
	return false
}

// runHarness runs the harness of the session sid until the session ends. ctx
// ends at a stop of the session, with the cause errStopped, and when the
// Servo stops.
func (s *servo) runHarness(ctx context.Context, sid uuid.UUID, ses *session, m protocol.Start) {
	if !s.cfg.Script || m.Harness != "script" {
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

// markBytes is the length of the longest mark of a cut as JSON: its \n takes
// two bytes there, and its count has at most the digits of math.MaxInt.
var markBytes = len(mark(math.MaxInt)) + 1

// mark ends a text that a cut of n bytes made.
func mark(n int) string { return fmt.Sprintf("\n[magos: cut %d bytes]", n) }

// fit makes body fit in a message. When body is longer than
// protocol.MaxBodyBytes as JSON, which the core measures in the same way, fit
// cuts the longest of its texts, then the next one, until it fits: the text
// of AgentText, the arg and the input of ToolCall, the output of ToolResult,
// and the text of Question and of Ended. The ids, the options and the other
// fields stay. fit reports false when no cut makes the body fit.
func fit(body protocol.EventBody) (protocol.EventBody, bool) {
	switch b := body.(type) {
	case protocol.AgentText:
		return fitTexts(&b, &b.Text)
	case protocol.ToolCall:
		return fitTexts(&b, &b.Arg, &b.Input)
	case protocol.ToolResult:
		return fitTexts(&b, &b.Output)
	case protocol.Question:
		return fitTexts(&b, &b.Text)
	case protocol.Ended:
		return fitTexts(&b, &b.Text)
	}
	return fitTexts(&body)
}

// fitTexts cuts texts, which are fields of *body, the longest first, until
// *body fits.
func fitTexts[T protocol.EventBody](body *T, texts ...*string) (protocol.EventBody, bool) {
	slices.SortStableFunc(texts, func(a, b *string) int { return cmp.Compare(len(*b), len(*a)) })
	for i := 0; ; i++ {
		raw, err := protocol.Marshal(*body)
		if err != nil {
			return *body, false
		}
		over := len(raw) - protocol.MaxBodyBytes
		if over <= 0 {
			return *body, true
		}
		if i == len(texts) {
			return *body, false
		}
		*texts[i] = cut(*texts[i], over)
	}
}

// cut cuts the end of s at a UTF-8 border, so that s with its mark is at least
// over bytes shorter as JSON: each byte that it cuts is a byte of JSON or
// more, and the mark is at most markBytes.
func cut(s string, over int) string {
	k := max(len(s)-over-markBytes, 0)
	for k > 0 && !utf8.RuneStart(s[k]) {
		k--
	}
	return s[:k] + mark(len(s)-k)
}
