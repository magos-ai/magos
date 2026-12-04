package servo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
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

const (
	// quitWait is the longest wait for a harness process to end when the
	// Servo stops.
	quitWait = 5 * time.Second
	// inLines is how many lines for stdin wait while Claude Code reads none.
	inLines = 64
)

// claudeRun is the state of a running Claude Code session. Only the loop of
// claude uses it.
type claudeRun struct {
	s      *servo
	sid    uuid.UUID
	p      harnessProc
	events claudeEvents
	// calls holds the open AskUserQuestion calls by their request ids.
	calls map[string]*askCall
	// in holds the lines for stdin, in order. writer writes them from a
	// goroutine of its own, so the loop goes on reading stdout while Claude
	// Code writes and does not read.
	in chan []byte
}

// claude runs the Claude Code session of m until it ends: at a stop, when the
// process ends, or when the Servo stops.
func (s *servo) claude(ctx context.Context, sid uuid.UUID, ses *session, m protocol.Start) {
	dir, err := s.sessionDir(sid, m.Repository)
	if err != nil {
		s.emit(sid, failed(err.Error()))
		return
	}
	logFile, err := os.OpenFile(s.logPath(sid), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		s.emit(sid, failed(err.Error()))
		return
	}
	defer logFile.Close()
	p, err := s.start.start("claude", dir, append(slices.Clone(claudeArgs), "--session-id", sid.String()), sid)
	if err != nil {
		why := err.Error()
		if errors.Is(err, exec.ErrNotFound) {
			why = "claude is not on the PATH of the login shell"
		}
		s.emit(sid, failed(why))
		return
	}
	what := "claude of the session " + sid.String()
	// Each line of stdout goes into the harness log as it came.
	lines := make(chan []byte)
	go func() {
		defer close(lines)
		out := io.TeeReader(p.stdout, &harnessLog{f: logFile, what: "the harness log of " + sid.String()})
		if err := readLines(out, maxLine, what, func(l []byte) { lines <- l }); err != nil {
			log.Printf("[WARN] %v", err)
		}
	}()
	lastErr := make(chan string, 1)
	go func() {
		last := ""
		if err := readLines(p.stderr, maxLine, what, func(l []byte) {
			if t := strings.TrimSpace(string(l)); t != "" {
				last = t
			}
		}); err != nil {
			log.Printf("[WARN] %v", err)
		}
		lastErr <- last
	}()

	r := &claudeRun{s: s, sid: sid, p: p, calls: map[string]*askCall{}, in: make(chan []byte, inLines)}
	go r.writer()
	r.write(userLine(m.Prompt))
	for {
		select {
		case l, ok := <-lines:
			if !ok {
				close(r.in)
				// os/exec closes the pipes at Wait, so the last line of
				// stderr comes first.
				last := <-lastErr
				s.emit(sid, failed(exitText(p.wait(), last)))
				return
			}
			if !r.line(l) {
				r.end(lines, lastErr, quitWait)
				return
			}
		case <-ses.got:
			r.inbox(s.take(ses))
		case <-ctx.Done():
			done := s.waitsForPerson(ses)
			stopped := errors.Is(context.Cause(ctx), errStopped)
			wait := min(s.stopWait, quitWait)
			if stopped {
				wait = s.stopWait
			}
			r.end(lines, lastErr, wait)
			if stopped && done {
				s.emit(sid, protocol.Ended{Outcome: protocol.EndingDone})
				return
			}
			// When the Servo stops, the session ends with the process, and
			// #14 resumes it.
			s.stopped(ctx, sid)
			return
		}
	}
}

// line handles a line of stdout. It reports false when an event did not fit,
// which ended the session.
func (r *claudeRun) line(b []byte) bool {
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
		r.calls[l.RequestID] = call
		for _, q := range qs {
			if !r.s.emit(r.sid, q) {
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
		delete(r.calls, l.RequestID)
	default:
		for _, ev := range r.events.events(l) {
			if !r.s.emit(r.sid, ev) {
				return false
			}
		}
	}
	return true
}

// inbox writes each send of msgs as a user message, and keeps each reply in
// the call of its question; a call with each reply gets its answer.
func (r *claudeRun) inbox(msgs []protocol.Message) {
	for _, m := range msgs {
		switch m := m.(type) {
		case protocol.Send:
			r.write(userLine(m.Text))
		case protocol.Reply:
			call := r.callOf(m.Question)
			if call == nil {
				log.Printf("[INFO] reply %v changes nothing: Claude Code took its question back", m.ID)
				continue
			}
			if call.answer(m) {
				r.write(call.response())
				delete(r.calls, call.requestID)
			}
		}
	}
}

// callOf gives the open call that holds the question q, or nil.
func (r *claudeRun) callOf(q uuid.UUID) *askCall {
	for _, c := range r.calls {
		if slices.Contains(c.ids, q) {
			return c
		}
	}
	return nil
}

// end interrupts the turn, ends stdin after the lines before it, and reads
// stdout up to its end, which comes when the process ends. When the process
// has not ended after wait, end kills it. Then it waits for the process.
func (r *claudeRun) end(lines <-chan []byte, lastErr <-chan string, wait time.Duration) {
	r.write(interruptLine())
	close(r.in)
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for open := true; open; {
		select {
		case _, open = <-lines:
		case <-timer.C:
			if err := r.p.kill(); err != nil {
				log.Printf("[WARN] session %v: kill claude: %v", r.sid, err)
			}
		}
	}
	<-lastErr
	if err := r.p.wait(); err != nil {
		log.Printf("[INFO] session %v: claude ended: %v", r.sid, err)
	}
}

// write puts the line b, with its newline, in the lines for stdin, and logs
// an error of the line.
// ponytail: after inLines lines that Claude Code does not read, write waits,
// and with it the loop, a stop and the stop of the Servo; a queue with no
// limit takes that away.
func (r *claudeRun) write(b []byte, err error) {
	if err != nil {
		log.Printf("[WARN] session %v: write to claude: %v", r.sid, err)
		return
	}
	r.in <- append(b, '\n')
}

// writer writes each line of r.in to stdin, and closes stdin when r.in
// closes.
func (r *claudeRun) writer() {
	for b := range r.in {
		if _, err := r.p.stdin.Write(b); err != nil {
			log.Printf("[WARN] session %v: write to claude: %v", r.sid, err)
		}
	}
	if err := r.p.stdin.Close(); err != nil {
		log.Printf("[WARN] session %v: close the stdin of claude: %v", r.sid, err)
	}
}

// exitText says how the process ended by itself, with last, the last line of
// its stderr.
func exitText(err error, last string) string {
	code := 0
	var exit interface{ ExitCode() int }
	switch {
	case errors.As(err, &exit):
		code = exit.ExitCode()
	case err != nil:
		return "claude ended: " + err.Error()
	}
	text := fmt.Sprintf("claude ended with code %d", code)
	if last != "" {
		text += ": " + last
	}
	return text
}
