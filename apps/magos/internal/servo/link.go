package servo

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os/user"
	"slices"
	"strconv"
	"sync"
	"time"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

const (
	// firstWait is the wait before the link dials again. While no welcome
	// comes, the wait doubles up to maxWait.
	firstWait = 100 * time.Millisecond
	maxWait   = 2 * time.Second
)

// conn is one connection to the core. welcomed and sent change under s.mu.
type conn struct {
	nc   net.Conn
	w    *protocol.Writer
	done chan struct{}
	once sync.Once
	// welcomed is true after the welcome: no event goes before it.
	welcomed bool
	// sent is the number of the last event that went on this connection.
	sent int64
}

// run keeps the link to the core until ctx ends, and then returns nil. After
// a connection closes, for any cause, it waits and dials again. The wait
// starts at firstWait and doubles up to maxWait while no welcome comes, as
// when dials fail, and a welcome sets it back. run returns the error of a
// versionMismatch, and the error of fail. The sessions end with run, and it
// waits for them. Then it closes servo.db. The first failed dial of an outage
// logs why, and the first dial that works after it logs that the Servo is
// connected again.
func (s *servo) run(ctx context.Context) error {
	outer := ctx
	ctx, cancel := context.WithCancelCause(ctx)
	s.mu.Lock()
	s.end = cancel
	s.mu.Unlock()
	defer func() {
		cancel(nil)
		s.running.Wait()
		if err := s.store.Close(); err != nil {
			log.Printf("[WARN] %v", err)
		}
	}()
	var d net.Dialer
	wait := firstWait
	// down is true from the line of a failed dial to the next dial that works.
	down := false
	for {
		welcomed := false
		nc, err := d.DialContext(ctx, "unix", s.cfg.Core)
		if err == nil {
			err = checkCore(nc, s.cfg.Core, s.uid)
			if err != nil {
				nc.Close()
				return err
			}
			if down {
				log.Printf("[INFO] connected to the core again: %s", s.cfg.Core)
				down = false
			}
			welcomed, err = s.serve(ctx, nc)
			if err != nil {
				return err
			}
		} else if !down && ctx.Err() == nil {
			// err names the socket. A dial that the end of ctx cut is no outage.
			log.Printf("[WARN] cannot reach the core: %v", err)
			down = true
		}
		if welcomed {
			wait = firstWait
		}
		pause := wait
		wait = min(2*wait, maxWait)
		select {
		case <-ctx.Done():
			// While outer runs, only fail ends ctx. When both end, the Servo
			// stops in any case, and the log holds the error of fail.
			if outer.Err() == nil {
				return context.Cause(ctx)
			}
			return nil
		case <-time.After(pause):
		}
	}
}

// fail logs err, and ends run with it: a write to servo.db failed, so the
// Servo stops, and its next start goes on from the last write that
// committed. No write follows it: the session state that the failed write
// held is in memory only, and a later commit would store it. It never waits,
// so a caller can hold s.mu, and the caller does.
func (s *servo) fail(err error) {
	log.Printf("[ERROR] %v", err)
	s.failed = true
	s.end(err)
}

// checkCore checks that the process at the other end of nc, a connection to
// sock, runs as the user uid, the one of this process: a process of another
// user, at a socket that a folder open to it holds, would start sessions as
// this user, and read the commands of its agents.
func checkCore(nc net.Conn, sock string, uid int) error {
	// A dial of "unix" gives a *net.UnixConn.
	raw, err := nc.(*net.UnixConn).SyscallConn()
	if err != nil {
		return fmt.Errorf("read the socket %s: %w", sock, err)
	}
	var (
		peer    int
		peerErr error
	)
	err = raw.Control(func(fd uintptr) { peer, peerErr = peerUID(int(fd)) })
	if err = errors.Join(err, peerErr); err != nil {
		return fmt.Errorf("read the user of the core at %s: %w", sock, err)
	}
	if peer != uid {
		return fmt.Errorf("the socket %s is held by a process of the user %s: give the socket of a core that you run", sock, userName(peer))
	}
	return nil
}

// serve runs one connection until it closes. This goroutine only reads: send
// writes in a goroutine of its own, and no write holds s.mu. So the Servo
// reads the acks while it sends its queue, and the queue of the core to it
// does not fill. For the same reason it hands each forward to its session
// with no wait, and each fetch runs in a goroutine of its own, which ends
// with the connection. serve reports whether the welcome came, and returns an
// error only for a versionMismatch.
func (s *servo) serve(ctx context.Context, nc net.Conn) (bool, error) {
	c := &conn{nc: nc, w: protocol.NewWriter(nc), done: make(chan struct{})}
	var wg sync.WaitGroup
	defer wg.Wait()
	// The inspections and the sweeper end with the connection.
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer s.gone(c)
	wg.Go(func() { s.send(c) })
	wg.Go(func() {
		select {
		case <-ctx.Done():
			c.close(nil)
		case <-c.done:
		}
	})
	r := protocol.NewReader(nc)
	welcomed := false
	for {
		m, err := r.Read()
		if err != nil {
			if !errors.Is(err, io.EOF) {
				c.close(err)
			}
			return welcomed, nil
		}
		switch m := m.(type) {
		case protocol.Welcome:
			if !s.welcome(ctx, c, m) {
				return welcomed, nil
			}
			if !welcomed {
				wg.Go(func() { s.sweeper(cctx) })
			}
			welcomed = true
		case protocol.SettingsChanged:
			s.mu.Lock()
			s.settings(&m.Settings)
			s.mu.Unlock()
		case protocol.PausedTasks:
			s.mu.Lock()
			s.setPausedTasks(m.Tasks)
			s.mu.Unlock()
		case protocol.Ack:
			s.mu.Lock()
			s.drop(m.Seq)
			s.mu.Unlock()
		case protocol.VersionMismatch:
			return welcomed, fmt.Errorf("the core speaks version %d, and this Servo %d", m.Version, protocol.Version)
		case protocol.Start, protocol.Send, protocol.Reply, protocol.Stop, protocol.Pause, protocol.Continue:
			s.forward(ctx, m)
		case protocol.Fetch:
			wg.Go(func() { s.fetch(c, m) })
		case protocol.Inspect:
			wg.Go(func() { s.inspect(cctx, c, m) })
		default:
			log.Printf("[WARN] skipped: the core sent the message %s", protocol.Name(m))
		}
	}
}

// welcome takes the welcome w of c, and reports whether c goes on. The first
// welcome of servo.db gives the id of its core. A welcome of another core
// drops the runs and the queue, and then c must close. The first welcome of
// the process, or the first after such a drop, gives the next number. Each
// one drops the events up to stored, and lets c send the rest. The runs that
// the person paused while the Servo was away pause first, and then the others
// of servo.db resume, after the events that c sends again.
func (s *servo) welcome(ctx context.Context, c *conn, w protocol.Welcome) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed {
		return false
	}
	switch {
	case s.core == uuid.Nil():
		if err := s.store.welcomed(w.Core); err != nil {
			s.fail(err)
			return false
		}
		s.core = w.Core
	case w.Core != s.core:
		s.forget(w.Core)
		return false
	}
	if s.next == 0 {
		s.next = max(s.last, w.Stored) + 1
	}
	s.drop(w.Stored)
	c.welcomed = true
	s.conn = c
	s.wakeWriter()
	s.settings(w.Settings)
	if w.PausedTasks != nil {
		s.setPausedTasks(*w.PausedTasks)
	}
	if w.PausedSessions != nil {
		s.pauseEach(*w.PausedSessions)
	}
	s.resumeLoaded(ctx)
	return true
}

// forget drops the runs and the queue at a welcome of the core id, which
// knows none of them: it waits for a last that this Servo gave another core,
// and it would hold each forward. Each harness that runs stops with no
// event, and the next hello gives no live session and no last. A resume
// with no core that sees it would run work that nobody watches. The caller
// holds s.mu.
func (s *servo) forget(core uuid.UUID) {
	if err := s.store.reset(core); err != nil {
		s.fail(err)
		return
	}
	runs := 0
	for _, ses := range s.sessions {
		if ses.ended {
			continue
		}
		runs++
		ses.ended, ses.dropped = true, true
		// A cause that is not errStopped ends the session with no event.
		ses.stop(nil)
	}
	log.Printf("[WARN] dropped %d runs and %d events with no ack: the core %v is not the core %v of servo.db",
		runs, len(s.queue), core, s.core)
	s.queue, s.loaded = nil, nil
	s.core, s.next, s.last = core, 0, 0
}

// send is the writer of c. It writes the hello, and after the welcome each
// queued event that c has not sent, in the order of their numbers.
func (s *servo) send(c *conn) {
	if !c.write(s.hello()) {
		return
	}
	for {
		ev, ok := s.unsent(c)
		if !ok {
			select {
			case <-s.wake:
				continue
			case <-c.done:
				return
			}
		}
		if !c.write(ev) {
			return
		}
	}
}

// hello is the first message on a connection: the id of the Servo, its
// sessions that have not ended, and the highest number that it gave.
func (s *servo) hello() protocol.Hello {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := protocol.Hello{Role: protocol.RoleServo, Version: protocol.Version, Servo: &s.id}
	for id, ses := range s.sessions {
		if !ses.ended {
			h.Live = append(h.Live, id)
		}
	}
	h.Extensions, h.Tasks = new(slices.Clone(extensionHarnesses)), new(true)
	if s.last > 0 {
		h.Last = new(s.last)
	}
	return h
}

// unsent gives the first queued event that c has not sent, once c has its
// welcome, and marks it sent.
func (s *servo) unsent(c *conn) (protocol.Event, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !c.welcomed {
		return protocol.Event{}, false
	}
	i, _ := slices.BinarySearchFunc(s.queue, c.sent+1, bySeq)
	if i == len(s.queue) {
		return protocol.Event{}, false
	}
	c.sent = s.queue[i].Seq
	return s.queue[i], true
}

// drop drops each queued event up to seq, from servo.db first. clear lets
// their bodies go, and the next append that grows the queue lets its old
// array go. The caller holds s.mu.
func (s *servo) drop(seq int64) {
	i, _ := slices.BinarySearchFunc(s.queue, seq+1, bySeq)
	if i == 0 || s.failed {
		// The queue in memory is the queue of servo.db, so none goes there
		// either; and after a failed write servo.db stays at its last commit.
		return
	}
	if err := s.store.dropTo(seq); err != nil {
		s.fail(err)
		return
	}
	clear(s.queue[:i])
	s.queue = s.queue[i:]
}

// bySeq compares an event with a number, to search the queue, whose numbers
// rise.
func bySeq(e protocol.Event, seq int64) int { return cmp.Compare(e.Seq, seq) }

// emit gives the event the next number, puts it in the queue, and wakes the
// writer. It never waits for the core, so any goroutine can call it. A
// session exists only after the first welcome, so the next number is known.
// First fit cuts the texts of a body that does not fit in a message. When no
// cut makes it fit, or the body does not encode or decode, emit logs it, puts
// Ended{failed} in its place, and reports false: the session ends. Else it
// reports true, also when number gives the event no number: for a session
// that a welcome of another core dropped, and after a failed write.
func (s *servo) emit(session uuid.UUID, body protocol.EventBody) bool {
	return s.emitStep(session, body, 0)
}

// emitStep emits body as emit does, which is emitStep with step 0. A step
// above 0 becomes the next step of the run in the same hold of s.mu, so the
// row of the run goes with body and holds it: the last event of a step gives
// the step after it.
func (s *servo) emitStep(sid uuid.UUID, body protocol.EventBody, step int) bool {
	b, ok, err := fit(body)
	switch {
	case err != nil:
		why := err.Error()
		log.Printf("[WARN] dropped: session %v: %s", sid, why)
		b = failed(why)
	case !ok:
		// fit encoded the same body with no error, so this encode has none.
		raw, _ := protocol.Marshal(body)
		log.Printf("[WARN] dropped: session %v: the %s of %d bytes does not fit in a message", sid, protocol.Name(body), len(raw))
		b = failed(fmt.Sprintf("an event of %d bytes does not fit in a message", len(raw)))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ses := s.sessions[sid]; ses != nil && step > 0 {
		ses.run.step, ses.dirty = step, true
	}
	s.number(sid, b)
	return ok
}

// number gives body the next number, stores it, puts it in the queue, and
// wakes the writer. Number is the one place where an event gets its number.
// For a session that has not ended, the facts fs and then the fact of body
// change the state of its run under the same hold of s.mu, so a hello and
// the goroutine that reads find the session as its numbers leave it: after
// an Ended it has ended, after a TurnEnded no turn runs, and after a Question
// that question is open. The event, the facts and the row of the run when it
// changed go to servo.db in one transaction, and an Ended deletes the row
// with its facts. When the write fails, the event goes nowhere, no later
// event gets a number, and the Servo stops. An event of a session that a
// welcome of another core dropped gets no number. number reports whether the
// event got its number. The caller holds s.mu.
func (s *servo) number(session uuid.UUID, body protocol.EventBody, fs ...fact) bool {
	ses := s.sessions[session]
	if s.failed || ses != nil && ses.dropped {
		return false
	}
	ev := protocol.Event{Seq: s.next, Session: session, At: time.Now().UnixMilli(), Body: body}
	var rw *runWrite
	if ses != nil && !ses.ended {
		rw = &runWrite{sid: session}
		s.put(rw, ses, fs...)
		if f, ok := factOf(ses, body); ok {
			s.put(rw, ses, f)
		}
		if _, end := body.(protocol.Ended); end {
			ses.ended, rw.end = true, true
			rw.task, rw.at = ses.run.start.Task, ev.At
		}
	}
	if err := s.store.numbered(ev, rw); err != nil {
		s.fail(err)
		return false
	}
	if rw != nil && rw.row != nil {
		ses.dirty = false
	}
	s.last = s.next
	s.next++
	s.queue = append(s.queue, ev)
	s.wakeWriter()
	return true
}

// write writes m on c, and closes c when the write fails: a write that fails
// can leave half a line. It reports whether m went. It can wait for the
// socket, so the goroutine that reads never calls it.
func (c *conn) write(m protocol.Message) bool {
	if err := c.w.Write(m); err != nil {
		c.close(err)
		return false
	}
	return true
}

// wakeWriter wakes the writer of the connection. It never waits.
func (s *servo) wakeWriter() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// gone ends c: conn is nil until the next welcome, and c closes.
func (s *servo) gone(c *conn) {
	s.mu.Lock()
	s.conn = nil
	s.mu.Unlock()
	c.close(nil)
}

// close closes the connection once. The first close logs why, when why is not
// nil. A later one logs nothing: the first one said why, or the Servo stops.
func (c *conn) close(why error) {
	c.once.Do(func() {
		if why != nil {
			log.Printf("[WARN] closed: the core: %v", why)
		}
		close(c.done)
		c.nc.Close()
	})
}

// userName gives the login of the user uid, or the number when there is none.
// It is a copy of the helper of main: a package for five lines is not worth it.
func userName(uid int) string {
	id := strconv.Itoa(uid)
	if u, err := user.LookupId(id); err == nil {
		return u.Username
	}
	return id
}
