package servo

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"strings"
	"time"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

const (
	// quitWait is the longest wait for a harness process to end when the
	// Servo stops.
	quitWait = 5 * time.Second
	// inLines is how many lines for stdin wait while the harness reads none.
	inLines = 64
)

// lenient reads and writes each JSON of a harness: Claude Code can cut a text
// inside a UTF-16 pair and write its half as an escape, which becomes U+FFFD.
var lenient = jsontext.AllowInvalidUTF8(true)

// harness is the part of a session that differs from harness to harness.
// runProcess calls it from one goroutine, so it needs no lock.
type harness interface {
	// command gives the binary and the arguments of the session m.
	command(m protocol.Start) (bin string, args []string)
	// begin writes the first lines of the session m.
	begin(r *harnessRun, m protocol.Start)
	// line handles a line of stdout. It reports false when the session
	// ended: an event did not fit, or the harness emitted failed(why).
	line(r *harnessRun, b []byte) bool
	// inbox handles the sends and the replies of the inbox, in order.
	inbox(r *harnessRun, msgs []protocol.Message)
	// interrupt writes what interrupts the turn, at a stop.
	interrupt(r *harnessRun)
}

// harnessRun is a running harness process. Only runProcess and its harness
// use it.
type harnessRun struct {
	s   *servo
	sid uuid.UUID
	bin string // the binary, which the texts of the loop name
	p   harnessProc
	h   harness
	// in holds the lines for stdin, in order. writer writes them from a
	// goroutine of its own, so the loop goes on reading stdout while the
	// harness writes and does not read.
	in chan []byte
}

// runProcess runs the session m with the harness h until it ends: at a stop,
// when the process ends, or when the Servo stops.
func (s *servo) runProcess(ctx context.Context, ses *session, m protocol.Start, h harness) {
	sid := m.Session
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
	bin, args := h.command(m)
	p, err := s.start.start(bin, dir, args, sid)
	if err != nil {
		why := err.Error()
		if errors.Is(err, exec.ErrNotFound) {
			why = bin + " is not on the PATH of the login shell"
		}
		s.emit(sid, failed(why))
		return
	}
	what := bin + " of the session " + sid.String()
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

	r := &harnessRun{s: s, sid: sid, bin: bin, p: p, h: h, in: make(chan []byte, inLines)}
	go r.writer()
	h.begin(r, m)
	for {
		select {
		case l, ok := <-lines:
			if !ok {
				close(r.in)
				// os/exec closes the pipes at Wait, so the last line of
				// stderr comes first.
				last := <-lastErr
				s.emit(sid, failed(exitText(bin, p.wait(), last)))
				return
			}
			if !h.line(r, l) {
				r.end(lines, lastErr, quitWait)
				return
			}
		case <-ses.got:
			h.inbox(r, s.take(ses))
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

// emit emits body for the session of r, and reports whether it fit.
func (r *harnessRun) emit(body protocol.EventBody) bool {
	return r.s.emit(r.sid, body)
}

// busy marks the session as working, as a send does: the harness took a
// message that starts a turn, as the answer to the questions of Codex.
func (r *harnessRun) busy() {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if ses := r.s.sessions[r.sid]; ses != nil {
		ses.idle = false
	}
}

// end interrupts the turn, ends stdin after the lines before it, and reads
// stdout up to its end, which comes when the process ends. When the process
// has not ended after wait, end kills it. Then it waits for the process.
func (r *harnessRun) end(lines <-chan []byte, lastErr <-chan string, wait time.Duration) {
	r.h.interrupt(r)
	close(r.in)
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for open := true; open; {
		select {
		case _, open = <-lines:
		case <-timer.C:
			if err := r.p.kill(); err != nil {
				log.Printf("[WARN] session %v: kill %s: %v", r.sid, r.bin, err)
			}
		}
	}
	<-lastErr
	if err := r.p.wait(); err != nil {
		log.Printf("[INFO] session %v: %s ended: %v", r.sid, r.bin, err)
	}
}

// write puts the line b, with its newline, in the lines for stdin, and logs
// an error of the line.
// ponytail: after inLines lines that the harness does not read, write waits,
// and with it the loop, a stop and the stop of the Servo; a queue with no
// limit takes that away.
func (r *harnessRun) write(b []byte, err error) {
	if err != nil {
		log.Printf("[WARN] session %v: write to %s: %v", r.sid, r.bin, err)
		return
	}
	r.in <- append(b, '\n')
}

// writer writes each line of r.in to stdin, and closes stdin when r.in
// closes.
func (r *harnessRun) writer() {
	for b := range r.in {
		if _, err := r.p.stdin.Write(b); err != nil {
			log.Printf("[WARN] session %v: write to %s: %v", r.sid, r.bin, err)
		}
	}
	if err := r.p.stdin.Close(); err != nil {
		log.Printf("[WARN] session %v: close the stdin of %s: %v", r.sid, r.bin, err)
	}
}

// exitText says how the process bin ended by itself, with last, the last line
// of its stderr.
func exitText(bin string, err error, last string) string {
	code := 0
	var exit interface{ ExitCode() int }
	switch {
	case errors.As(err, &exit):
		code = exit.ExitCode()
	case err != nil:
		return bin + " ended: " + err.Error()
	}
	text := fmt.Sprintf("%s ended with code %d", bin, code)
	if last != "" {
		text += ": " + last
	}
	return text
}

// marshalLine encodes v as one line of JSON, with no newline.
func marshalLine(v any) ([]byte, error) {
	b, err := json.Marshal(v, lenient)
	if err != nil {
		return nil, fmt.Errorf("write a line for a harness: %w", err)
	}
	return b, nil
}
