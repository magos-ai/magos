package protocol

import (
	"slices"
	"strings"
)

// Fold applies one entry of the log to an overview and returns the result.
// It does not change o. The Swift function fold has the same rules, in the
// same order; the case files in packages/protocol/cases prove it.
func Fold(o Overview, e LogEntry) Overview {
	if d, ok := e.Body.(Dispatched); ok {
		if e.Session == nil {
			return o
		}
		o.Sessions = append(slices.Clone(o.Sessions), Session{
			ID: *e.Session, Servo: d.Servo, Harness: d.Harness,
			Status: StatusStarting, Connected: true,
			Title: firstLine(d.Prompt), StartedAt: e.At,
		})
		return o
	}

	o.Sessions = slices.Clone(o.Sessions)
	switch e.Body.(type) {
	case ServoLost, ServoConnected:
		// Connected tells whether the Servo of the session is connected now,
		// for each session of that Servo, also one that has ended.
		_, connected := e.Body.(ServoConnected)
		if e.Servo != nil {
			for i := range o.Sessions {
				if o.Sessions[i].Servo == *e.Servo {
					o.Sessions[i].Connected = connected
				}
			}
		}
	default:
		if e.Session == nil {
			return o
		}
		i := slices.IndexFunc(o.Sessions, func(s Session) bool { return s.ID == *e.Session })
		if i >= 0 {
			foldSession(&o.Sessions[i], e.Body, e.At)
		}
	}
	return o
}

// foldSession applies the body of an entry, made at at, to one session.
func foldSession(s *Session, body EventBody, at int64) {
	switch b := body.(type) {
	case Started:
		s.Status = StatusWorking
		s.Model = &b.Model
	case AgentText:
		step := firstLine(b.Text)
		s.LastStep = &step
	case ToolCall:
		step := b.Name
		if b.Arg != "" {
			step += " " + b.Arg
		}
		step = firstLine(step)
		s.LastStep = &step
	case Question:
		s.Questions = append(slices.Clone(s.Questions), b)
		s.Status = StatusWaiting
	case Answered:
		s.Questions = slices.DeleteFunc(slices.Clone(s.Questions), func(q Question) bool {
			return q.ID == b.Question
		})
		if len(s.Questions) == 0 {
			s.Status = StatusWorking
		}
	case TurnEnded:
		s.Status = StatusWaiting
	case Sent:
		if len(s.Questions) == 0 {
			s.Status = StatusWorking
		}
	case Ended:
		// An ended session takes no answer, so its questions close. A lost
		// session keeps them: its run can resume and take the answer (#14).
		s.Status = Status(b.Outcome)
		s.Questions = nil
		s.EndedAt = &at
	case SessionLost:
		s.Status = StatusLost
		s.EndedAt = &at
	}
}

// firstLine gives the text with each \n at its start dropped, up to its next
// \n, cut to 100 runes. The Swift fold cuts at the same place: it counts
// Unicode scalars, and a rune is one.
func firstLine(s string) string {
	s = strings.TrimLeft(s, "\n")
	s, _, _ = strings.Cut(s, "\n")
	if r := []rune(s); len(r) > 100 {
		s = string(r[:100])
	}
	return s
}
