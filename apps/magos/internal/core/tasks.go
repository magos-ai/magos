package core

import (
	"strings"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// stepOf checks the task and the name of the step of a dispatch. A dispatch
// that names a task gets the place, the repository and the Servo of that task,
// or the reason to refuse it. The caller holds c.mu.
func (c *core) stepOf(d protocol.Dispatch) (protocol.Dispatch, string) {
	if d.Step != nil {
		name, why := cleanText(*d.Step, 100, "name of the step")
		if why != "" {
			return d, why
		}
		d.Step = nil
		if name != "" {
			d.Step = &name
		}
	}
	if d.Task == nil {
		return d, ""
	}
	steps, why := c.taskSteps(*d.Task)
	if why != "" {
		return d, why
	}
	first := steps[0]
	switch {
	case first.TaskPaused != nil:
		return d, "the task is paused"
	case differs(d.Workspace, first.Workspace), differs(d.Project, first.Project):
		return d, "the task is in another place"
	case differs(d.Connector, first.Connector),
		d.Repository != nil && (first.Repository == nil || !strings.EqualFold(*d.Repository, *first.Repository)):
		return d, "the task works on another repository"
	case differs(d.Servo, &first.Servo):
		return d, "the files of the task are on another Servo"
	}
	d.Workspace, d.Project, d.Servo = first.Workspace, first.Project, &first.Servo
	d.Connector, d.Repository = first.Connector, first.Repository
	return d, ""
}

// differs reports whether a dispatch names a value that is not the value of its
// task.
func differs[T comparable](named, of *T) bool {
	return named != nil && (of == nil || *named != *of)
}

// taskSteps gives the sessions of a task in the order of their starts, the
// first one with the id of the task, or the reason why there is no such task.
// The caller holds c.mu.
func (c *core) taskSteps(task uuid.UUID) ([]protocol.Session, string) {
	first, ok := c.fold.Session(task)
	switch {
	case !ok, first.Task != nil && *first.Task != task:
		return nil, "the task does not exist"
	case first.Task == nil:
		return nil, "the task is from an older build"
	}
	var steps []protocol.Session
	for _, s := range c.fold.Sessions() {
		if s.Task != nil && *s.Task == task {
			steps = append(steps, s)
		}
	}
	return steps, ""
}

// pauseTask pauses a task, and each step of it that has not ended and is not
// paused. A message wakes one step of a paused task, so a second pause can find
// a step to pause: its entry then holds the id of the command, for a resend.
// The caller holds c.mu.
func (c *core) pauseTask(k *conn, m protocol.PauseTask) error {
	if done, err := c.repeated(k, m.ID); err != nil || done {
		return err
	}
	steps, why := c.taskSteps(m.Task)
	if why != "" {
		k.send(refused(m.ID, why))
		return nil
	}
	var es []protocol.LogEntry
	command := m.ID
	if steps[0].TaskPaused == nil {
		es = append(es, protocol.LogEntry{At: now(), Session: &m.Task, Body: protocol.TaskPaused{Command: command}})
		command = uuid.NewV7()
	}
	for _, s := range steps {
		if ended(s.Status) || s.Paused != nil {
			continue
		}
		if sc := c.servos[s.Servo]; sc != nil && !sc.tasks {
			k.send(refused(m.ID, updateServo))
			return nil
		}
		es = append(es, protocol.LogEntry{At: now(), Servo: &s.Servo, Session: &s.ID, Body: protocol.Paused{Command: command}})
		command = uuid.NewV7()
	}
	return c.changeTask(k, m.ID, es)
}

// continueTask lets a paused task go on, with each paused step of it. The
// caller holds c.mu.
func (c *core) continueTask(k *conn, m protocol.ContinueTask) error {
	if done, err := c.repeated(k, m.ID); err != nil || done {
		return err
	}
	steps, why := c.taskSteps(m.Task)
	if why != "" {
		k.send(refused(m.ID, why))
		return nil
	}
	var es []protocol.LogEntry
	if steps[0].TaskPaused != nil {
		es = append(es, protocol.LogEntry{At: now(), Session: &m.Task, Body: protocol.TaskContinued{Command: m.ID}})
		for _, s := range steps {
			if s.Paused != nil {
				es = append(es, protocol.LogEntry{At: now(), Servo: &s.Servo, Session: &s.ID,
					Body: protocol.Continued{Command: uuid.NewV7()}})
			}
		}
	}
	return c.changeTask(k, m.ID, es)
}

// changeTask stores the entries of the command id, a pause or a way on, all or
// none, and gives them to the Servos. With no entry, the task is in that state
// already. The caller holds c.mu.
func (c *core) changeTask(k *conn, id uuid.UUID, es []protocol.LogEntry) error {
	if len(es) == 0 {
		k.send(protocol.CommandResult{ID: id, Outcome: protocol.OutcomeAlreadyDone})
		return nil
	}
	es, err := c.addEntries(es)
	if err != nil {
		return err
	}
	k.send(protocol.CommandResult{ID: id, Outcome: protocol.OutcomeDone})
	first, _ := c.fold.Session(*es[0].Session)
	if sc := c.servos[first.Servo]; sc != nil && sc.tasks {
		_, tasks := c.pausedOf(first.Servo)
		sc.send(protocol.PausedTasks{Tasks: tasks})
	}
	for _, e := range es {
		if e.Servo != nil {
			c.forward(e)
		}
	}
	return nil
}

// pausedOf gives the paused sessions of a Servo that have not ended, and its
// paused tasks. None is an empty list, never nil. The caller holds c.mu.
func (c *core) pausedOf(servo uuid.UUID) (sessions, tasks []uuid.UUID) {
	sessions, tasks = []uuid.UUID{}, []uuid.UUID{}
	for _, s := range c.fold.Sessions() {
		if s.Servo != servo {
			continue
		}
		if s.Paused != nil {
			sessions = append(sessions, s.ID)
		}
		if s.TaskPaused != nil {
			tasks = append(tasks, s.ID)
		}
	}
	return sessions, tasks
}
