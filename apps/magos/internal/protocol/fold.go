package protocol

import (
	"slices"
	"strings"
	"uuid"
)

// Folder folds the entries of the log into an overview, in place. Its zero
// value is an empty overview. The Swift function fold has the same rules, in
// the same order; the case files in packages/protocol/cases prove it.
type Folder struct {
	overview Overview
	index    map[uuid.UUID]int // the place of each session in overview.Sessions
}

// Add applies one entry of the log to the overview.
func (f *Folder) Add(e LogEntry) {
	switch b := e.Body.(type) {
	case Dispatched:
		if e.Session == nil {
			return
		}
		if f.index == nil {
			f.index = map[uuid.UUID]int{}
		}
		f.index[*e.Session] = len(f.overview.Sessions)
		f.overview.Sessions = append(f.overview.Sessions, Session{
			ID: *e.Session, Servo: b.Servo, Harness: b.Harness,
			Status: StatusStarting, Connected: true,
			Title: firstLine(b.Prompt), StartedAt: e.At, Workspace: b.Workspace,
			Agent: b.Agent, Project: b.Project, Connector: b.Connector,
			Repository: b.Repository, Task: b.Task, Step: b.Step,
		})
	case ServoLost, ServoConnected:
		// Connected tells whether the Servo of the session is connected now,
		// for each session of that Servo, also one that has ended.
		_, connected := e.Body.(ServoConnected)
		if e.Servo != nil {
			for i := range f.overview.Sessions {
				if f.overview.Sessions[i].Servo == *e.Servo {
					f.overview.Sessions[i].Connected = connected
				}
			}
		}
	default:
		if e.Session == nil {
			return
		}
		if i, ok := f.index[*e.Session]; ok {
			foldSession(&f.overview.Sessions[i], e.Body, e.At)
		}
	}
}

// Session finds a session by its id, and gives a copy of it: Add moves its
// questions in place.
func (f *Folder) Session(id uuid.UUID) (Session, bool) {
	i, ok := f.index[id]
	if !ok {
		return Session{}, false
	}
	s := f.overview.Sessions[i]
	s.Questions = slices.Clone(s.Questions)
	return s, true
}

// Sessions gives the sessions of the overview, not a copy: the caller only
// reads them, and only until the next Add.
func (f *Folder) Sessions() []Session {
	return f.overview.Sessions
}

// Copy gives a deep copy of the overview: the list of sessions, and the list of
// questions of each. Add replaces the pointers of a session and never writes
// through them, so they are shared.
func (f *Folder) Copy() Overview {
	sessions := slices.Clone(f.overview.Sessions)
	for i := range sessions {
		sessions[i].Questions = slices.Clone(sessions[i].Questions)
	}
	return Overview{Sessions: sessions}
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
		s.Questions = append(s.Questions, b)
		s.Status = StatusWaiting
	case Answered:
		s.Questions = slices.DeleteFunc(s.Questions, func(q Question) bool { return q.ID == b.Question })
		if len(s.Questions) == 0 {
			s.Status = StatusWorking
		}
	case TurnEnded:
		s.Status = StatusWaiting
	case Sent:
		if len(s.Questions) == 0 {
			s.Status = StatusWorking
		}
		// A message of the person wakes a paused session, and one of a step
		// wakes nobody: the pause of the task holds.
		if b.Step == nil {
			s.Paused = nil
		}
	case TaskNamed:
		s.Title = b.Name
	case TaskPaused:
		s.TaskPaused = new(true)
	case TaskContinued:
		s.TaskPaused = nil
	case Paused:
		s.Paused = new(true)
	case Continued:
		s.Paused = nil
	case Ended:
		// An ended session takes no answer, so its questions close. A lost
		// session keeps them: its run can resume and take the answer (#14).
		s.Status = Status(b.Outcome)
		s.Questions = nil
		s.EndedAt = &at
		s.Paused = nil
	case SessionLost:
		s.Status = StatusLost
		s.EndedAt = &at
	}
}

// firstLine gives the text with each \n and \r at its start dropped, up to
// its next \n or \r, cut to 100 runes: a \r ends a line in a menu item and a
// notification too. The Swift fold cuts at the same place: it counts Unicode
// scalars, and a rune is one.
func firstLine(s string) string {
	s = strings.TrimLeft(s, "\r\n")
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	n := 0
	for i := range s {
		if n == 100 {
			return s[:i]
		}
		n++
	}
	return s
}
