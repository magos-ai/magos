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
	"strings"
	"sync"
	"syscall"
	"time"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

const (
	// firstWait is the wait before the link dials again. While dials fail,
	// the wait doubles up to maxWait.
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
// a connection closes, for any cause, it waits firstWait and dials again.
// While dials fail, the wait doubles up to maxWait, and a welcome sets it
// back. run returns the error of a versionMismatch. The sessions end with
// run, and it waits for them.
func (s *servo) run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer func() {
		cancel()
		s.running.Wait()
	}()
	var d net.Dialer
	wait := firstWait
	for {
		pause := firstWait
		nc, err := d.DialContext(ctx, "unix", s.cfg.Core)
		if err != nil {
			pause, wait = wait, min(2*wait, maxWait)
		} else {
			err = s.ownCore(nc)
			if err != nil {
				nc.Close()
				return err
			}
			welcomed, err := s.serve(ctx, nc)
			if err != nil {
				return err
			}
			if welcomed {
				wait = firstWait
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(pause):
		}
	}
}

// ownCore checks that the process at the other end of nc runs as the user of
// the Servo: a process of another user, at a socket that a folder open to it
// holds, would start sessions as this user.
func (s *servo) ownCore(nc net.Conn) error {
	sc, ok := nc.(syscall.Conn)
	if !ok {
		return fmt.Errorf("the connection to %s has no socket of the system", s.cfg.Core)
	}
	raw, err := sc.SyscallConn()
	if err != nil {
		return fmt.Errorf("read the socket %s: %w", s.cfg.Core, err)
	}
	var (
		uid    int
		uidErr error
	)
	err = raw.Control(func(fd uintptr) { uid, uidErr = peerUID(int(fd)) })
	if err = errors.Join(err, uidErr); err != nil {
		return fmt.Errorf("read the user of the core at %s: %w", s.cfg.Core, err)
	}
	if uid != s.uid {
		return fmt.Errorf("the socket %s is held by a process of the user %s: give the socket of a core that you run", s.cfg.Core, userName(uid))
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
			s.welcome(c, m.Stored)
			welcomed = true
		case protocol.Ack:
			s.mu.Lock()
			s.drop(m.Seq)
			s.mu.Unlock()
		case protocol.VersionMismatch:
			return welcomed, fmt.Errorf("the core speaks version %d, and this Servo %d", m.Version, protocol.Version)
		case protocol.Start, protocol.Send, protocol.Reply, protocol.Stop:
			s.forward(ctx, m)
		case protocol.Fetch:
			wg.Go(func() { s.fetch(c, m) })
		default:
			log.Printf("[WARN] skipped: the core sent the message %s", name(m))
		}
	}
}

// welcome takes the welcome of c. The first one of the process gives the
// next number. Each one drops the events up to stored, and lets c send the
// rest.
func (s *servo) welcome(c *conn, stored int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.next == 0 {
		s.next = stored + 1
	}
	s.drop(stored)
	c.welcomed = true
	s.conn = c
	s.wakeWriter()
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

// drop drops each queued event up to seq. clear lets their bodies go, and the
// next append that grows the queue lets its old array go. The caller holds
// s.mu.
func (s *servo) drop(seq int64) {
	i, _ := slices.BinarySearchFunc(s.queue, seq+1, bySeq)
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
// cut makes it fit, or the body does not encode, emit logs it, puts
// Ended{failed} in its place, and reports false: the session ends. Else it
// reports true.
func (s *servo) emit(session uuid.UUID, body protocol.EventBody) bool {
	b, ok, err := fit(body)
	switch {
	case err != nil:
		why := err.Error()
		log.Printf("[WARN] dropped: session %v: %s", session, why)
		b = failed(why)
	case !ok:
		raw, _ := protocol.Marshal(body)
		log.Printf("[WARN] dropped: session %v: the %s of %d bytes does not fit in a message", session, name(body), len(raw))
		b = failed(fmt.Sprintf("an event of %d bytes does not fit in a message", len(raw)))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.number(session, b)
	return ok
}

// number gives body the next number, puts it in the queue, and wakes the
// writer. Its session follows it under the same hold of s.mu, so a hello and
// the goroutine that reads find the session as its numbers leave it: after an
// Ended it has ended, after a TurnEnded it is idle, and after a Question
// that question is open. The caller holds s.mu.
func (s *servo) number(session uuid.UUID, body protocol.EventBody) {
	s.last = s.next
	s.next++
	s.queue = append(s.queue, protocol.Event{Seq: s.last, Session: session, At: time.Now().UnixMilli(), Body: body})
	if ses := s.sessions[session]; ses != nil {
		ses.follow(body)
	}
	s.wakeWriter()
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

// name gives the tag of an unknown message, and else the Go type of v, a
// message or a body, for the log.
func name(v any) string {
	if u, ok := v.(protocol.UnknownMessage); ok {
		return strconv.Quote(u.Tag)
	}
	return strings.TrimPrefix(fmt.Sprintf("%T", v), "protocol.")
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
