package main

import (
	"errors"
	"fmt"
	"net"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
	"github.com/magos-ai/magos/apps/magos/internal/servo"
)

// client is a client of the core, as the Mac app will be. It keeps its cursor
// and its entries, and fails the test on an entry whose number is not the one
// after its last. When its connection ends, it connects again with its
// cursor, and sends again each command that has no result, with the same id.
type client struct {
	t          *testing.T
	name, sock string
	quit, done chan struct{} // close closes quit, and run closes done.

	// mu guards the fields below. changed is closed at each change of them,
	// and made again.
	mu       sync.Mutex
	changed  chan struct{}
	nc       net.Conn         // nil between two connections
	w        *protocol.Writer // nil until the welcome of nc
	core     uuid.UUID
	welcomes int
	entries  []protocol.LogEntry
	fold     protocol.Folder
	waiting  []command // the commands with no result, in the order of their sends
	results  map[uuid.UUID]protocol.CommandResult
	parts    map[uuid.UUID][]byte // the data of the parts of the last send of each fetch
}

type command struct {
	id uuid.UUID
	m  protocol.Message
}

// connect starts the client name of the core at sock, and waits for its
// first welcome. Its first hello has no cursor.
func connect(t *testing.T, name, sock string) *client {
	t.Helper()
	c := &client{
		t: t, name: name, sock: sock, quit: make(chan struct{}), done: make(chan struct{}),
		changed: make(chan struct{}), results: map[uuid.UUID]protocol.CommandResult{}, parts: map[uuid.UUID][]byte{},
	}
	go c.run()
	t.Cleanup(c.close)
	c.wait("welcome", func() bool { return c.welcomes > 0 })
	return c
}

// run connects to the core until the client is closed. While the core is
// away, it dials every 10 ms.
func (c *client) run() {
	defer close(c.done)
	for {
		if nc, err := net.Dial("unix", c.sock); err == nil {
			c.serve(nc)
		}
		select {
		case <-c.quit:
			return
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// serve sends the hello on nc, with the cursor after the first welcome, and
// reads nc until it ends. Once the client is closed, it sends nothing.
func (c *client) serve(nc net.Conn) {
	defer nc.Close()
	r, w := protocol.NewReader(nc), protocol.NewWriter(nc)
	c.mu.Lock()
	select {
	case <-c.quit:
		c.mu.Unlock()
		return
	default:
	}
	c.nc = nc
	h := protocol.Hello{Role: protocol.RoleApp, Version: protocol.Version}
	if c.welcomes > 0 {
		// The entries run from 1 with no gap: their count is the last number.
		h.Cursor = &protocol.Cursor{Core: c.core, Seq: int64(len(c.entries))}
	}
	c.mu.Unlock()
	err := w.Write(h)
	for err == nil {
		var m protocol.Message
		if m, err = r.Read(); err == nil {
			c.mu.Lock()
			err = c.take(w, m)
			close(c.changed) // This wakes each wait.
			c.changed = make(chan struct{})
			c.mu.Unlock()
		}
	}
	c.mu.Lock()
	c.nc, c.w = nil, nil
	c.mu.Unlock()
}

// take takes a message of the core that came on the connection of w. It
// gives an error that ends the connection. The caller holds c.mu.
func (c *client) take(w *protocol.Writer, m protocol.Message) error {
	switch m := m.(type) {
	case protocol.Welcome:
		assert.False(c.t, m.Reset, "client %s: the core does not take its cursor", c.name)
		c.core, c.w = m.Core, w
		c.welcomes++
		for _, cmd := range c.waiting {
			// A fetch sent again gets all its parts again.
			delete(c.parts, cmd.id)
			if err := w.Write(cmd.m); err != nil {
				return fmt.Errorf("send a waiting command again: %w", err)
			}
		}
	case protocol.LogEntry:
		if !assert.Equal(c.t, int64(len(c.entries))+1, m.Seq, "client %s: the number of the entry", c.name) {
			return errors.New("an entry out of order")
		}
		c.entries = append(c.entries, m)
		c.fold.Add(m)
	case protocol.CommandResult:
		c.results[m.ID] = m
		c.waiting = slices.DeleteFunc(c.waiting, func(cmd command) bool { return cmd.id == m.ID })
	case protocol.Part:
		c.parts[m.ID] = append(c.parts[m.ID], m.Data...)
	}
	return nil
}

// wait waits at most waitLimit until ok holds. ok runs with c.mu held.
func (c *client) wait(what string, ok func() bool) {
	c.t.Helper()
	deadline := time.After(waitLimit)
	for {
		c.mu.Lock()
		done, changed := ok(), c.changed
		c.mu.Unlock()
		if done {
			return
		}
		select {
		case <-changed:
		case <-deadline:
			require.Failf(c.t, "wait timed out", "client %s: no %s within %v", c.name, what, waitLimit)
		}
	}
}

// send sends the command m, whose id is id, and keeps it until its result.
// With no welcome now, the next welcome sends it.
func (c *client) send(id uuid.UUID, m protocol.Message) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.waiting = append(c.waiting, command{id, m})
	if c.w != nil {
		_ = c.w.Write(m) // After a failed write, the next welcome sends m again.
	}
}

// dispatch waits for a servoConnected after since, as the core refuses a
// dispatch with no Servo. Then it dispatches a script of steps.
func (c *client) dispatch(since int64, steps ...servo.Step) uuid.UUID {
	c.t.Helper()
	find(c, func(e protocol.LogEntry, _ protocol.ServoConnected) bool { return e.At > since })
	prompt, err := protocol.Marshal(steps)
	require.NoError(c.t, err)
	id := uuid.NewV7()
	c.send(id, protocol.Dispatch{ID: id, Harness: "script", Prompt: string(prompt)})
	return id
}

// outcome waits for the result of command id, and checks its outcome.
func (c *client) outcome(id uuid.UUID, o protocol.Outcome) protocol.CommandResult {
	c.t.Helper()
	var r protocol.CommandResult
	c.wait("result of "+id.String(), func() bool {
		var ok bool
		r, ok = c.results[id]
		return ok
	})
	require.Equal(c.t, o, r.Outcome, "client %s: the outcome of the result of %v, %s", c.name, id, marshal(c.t, r))
	return r
}

// fetched gives the data of the parts of fetch id.
func (c *client) fetched(id uuid.UUID) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.parts[id]
}

// session waits for the dispatched of command id, and gives its session.
func (c *client) session(id uuid.UUID) uuid.UUID {
	c.t.Helper()
	e, _ := find(c, func(_ protocol.LogEntry, d protocol.Dispatched) bool { return d.Command == id })
	return *e.Session
}

// status waits until session id has the status st, and gives the session.
func (c *client) status(id uuid.UUID, st protocol.Status) protocol.Session {
	c.t.Helper()
	var s protocol.Session
	c.wait(fmt.Sprintf("session %v %s", id, st), func() bool {
		var ok bool
		s, ok = c.fold.Session(id)
		return ok && s.Status == st
	})
	return s
}

// question waits until session id waits at one question, and gives it.
func (c *client) question(id uuid.UUID) protocol.Question {
	c.t.Helper()
	s := c.status(id, protocol.StatusWaiting)
	require.Len(c.t, s.Questions, 1, "client %s: the open questions of session %v", c.name, id)
	return s.Questions[0]
}

// drop closes the connection, and waits until the client connects again.
func (c *client) drop() {
	c.t.Helper()
	c.mu.Lock()
	n := c.welcomes
	if c.nc != nil {
		c.nc.Close()
	}
	c.mu.Unlock()
	c.wait("new welcome", func() bool { return c.welcomes > n })
}

// close stops the client, and waits for its goroutine.
func (c *client) close() {
	c.mu.Lock()
	select {
	case <-c.quit:
	default:
		close(c.quit)
	}
	if c.nc != nil {
		c.nc.Close()
	}
	c.mu.Unlock()
	<-c.done
}

// find waits for the first entry of c with a body of the type T that ok
// accepts, and gives the entry and its body.
func find[T protocol.EventBody](c *client, ok func(protocol.LogEntry, T) bool) (protocol.LogEntry, T) {
	c.t.Helper()
	var (
		e protocol.LogEntry
		b T
	)
	c.wait(fmt.Sprintf("entry %T", b), func() bool {
		for _, e = range c.entries {
			var is bool
			if b, is = e.Body.(T); is && ok(e, b) {
				return true
			}
		}
		return false
	})
	return e, b
}
