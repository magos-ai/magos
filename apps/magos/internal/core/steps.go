package core

import (
	"fmt"
	"log"
	"strings"
	"unicode/utf8"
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
	cmd := toolCommand{caller: caller, m: m}
	switch m := m.(type) {
	case protocol.Dispatch:
		cmd.id = m.ID
	case protocol.Send:
		cmd.id = m.ID
	case protocol.NameTask:
		cmd.id = m.ID
	default:
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.runFor(k, cmd); err != nil {
		// The tools send the command again on a new connection.
		k.logClose(fmt.Errorf("run the command %v: %w", cmd.id, err))
		k.close()
	}
	return true
}

// toolCommand is a command m, whose id is id, of the session caller.
type toolCommand struct {
	caller, id uuid.UUID
	m          protocol.Message
}

// runFor is run for a command of the tools. A command that the log holds gets
// its first result before each check: a resend must not be refused for what
// happened since. The caller of runFor holds c.mu.
func (c *core) runFor(k *conn, cmd toolCommand) error {
	if done, err := c.repeated(k, cmd.id); err != nil || done {
		return err
	}
	agent, why, err := c.agentOf(cmd.caller)
	if err != nil {
		return err
	}
	m := cmd.m
	if why == "" {
		m, why = c.ofAgent(agent, m)
	}
	if why != "" {
		k.send(refused(cmd.id, why))
		return nil
	}
	if _, start := m.(protocol.Dispatch); start && c.servos[agent.Servo] == nil {
		// The Servo of the caller comes back in a moment, so the tools try again.
		k.send(protocol.CommandResult{ID: cmd.id, Outcome: protocol.OutcomeUnavailable, Reason: new("the Servo is not connected")})
		return nil
	}
	return c.run(k, cmd.id, m)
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

// oneLine puts each run of white space in s as one space: the name that an
// agent gives stands in a menu item, a notification and a row, where a line
// break breaks the line.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// maxReportText is the most bytes of a step's text that the agent gets. A
// message that does not fit in one entry of the log would make the core refuse
// the end of the turn, and the step would work for ever.
const maxReportText = 256 << 10

// report gives the message to the agent of a task that a step ended its turn,
// failed or was lost, or no entry for none. body is the event of the session that
// says so, and the log does not hold it yet: the log then takes both at once,
// so no stop of the core loses the message.
//
// There is none for the agent itself, for an agent that ended or finishes, for
// a step that is done or that the person stopped, and for a turn that ends with
// an open question: the person answers it, and the turn goes on. The caller
// holds c.mu.
func (c *core) report(session uuid.UUID, body protocol.EventBody) ([]protocol.LogEntry, error) {
	s, ok := c.fold.Session(session)
	if !ok || s.Task == nil || *s.Task == s.ID {
		return nil, nil
	}
	var what string
	switch b := body.(type) {
	case protocol.TurnEnded:
		if len(s.Questions) > 0 {
			return nil, nil
		}
		text, err := c.store.lastText(s.ID)
		if err != nil {
			return nil, err
		}
		what = "ended its turn with no text."
		if text != "" {
			what = "ended its turn. Its last text:\n\n" + cut(text)
		}
	case protocol.Ended:
		if b.Outcome != protocol.EndingFailed {
			return nil, nil
		}
		what = "failed: " + cut(b.Text)
	case protocol.SessionLost:
		what = "failed: its session was lost"
	default:
		return nil, nil
	}
	agent, why, err := c.agentOf(*s.Task)
	if err != nil || why != "" {
		return nil, err
	}
	name := s.Title
	if s.Step != nil {
		name = *s.Step
	}
	return []protocol.LogEntry{{At: now(), Servo: &agent.Servo, Session: &agent.ID, Body: protocol.Sent{
		Command: uuid.NewV7(), Step: &s.ID,
		Text: fmt.Sprintf("The step %q (id %v, %s) %s", name, s.ID, s.Harness, what),
	}}}, nil
}

// cut gives a text of at most maxReportText bytes, and says how many it cut.
func cut(text string) string {
	if len(text) <= maxReportText {
		return text
	}
	end := maxReportText
	for !utf8.RuneStart(text[end]) {
		end--
	}
	return fmt.Sprintf("%s\n\n[Magos cut %d bytes]", text[:end], len(text)-end)
}
