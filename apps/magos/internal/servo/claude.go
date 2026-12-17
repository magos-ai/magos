package servo

import (
	"log"
	"slices"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// claudeArgs are the arguments of each Claude Code session, before
// --session-id: stream-json both ways, no setting, plugin, skill or MCP server
// of the person's own setup, no auto-memory, and the questions of
// AskUserQuestion through stdio.
var claudeArgs = []string{
	"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
	"--setting-sources", "project", "--strict-mcp-config", "--settings", `{"autoMemoryEnabled":false}`,
	"--permission-mode", "bypassPermissions", "--permission-prompt-tool", "stdio", "--permission-prompts", "host",
}

// claudeHarness is the state of a Claude Code session.
type claudeHarness struct {
	events claudeEvents
	// calls holds the open AskUserQuestion calls by their request ids.
	calls map[string]*askCall
}

func (c *claudeHarness) command(m protocol.Start) (string, []string) {
	return "claude", append(slices.Clone(claudeArgs), "--session-id", m.Session.String())
}

func (c *claudeHarness) begin(r *harnessRun, m protocol.Start) {
	r.write(userLine(m.Prompt))
}

// line handles a line of stdout. It reports false when an event did not fit,
// which ended the session.
func (c *claudeHarness) line(r *harnessRun, b []byte) bool {
	l, err := parseLine(b)
	if err != nil {
		log.Printf("[WARN] session %v: %v", r.sid, err)
		return true
	}
	switch {
	case l.Type == "control_request" && l.Request.Subtype == "can_use_tool" && l.Request.ToolName == "AskUserQuestion":
		call, qs, err := newAskCall(l)
		if err != nil {
			r.write(errorLine(l.RequestID, err.Error()))
			return true
		}
		c.calls[l.RequestID] = call
		for _, q := range qs {
			if !r.emit(q) {
				return false
			}
		}
	case l.Type == "control_request" && l.Request.Subtype == "can_use_tool":
		r.write(allowLine(l.RequestID, l.Request.Input))
	case l.Type == "control_request":
		r.write(errorLine(l.RequestID, "Magos does not handle "+l.Request.Subtype))
	case l.Type == "control_cancel_request":
		// The questions stay open in the core: v1 has no event that takes a
		// question back.
		delete(c.calls, l.RequestID)
	default:
		for _, ev := range c.events.events(l) {
			if !r.emit(ev) {
				return false
			}
		}
	}
	return true
}

// inbox writes each send of msgs as a user message, and keeps each reply in
// the call of its question; a call with each reply gets its answer.
func (c *claudeHarness) inbox(r *harnessRun, msgs []protocol.Message) {
	for _, m := range msgs {
		switch m := m.(type) {
		case protocol.Send:
			r.write(userLine(m.Text))
		case protocol.Reply:
			call := c.callOf(m.Question)
			if call == nil {
				log.Printf("[INFO] reply %v changes nothing: Claude Code took its question back", m.ID)
				continue
			}
			if call.answer(m) {
				r.write(call.response())
				delete(c.calls, call.requestID)
			}
		}
	}
}

// callOf gives the open call that holds the question q, or nil.
func (c *claudeHarness) callOf(q uuid.UUID) *askCall {
	for _, call := range c.calls {
		if slices.Contains(call.ids, q) {
			return call
		}
	}
	return nil
}

func (c *claudeHarness) interrupt(r *harnessRun) {
	r.write(interruptLine())
}
