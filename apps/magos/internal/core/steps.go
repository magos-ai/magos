package core

import (
	"fmt"
	"log"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// serveSession runs the connection of the tools of a session after its hello.
// The welcome holds no overview, and no entry of the log goes there: the tools
// send commands and read their results.
func (c *core) serveSession(k *conn, r *protocol.Reader, h protocol.Hello) {
	if h.Session == nil {
		log.Printf("[WARN] closed: a connection: the hello of a session has no session")
		return
	}
	k.who = "session " + h.Session.String()
	c.wg.Go(k.write)
	k.send(protocol.Welcome{Version: protocol.Version, Core: c.store.coreID()})
	for {
		m, err := r.Read()
		if err != nil {
			k.readFailed(err)
			return
		}
		if !c.sessionCommand(k, *h.Session, m) {
			log.Printf("[WARN] skipped: %s sent the message %s", k.who, protocol.Name(m))
		}
	}
}

// sessionCommand runs a command of the session caller: a step, a message to a
// step, or the name of its task. It reports false for each other message.
func (c *core) sessionCommand(k *conn, caller uuid.UUID, m protocol.Message) bool {
	var id uuid.UUID
	switch m := m.(type) {
	case protocol.Dispatch:
		id = m.ID
	case protocol.Send:
		id = m.ID
	case protocol.NameTask:
		id = m.ID
	default:
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.runFor(k, caller, id, m); err != nil {
		// The tools send the command again on a new connection.
		k.logClose(fmt.Errorf("run the command %v: %w", id, err))
		k.close()
	}
	return true
}

// runFor is run for a command of the session caller. A command that the log
// holds gets its first result before each check: a resend must not be refused
// for what happened since. The caller holds c.mu.
func (c *core) runFor(k *conn, caller, id uuid.UUID, m protocol.Message) error {
	if done, err := c.repeated(k, id); err != nil || done {
		return err
	}
	agent, why, err := c.agentOf(caller)
	if err != nil {
		return err
	}
	if why == "" {
		m, why = c.ofAgent(agent, m)
	}
	if why != "" {
		k.send(refused(id, why))
		return nil
	}
	if _, start := m.(protocol.Dispatch); start && c.servos[agent.Servo] == nil {
		// The Servo of the caller comes back in a moment, so the tools try again.
		k.send(protocol.CommandResult{ID: id, Outcome: protocol.OutcomeUnavailable, Reason: new("the Servo is not connected")})
		return nil
	}
	return c.run(k, id, m)
}

// agentOf gives the session caller when it is the agent of a task, which is the
// first session of it, or the reason why it may give no command. The caller of
// agentOf holds c.mu.
func (c *core) agentOf(caller uuid.UUID) (protocol.Session, string, error) {
	s, ok := c.fold.Session(caller)
	switch {
	case !ok, s.Task == nil, *s.Task != caller:
		return s, "the session is not the agent of a task", nil
	case ended(s.Status):
		return s, "the session is " + string(s.Status), nil
	}
	cancelled, err := c.store.cancelled(caller)
	if cancelled {
		return s, "the task finishes", err
	}
	return s, "", err
}

// ofAgent gives the command of an agent with the task of that agent, and with
// nothing that only a client or the core may name, or the reason to refuse it.
// The caller holds c.mu.
func (c *core) ofAgent(agent protocol.Session, m protocol.Message) (protocol.Message, string) {
	paused := ""
	if agent.TaskPaused != nil {
		paused = "the task is paused"
	}
	switch m := m.(type) {
	case protocol.Dispatch:
		return protocol.Dispatch{ID: m.ID, Harness: m.Harness, Prompt: m.Prompt, Task: &agent.ID, Step: m.Step,
			Model: m.Model, Effort: m.Effort}, paused
	case protocol.Send:
		s, ok := c.fold.Session(m.Session)
		switch {
		case !ok, s.Task == nil, *s.Task != agent.ID, s.ID == agent.ID:
			return m, "the step is not a step of this task"
		case paused == "" && len(s.Questions) > 0 && !ended(s.Status):
			return m, "the step waits for an answer of the person"
		}
		return m, paused
	case protocol.NameTask:
		if m.Task != agent.ID {
			return m, "the session is not the agent of a task"
		}
	}
	return m, ""
}
