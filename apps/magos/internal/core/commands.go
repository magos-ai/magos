package core

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// updateServo refuses what a Servo of an older build cannot do.
const updateServo = "update the Servo"

// command runs a command of a client: a dispatch, a send, an answer, a cancel,
// or a pause or a way on of a task. It reports false for a message that is none of them. The whole
// command runs under c.mu, so the commands run one at a time, and the first
// answer to a question wins.
func (c *core) command(k *conn, m protocol.Message) bool {
	var id uuid.UUID
	switch m := m.(type) {
	case protocol.Dispatch:
		id = m.ID
	case protocol.Send:
		id = m.ID
	case protocol.Answer:
		id = m.ID
	case protocol.Cancel:
		id = m.ID
	case protocol.PauseTask:
		id = m.ID
	case protocol.ContinueTask:
		id = m.ID
	default:
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var err error
	switch m := m.(type) {
	case protocol.PauseTask:
		err = c.pauseTask(k, m)
	case protocol.ContinueTask:
		err = c.continueTask(k, m)
	default:
		err = c.run(k, id, m)
	}
	if err != nil {
		// The client sends the command again when it connects again.
		k.logClose(fmt.Errorf("run the command %v: %w", id, err))
		k.close()
	}
	return true
}

// run runs command m, whose id is id, and sends the client its result. A
// command that the log holds is not run again. A refused command stores
// nothing, so the same id can be done later. run returns an error of the
// store, and then the client gets no result. The caller holds c.mu.
func (c *core) run(k *conn, id uuid.UUID, m protocol.Message) error {
	if done, err := c.repeated(k, id); err != nil || done {
		return err
	}
	if a, ok := m.(protocol.Answer); ok {
		answered, err := c.store.answered(a.Question)
		if err != nil {
			return err
		}
		if answered {
			k.send(protocol.CommandResult{ID: id, Outcome: protocol.OutcomeAlreadyAnswered})
			return nil
		}
	}
	e, why, err := c.check(m)
	if err != nil {
		return err
	}
	if why == "" {
		// The checks above ran under c.mu, so a unique index drops e only when
		// another writer stored a conflicting entry in the log first. Then the
		// client gets no result, and its resend gets the outcome of that entry.
		var added bool
		e, added, err = c.addEntry(e)
		switch {
		case errors.Is(err, errTooLong):
			why = "the message is too long"
		case err != nil:
			return err
		case !added:
			return errors.New("a unique index of the log dropped its entry")
		}
	}
	if why != "" {
		k.send(refused(id, why))
		return nil
	}
	switch e.Body.(type) {
	case protocol.Dispatched:
		c.stopAt("afterDispatch")
	case protocol.Answered:
		c.stopAt("afterAnswer")
	}
	k.send(result(id, protocol.OutcomeDone, e))
	c.forward(e)
	return nil
}

// repeated reports whether the log holds the command id already, and then sends
// the client its result.
func (c *core) repeated(k *conn, id uuid.UUID) (bool, error) {
	old, found, err := c.store.byCommand(id)
	if found {
		k.send(result(id, protocol.OutcomeAlreadyDone, old))
	}
	return found, err
}

// refused is the result of command id, which the core refuses.
func refused(id uuid.UUID, why string) protocol.CommandResult {
	return protocol.CommandResult{ID: id, Outcome: protocol.OutcomeRefused, Reason: &why}
}

// result is the result of command id, whose entry in the log is e. The result
// of a dispatch gives its session.
func result(id uuid.UUID, o protocol.Outcome, e protocol.LogEntry) protocol.CommandResult {
	r := protocol.CommandResult{ID: id, Outcome: o}
	if _, ok := e.Body.(protocol.Dispatched); ok {
		r.Session = e.Session
	}
	return r
}

// check checks a command, and gives the entry that records it, or the reason
// to refuse it, or an error of the store. The caller holds c.mu.
func (c *core) check(m protocol.Message) (protocol.LogEntry, string, error) {
	switch m := m.(type) {
	case protocol.Dispatch:
		d, why := c.stepOf(m)
		if why != "" {
			return protocol.LogEntry{}, why, nil
		}
		d, why, err := c.scope(d)
		if err != nil || why != "" {
			return protocol.LogEntry{}, why, err
		}
		v, why := c.pick(d.Servo)
		if why != "" {
			return protocol.LogEntry{}, why, nil
		}
		if !c.servos[v].tasks {
			return protocol.LogEntry{}, updateServo, nil
		}
		items, why, err := c.sessionExtensions(d, v, m.Harness)
		if err != nil || why != "" {
			return protocol.LogEntry{}, why, err
		}
		var agent *uuid.UUID
		if d.Workspace != nil {
			a, err := c.store.mainAgent(*d.Workspace, d.Project)
			if err != nil {
				return protocol.LogEntry{}, "", err
			}
			agent = &a
		}
		// A dispatch that names no task starts one, with the id of its session.
		s := uuid.NewV7()
		if d.Task == nil {
			d.Task = &s
		}
		return protocol.LogEntry{At: now(), Servo: &v, Session: &s, Body: protocol.Dispatched{
			Command: m.ID, Servo: v, Harness: m.Harness, Prompt: m.Prompt,
			Workspace: d.Workspace, Project: d.Project, Repository: d.Repository, Agent: agent,
			Connector: d.Connector, Extensions: items, Task: d.Task, Step: d.Step, Model: d.Model, Effort: d.Effort,
		}}, "", nil
	case protocol.Send:
		e, why := c.toSession(m.Session, protocol.Sent{Command: m.ID, Text: m.Text})
		return e, why, nil
	case protocol.Cancel:
		e, why := c.toSession(m.Session, protocol.CancelRequested{Command: m.ID})
		return e, why, nil
	case protocol.NameTask:
		name, why := cleanName(oneLine(m.Name))
		return protocol.LogEntry{At: now(), Session: &m.Task, Body: protocol.TaskNamed{Command: m.ID, Name: name}}, why, nil
	case protocol.Answer:
		// An answer names only its question, so its session is the session
		// that asks that question.
		s, q, ok := c.asking(m.Question)
		if !ok {
			return protocol.LogEntry{}, "the question is not open", nil
		}
		e, why := c.toSession(s, protocol.Answered{
			Command: m.ID, Question: m.Question, Options: m.Options, Text: m.Text,
		})
		if why != "" {
			return e, why, nil
		}
		return e, unfit(q.Form, m.Options, m.Text), nil
	}
	return protocol.LogEntry{}, "the core does not know this command", nil
}

// pick gives the Servo of a dispatch: the Servo that it names, or else the
// one Servo that is connected.
func (c *core) pick(named *uuid.UUID) (uuid.UUID, string) {
	if named != nil {
		if c.servos[*named] == nil {
			return uuid.UUID{}, "the Servo is not connected"
		}
		return *named, ""
	}
	connected := slices.Collect(maps.Keys(c.servos))
	switch len(connected) {
	case 0:
		return uuid.UUID{}, "no Servo is connected"
	case 1:
		return connected[0], ""
	}
	return uuid.UUID{}, "more than one Servo is connected, and the dispatch names none"
}

// firstServo gives the Servo of the first id; the caller holds c.mu, and a
// Servo is connected. ponytail: the Servo of the app's computer first when a
// Servo runs elsewhere (#21).
func (c *core) firstServo() uuid.UUID {
	return slices.MinFunc(slices.Collect(maps.Keys(c.servos)), uuid.UUID.Compare)
}

// toSession gives the entry of a command to session id, or the reason to
// refuse it: the session does not exist, or it has ended.
func (c *core) toSession(id uuid.UUID, body protocol.EventBody) (protocol.LogEntry, string) {
	s, ok := c.fold.Session(id)
	switch {
	case !ok:
		return protocol.LogEntry{}, "the session does not exist"
	case ended(s.Status):
		return protocol.LogEntry{}, "the session is " + string(s.Status)
	}
	return protocol.LogEntry{At: now(), Servo: &s.Servo, Session: &s.ID, Body: body}, ""
}

// asking finds the session whose open questions hold question q.
func (c *core) asking(q uuid.UUID) (uuid.UUID, protocol.Question, bool) {
	for _, s := range c.fold.Sessions() {
		if i := slices.IndexFunc(s.Questions, func(o protocol.Question) bool { return o.ID == q }); i >= 0 {
			return s.ID, s.Questions[i], true
		}
	}
	return uuid.UUID{}, protocol.Question{}, false
}

// unfit gives the reason why an answer does not fit the form of its
// question, or "" when it fits. An empty text counts as no text. The log
// holds no other form: the store refuses a body that it cannot read back.
func unfit(form protocol.QuestionForm, options []int64, text *string) string {
	hasText := text != nil && *text != ""
	switch f := form.(type) {
	case protocol.Choice:
		if len(options) == 0 && !hasText {
			return "the answer has no option and no text"
		}
		for i, o := range options {
			if o < 0 || o >= int64(len(f.Options)) {
				return fmt.Sprintf("option %d is not in the list", o)
			}
			if slices.Contains(options[:i], o) {
				return fmt.Sprintf("option %d comes twice", o)
			}
		}
		if len(options) > 1 && !f.Multiple {
			return "the question takes one option"
		}
		if hasText && !f.FreeText {
			return "the question takes no text"
		}
	case protocol.FreeText:
		if len(options) > 0 {
			return "the question takes no option"
		}
		if !hasText {
			return "the answer has no text"
		}
	}
	return ""
}

// forward sends the command of e to the Servo of its session. A start goes
// at once, as the dispatch found its Servo connected, and never again. A
// send, a reply or a stop waits in pending until its taken: it goes at once
// when the Servo is connected and the forwards that waited at its replay have
// all gone, and else drain sends it. An entry with no Servo, as the name of a
// task, goes to none. The caller holds c.mu.
func (c *core) forward(e protocol.LogEntry) {
	if e.Servo == nil {
		return
	}
	sc := c.servos[*e.Servo]
	if _, start := e.Body.(protocol.Dispatched); sc != nil && (start || sc.drained) {
		sc.send(forwardOf(e))
	}
}

// forwardOf gives the forward of the command that e records. The start of a
// repository gets its clone address from the connectors of this core.
func forwardOf(e protocol.LogEntry) protocol.Message {
	s := *e.Session
	switch b := e.Body.(type) {
	case protocol.Dispatched:
		m := protocol.Start{ID: b.Command, Session: s, Harness: b.Harness, Prompt: b.Prompt, Repository: b.Repository,
			Extensions: b.Extensions, Task: b.Task, Model: b.Model, Effort: b.Effort}
		if b.Repository != nil && b.Connector != nil {
			if address, ok := builtIn.cloneAddress(*b.Connector, *b.Repository); ok {
				m.Connector, m.Clone = b.Connector, &address
			}
		}
		return m
	case protocol.Sent:
		return protocol.Send{ID: b.Command, Session: s, Text: b.Text, Step: b.Step}
	case protocol.Answered:
		return protocol.Reply{ID: b.Command, Session: s, Question: b.Question, Options: b.Options, Text: b.Text}
	case protocol.CancelRequested:
		return protocol.Stop{ID: b.Command, Session: s}
	case protocol.Paused:
		return protocol.Pause{ID: b.Command, Session: s}
	case protocol.Continued:
		return protocol.Continue{ID: b.Command, Session: s}
	}
	return nil
}

// track keeps pending and files in step with the log: the entry of a send,
// an answer, a cancel, a pause or a way on joins pending, and a taken in the session of its
// command takes that command out. A start never joins it. The caller holds
// c.mu.
//
// ponytail: the Servo sends no taken for a session that it does not hold,
// so a forward whose session ends or is lost first stays in pending, and
// load builds it again at each start; drop the forwards of a session at its
// end when pending grows.
func (c *core) track(e protocol.LogEntry) {
	c.trackFiles(e)
	switch b := e.Body.(type) {
	case protocol.Sent:
		c.pending[b.Command] = e
	case protocol.Answered:
		c.pending[b.Command] = e
	case protocol.CancelRequested:
		c.pending[b.Command] = e
	case protocol.Paused:
		c.pending[b.Command] = e
	case protocol.Continued:
		c.pending[b.Command] = e
	case protocol.Taken:
		if p, ok := c.pending[b.Command]; ok && *p.Session == *e.Session {
			delete(c.pending, b.Command)
		}
	}
}
