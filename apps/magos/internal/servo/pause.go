package servo

import (
	"context"
	"errors"
	"uuid"
)

const (
	// pausedTurnText starts the first message after a pause that cut a turn.
	pausedTurnText = "The person paused this session, and your last turn was cut. Files can have changed since then. Before you " +
		"do a step again, check what you already did, such as a commit, a push, a pull request or a comment. Then go on with the task."
	// sentWhilePausedText comes before the texts of the person and of the steps
	// in the first message after a pause.
	sentWhilePausedText = "These messages came for you. Some of them can be in your history already:"
)

// errPaused is the cause that ends the context of a session at a pause. Its
// harness ends with no event, as when the Servo stops, and the run stays.
var errPaused = errors.New("paused")

// pauseEach pauses the runs of the sessions sids that a welcome gives. The core
// can name a session that this Servo does not hold, or that ended here. The
// caller holds s.mu.
func (s *servo) pauseEach(sids []uuid.UUID) {
	for _, sid := range sids {
		ses := s.sessions[sid]
		if ses == nil || ses.ended || !ses.pause() {
			continue
		}
		if !s.record(ses) {
			return
		}
		ses.stop(errPaused)
	}
}

// pause marks the run of ses as paused, and reports whether it was not. A run
// whose stop the Servo took ends, so it gets no mark. The next write of the run
// stores the mark. The caller holds s.mu.
func (ses *session) pause() bool {
	if ses.run.paused || ses.run.state.stopSeq > 0 {
		return false
	}
	ses.run.paused, ses.dirty = true, true
	return true
}

// wake takes the mark of a pause from the run of ses, and reports whether it
// had one. The next write of the run stores it. The caller holds s.mu.
func (ses *session) wake() bool {
	if !ses.run.paused {
		return false
	}
	ses.run.paused, ses.dirty = false, true
	return true
}

// goOn resumes the run of ses after a pause, once the harness that the pause
// ends is gone: a run never has two. A pause that comes in that wait wins, and
// a stop then ends the run as prepareResume does. The caller holds s.mu.
func (s *servo) goOn(ctx context.Context, ses *session) {
	last, done := ses.done, make(chan struct{})
	ses.done = done
	s.running.Go(func() {
		defer close(done)
		<-last
		s.mu.Lock()
		if ses.run.paused || ctx.Err() != nil {
			s.mu.Unlock()
			return
		}
		re, ok := s.prepareResume(ses, afterPause)
		sctx, stop := context.WithCancelCause(ctx)
		defer stop(nil)
		ses.stop = stop
		s.mu.Unlock()
		if ok {
			s.resume(sctx, ses, re)
		}
	})
}
