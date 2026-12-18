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
	"slices"
	"strings"
	"syscall"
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
	// command gives the binary of a session in the folder dir, and then its
	// arguments, with the trees of its items. hid is the session of the
	// harness, and re is nil at a start. An error ends the session as
	// failed.
	command(dir string, items sessionItems, hid string, re *resumption) ([]string, error)
	// begin writes the first lines of the session m, or of its resume re.
	begin(r *harnessRun, m protocol.Start, re *resumption)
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

// runProcess runs the session ses with the harness h until it ends: at a
// stop, when the process ends, or when the Servo stops. re is nil at a start,
// and else the resume of the harness session of the run. A harness of
// extensionHarnesses gets a new tree of each item of the start, which goes
// at the end; another harness starts with none.
func (s *servo) runProcess(ctx context.Context, ses *session, h harness, re *resumption) {
	s.mu.Lock()
	m, hid := ses.run.start, ses.run.hid
	s.mu.Unlock()
	sid := m.Session
	dir, err := s.sessionDir(ctx, sid, m)
	if err != nil {
		if !s.stopped(ctx, sid) {
			s.emit(sid, failed(err.Error()))
		}
		return
	}
	logFile, err := os.OpenFile(s.logPath(sid), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		s.emit(sid, failed(err.Error()))
		return
	}
	defer logFile.Close()
	items, ok := s.itemsOf(ctx, m)
	if !ok {
		return
	}
	// This runs after the wait of the process, so that no process of the
	// session writes into the trees any more.
	defer dropItems(sid, items)
	argv, err := h.command(dir, items, hid, re)
	if err != nil {
		s.emit(sid, failed(err.Error()))
		return
	}
	bin := argv[0]
	p, err := s.start.start(dir, argv, sid)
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
		if err := readLines(out, what, func(l []byte) { lines <- l }); err != nil {
			log.Printf("[WARN] %v", err)
		}
	}()
	lastErr := make(chan string, 1)
	go func() {
		last := ""
		if err := readLines(p.stderr, what, func(l []byte) {
			if t := strings.TrimSpace(string(l)); t != "" {
				last = t
			}
		}); err != nil {
			log.Printf("[WARN] %v", err)
		}
		lastErr <- last
	}()

	r := &harnessRun{s: s, sid: sid, bin: bin, p: p, h: h, in: make(chan []byte, inLines)}
	r.record()
	go r.writer()
	h.begin(r, m, re)
	for {
		select {
		case l, ok := <-lines:
			if !ok {
				r.exited(ctx, ses, lastErr)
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
			s.endAtStop(ctx, sid, done)
			return
		}
	}
}

// exited ends the session ses of r once the stdout of its harness closed, as
// the harness ended by itself: as failed, with how the process ended. When
// ctx had ended at that close, as the system stopped the harness and the
// Servo together, it ends the session as at the end of ctx, whatever the
// exit: a stop that begins later, during finish, comes after a harness that
// ended by itself. A harness that stoppedBySignal says a signal can have
// stopped, as at a restart of the Mac, waits up to signalWait for the end of
// ctx first: a stop of the Servo emits nothing, so the run resumes at the
// next start, and a stop of the session ends it as a stop does.
// ponytail: a harness that closes its stdout and ends only at the SIGTERM of
// finish, by the signal or with 143 or 0, counts as stopped by a signal too,
// and waits; a check of the process before finish would tell the two apart.
func (r *harnessRun) exited(ctx context.Context, ses *session, lastErr <-chan string) {
	stopping := ctx.Err() != nil
	close(r.in)
	r.groupStop().finish()
	// os/exec closes the pipes at Wait, so the last line of stderr comes
	// first.
	last := <-lastErr
	err := r.p.wait()
	switch {
	case stopping:
		r.s.endAtStop(ctx, r.sid, r.s.waitsForPerson(ses))
	case stoppedBySignal(err) && r.s.waitForStop(ctx, ses):
	default:
		r.emit(failed(exitText(r.bin, err, last)))
	}
}

// waitForStop waits up to signalWait for the end of ctx, and reports whether
// it ended. At a stop of the session it ends the session as a stop does: done
// when it waited for the person, else cancelled. At a stop of the Servo it
// emits nothing.
func (s *servo) waitForStop(ctx context.Context, ses *session) bool {
	wait := time.NewTimer(s.signalWait)
	defer wait.Stop()
	select {
	case <-wait.C:
		return false
	case <-ctx.Done():
	}
	s.endAtStop(ctx, ses.run.start.Session, s.waitsForPerson(ses))
	return true
}

// endAtStop ends the session sid after the end of ctx: done at a stop of the
// session when it waited for the person, else as stopped says.
func (s *servo) endAtStop(ctx context.Context, sid uuid.UUID, waited bool) {
	if waited && errors.Is(context.Cause(ctx), errStopped) {
		s.emit(sid, protocol.Ended{Outcome: protocol.EndingDone})
		return
	}
	// When the Servo stops, the session ends with the process, and #14
	// resumes it.
	s.stopped(ctx, sid)
}

// itemsOf gives the trees of the items of m for a harness of
// extensionHarnesses. Another harness gets none, and the log names the items
// that it skips. It reports false when a tree failed: then it ended the
// session as failed, or as stopped says at a stop.
func (s *servo) itemsOf(ctx context.Context, m protocol.Start) (sessionItems, bool) {
	if m.Extensions == nil || len(*m.Extensions) == 0 {
		return sessionItems{}, true
	}
	exts := *m.Extensions
	if !slices.Contains(extensionHarnesses, m.Harness) {
		names := make([]string, 0, len(exts))
		for _, e := range exts {
			names = append(names, e.Name)
		}
		log.Printf("[WARN] session %v: %s skips the %d skills and plugins of its place: %s",
			m.Session, m.Harness, len(exts), strings.Join(names, ", "))
		return sessionItems{}, true
	}
	items, err := s.sessionTrees(ctx, m.Session, exts)
	if err != nil {
		if !s.stopped(ctx, m.Session) {
			s.emit(m.Session, failed(errorText(err)))
		}
		return sessionItems{}, false
	}
	return items, true
}

// dropItems removes the trees of items of the session sid, when it has any.
func dropItems(sid uuid.UUID, items sessionItems) {
	if items.dir == "" {
		return
	}
	if err := removeTree(items.dir); err != nil {
		log.Printf("[WARN] session %v: %v", sid, err)
	}
}

// record keeps the id of the process of r and its start time in the run: a
// Servo that is killed leaves the process, and the next start kills it by
// this record.
func (r *harnessRun) record() {
	since, err := procStart(r.p.pid)
	if err != nil {
		log.Printf("[WARN] session %v: %v", r.sid, err)
	}
	r.change(func(rn *run) bool {
		rn.pid, rn.since = r.p.pid, since
		return true
	})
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
		// The next event saves the row of the run.
		ses.run.state.Idle = false
	}
}

// wrote marks the texts and the questions of ids as written to the harness:
// the first TurnEnded or Question after it drops them from the state.
func (r *harnessRun) wrote(ids ...uuid.UUID) {
	r.change(func(rn *run) bool {
		return rn.state.markWrote(func(id uuid.UUID) bool { return slices.Contains(ids, id) }, false)
	})
}

// own keeps hid as the session of the harness, which the harness has now: a
// restart resumes it.
func (r *harnessRun) own(hid string) {
	r.change(func(rn *run) bool {
		if rn.state.Own && rn.hid == hid {
			return false
		}
		rn.hid, rn.state.Own = hid, true
		return true
	})
}

// change changes the run of the session of r with f, and saves its row when
// f reports a change. It changes nothing after a failed write, as servo.db
// stays at its last commit then, nor for a session that ended, whose row is
// gone: a welcome of another core ends the sessions that it drops too. A
// save that fails stops the Servo.
func (r *harnessRun) change(f func(*run) bool) {
	s := r.s
	s.mu.Lock()
	defer s.mu.Unlock()
	ses := s.sessions[r.sid]
	if s.failed || ses == nil || ses.ended || !f(&ses.run) {
		return
	}
	if err := s.store.saveRun(ses.run); err != nil {
		s.fail(err)
	}
}

// end interrupts the turn, ends stdin after the lines before it, and reads
// stdout up to its end, which comes when the process ends. When the process
// has not ended after wait, end sends SIGTERM to its group, so that its
// processes can clean up, and SIGKILL the termWait of the Servo later. Once
// the process has ended, its group gets the signals that are left. Then end
// waits for the process.
func (r *harnessRun) end(lines <-chan []byte, lastErr <-chan string, wait time.Duration) {
	r.h.interrupt(r)
	close(r.in)
	g := r.groupStop()
	g.timer.Reset(wait)
	for open := true; open; {
		select {
		case _, open = <-lines:
		case <-g.timer.C:
			g.send()
		}
	}
	g.finish()
	<-lastErr
	if err := r.p.wait(); err != nil {
		log.Printf("[INFO] session %v: %s ended: %v", r.sid, r.bin, err)
	}
}

// groupStop gives the stop of the process group of r.
func (r *harnessRun) groupStop() *groupStop {
	return newGroupStop(r.p.kill, r.bin+" of the session "+r.sid.String(), r.s.termWait)
}

// groupStop sends the signals that end a process group: SIGTERM when its
// timer fires, and SIGKILL termWait later.
type groupStop struct {
	kill     func(syscall.Signal) error // sends a signal to the group
	what     string                     // the group, as the log names it
	termWait time.Duration              // the wait between the SIGTERM and the SIGKILL
	timer    *time.Timer
	next     syscall.Signal // the next signal, and 0 after the SIGKILL
}

// newGroupStop gives the stop of a group whose SIGTERM is due at once: a
// caller that waits before it resets the timer.
func newGroupStop(kill func(syscall.Signal) error, what string, termWait time.Duration) *groupStop {
	return &groupStop{kill: kill, what: what, termWait: termWait, timer: time.NewTimer(0), next: syscall.SIGTERM}
}

// send sends the next signal to the group.
func (g *groupStop) send() {
	if err := g.kill(g.next); err != nil {
		log.Printf("[WARN] stop %s: %v", g.what, err)
	}
	if g.next == syscall.SIGTERM {
		g.next = syscall.SIGKILL
		g.timer.Reset(g.termWait)
	} else {
		g.next = 0
	}
}

// finish sends the signals that are left, once the stdout of the harness has
// closed, as at its end, so that no process of its group outlives it, also
// one that holds its stderr. The group keeps its id up to the wait of the
// harness, which comes after.
// ponytail: each end of a session waits termWait, also for a group with no
// process left; a check of the group would end it at once, but macOS and
// Linux give different answers for a group of a zombie alone.
func (g *groupStop) finish() {
	if g.next == syscall.SIGTERM {
		g.send()
	}
	if g.next == syscall.SIGKILL {
		<-g.timer.C
		g.send()
	}
	g.timer.Stop()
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

// endedBySignal reports whether err, of the wait of a harness process, says
// that a signal ended the process.
func endedBySignal(err error) bool {
	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		return false
	}
	status, ok := exit.Sys().(syscall.WaitStatus)
	return ok && status.Signaled()
}

// stoppedBySignal reports whether err, of the wait of a harness that ended
// while the Servo ran, can come from a signal that the Servo did not send:
// the signal ended the process, or the process handled SIGTERM and exited
// with 143 (128 + SIGTERM) or 0. Measured in #14: at a SIGTERM, Claude Code
// 2.1.x exits with code 143, and codex app-server exits with code 0. The
// Servo still holds the stdin of the harness open, so Codex ends with 0 only
// when something stopped it.
func stoppedBySignal(err error) bool {
	if err == nil {
		return true
	}
	var exit interface{ ExitCode() int }
	return endedBySignal(err) || errors.As(err, &exit) && exit.ExitCode() == 128+int(syscall.SIGTERM)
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
