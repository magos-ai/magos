package protocol

import "slices"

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
			foldSession(&o.Sessions[i], e.Body)
		}
	}
	return o
}

// foldSession applies the body of an entry to one session.
func foldSession(s *Session, body EventBody) {
	switch b := body.(type) {
	case Started:
		s.Status = StatusWorking
	case AgentText:
		s.LastStep = &b.Text
	case ToolCall:
		step := b.Name
		if b.Arg != "" {
			step += " " + b.Arg
		}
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
		s.Status = Status(b.Outcome)
	case SessionLost:
		s.Status = StatusLost
	}
}
