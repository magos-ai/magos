package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

const (
	// queueSize is the count of messages that wait for the writer of a
	// connection.
	queueSize = 64
	// helloTimeout is the time in which the first message must come.
	helloTimeout = 5 * time.Second
)

// conn is one connection. Its writer goroutine writes the messages of its
// queue in order, so that a sender never waits for the peer.
type conn struct {
	nc  net.Conn
	log *log.Logger
	// who names the peer in the log. It is set before the writer starts.
	who   string
	queue chan protocol.Message
	// taken gets a signal each time the writer takes a message from the
	// queue.
	taken chan struct{}
	done  chan struct{}
	once  sync.Once
}

// serve runs one connection: its first message must be a hello, and the
// hello gives the role. It returns when the connection closes, or when ctx
// ends. It closes the connection after the cleanup of its role, so a peer
// that sees the close finds the cleanup done.
func (c *core) serve(ctx context.Context, nc net.Conn) {
	k := newConn(nc, c.log)
	defer k.close()
	stop := context.AfterFunc(ctx, k.close)
	defer stop()

	r := protocol.NewReader(nc)
	if err := nc.SetReadDeadline(time.Now().Add(helloTimeout)); err != nil {
		k.logClose(err)
		return
	}
	m, err := r.Read()
	if errors.Is(err, os.ErrDeadlineExceeded) {
		err = errors.New("it sent no hello within 5 s")
	}
	if err != nil {
		k.readFailed(err)
		return
	}
	if err := nc.SetReadDeadline(time.Time{}); err != nil {
		k.logClose(err)
		return
	}
	h, ok := m.(protocol.Hello)
	if !ok {
		c.log.Printf("closed: a connection: its first message is %s, not a hello", name(m))
		return
	}
	if h.Version != protocol.Version {
		// The writer does not run yet, so this message is the last one. A
		// write that fails changes nothing: the connection closes next.
		_ = protocol.NewWriter(nc).Write(protocol.VersionMismatch{Version: protocol.Version, Theirs: h.Version})
		c.log.Printf("closed: a connection: it speaks version %d, and the core %d", h.Version, protocol.Version)
		return
	}
	switch h.Role {
	case protocol.RoleServo:
		c.serveServo(ctx, k, r, h)
	case protocol.RoleApp:
		c.serveClient(k, r, h)
	default:
		c.log.Printf("closed: a connection: its hello has the role %q", h.Role)
	}
}

func newConn(nc net.Conn, logger *log.Logger) *conn {
	return &conn{
		nc: nc, log: logger, who: "a connection",
		queue: make(chan protocol.Message, queueSize), taken: make(chan struct{}, 1), done: make(chan struct{}),
	}
}

// send puts m in the queue and never waits, so a caller can hold c.mu. When
// the queue is full, the peer reads too slowly: send closes the connection,
// logs it, and returns false.
func (k *conn) send(m protocol.Message) bool {
	select {
	case <-k.done:
		return false
	default:
	}
	select {
	case k.queue <- m:
		return true
	default:
		k.log.Printf("closed: %s: it reads too slowly, and its queue of %d messages is full", k.who, queueSize)
		k.close()
		return false
	}
}

// put waits until the queue holds fewer than half of its places, and then
// puts m in it. So the messages of send always find room. put reports false
// when the connection closes first.
func (k *conn) put(m protocol.Message) bool {
	for len(k.queue) >= queueSize/2 {
		select {
		case <-k.taken:
		case <-k.done:
			return false
		}
	}
	select {
	case k.queue <- m:
		return true
	case <-k.done:
		return false
	}
}

// write is the writer goroutine.
func (k *conn) write() {
	w := protocol.NewWriter(k.nc)
	for {
		select {
		case m := <-k.queue:
			select {
			case k.taken <- struct{}{}:
			default:
			}
			if err := w.Write(m); err != nil {
				k.logClose(err)
				k.close()
				return
			}
		case <-k.done:
			return
		}
	}
}

// close closes the connection once. It takes no lock, so a caller can hold
// c.mu; the reader goroutine of the connection does the cleanup that needs
// the lock.
func (k *conn) close() {
	k.once.Do(func() {
		close(k.done)
		k.nc.Close()
	})
}

// logClose logs why the connection closes. It logs nothing when the
// connection is closed already: who closed it logged why, or the core stops.
func (k *conn) logClose(why error) {
	select {
	case <-k.done:
	default:
		k.log.Printf("closed: %s: %v", k.who, why)
	}
}

// readFailed logs why the reader stops, unless the peer closed the
// connection.
func (k *conn) readFailed(err error) {
	if !errors.Is(err, io.EOF) {
		k.logClose(err)
	}
}

// name gives the tag of an unknown message, and else the Go type of v, a
// message or a body, for the log.
func name(v any) string {
	if u, ok := v.(protocol.UnknownMessage); ok {
		return strconv.Quote(u.Tag)
	}
	return strings.TrimPrefix(fmt.Sprintf("%T", v), "protocol.")
}
