package core

import (
	"fmt"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// serveClient runs the connection of a client after its hello: it streams
// the log from the cursor of the hello, and runs the commands of the client.
func (c *core) serveClient(k *conn, r *protocol.Reader, h protocol.Hello) {
	k.who = "a client"
	c.wg.Go(k.write)
	from, wake, err := c.helloClient(k, h)
	if err != nil {
		k.logClose(err)
		return
	}
	defer c.clientGone(k)
	c.wg.Go(func() { c.stream(k, wake, from) })
	for {
		m, err := r.Read()
		if err != nil {
			k.readFailed(err)
			return
		}
		if f, ok := m.(protocol.Fetch); ok {
			c.startFetch(k, f)
		} else if !c.command(k, m) {
			c.log.Printf("skipped: %s sent the message %s", k.who, name(m))
		}
	}
}

// helloClient answers the hello of a client, and registers the wake channel
// of its entry stream. The stream starts after the cursor. It starts at 1
// with no cursor, and when the cursor names another core or a number past
// the end of the log: then the welcome says reset.
func (c *core) helloClient(k *conn, h protocol.Hello) (from int64, wake chan struct{}, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	last, err := c.store.last()
	if err != nil {
		return 0, nil, err
	}
	reset := false
	if cur := h.Cursor; cur != nil {
		reset = cur.Core != c.store.coreID() || cur.Seq > last
		if !reset {
			from = cur.Seq
		}
	}
	wake = make(chan struct{}, 1)
	c.clients[k] = wake
	k.send(protocol.Welcome{Version: protocol.Version, Core: c.store.coreID(), Reset: reset})
	return from, wake, nil
}

func (c *core) clientGone(k *conn) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.clients, k)
	c.clientFetchesGone(k)
}

// stream sends a client each entry after from, in pages of the log, and then
// each new entry when addEntry wakes it. It waits for room in the queue of
// its own connection, so a slow client stops nobody else.
func (c *core) stream(k *conn, wake <-chan struct{}, from int64) {
	for {
		// ponytail: a page holds up to 500 entries in memory, each up to 16
		// MiB; read pages by size when large entries are common.
		page, err := c.store.after(from, pageSize)
		if err != nil {
			k.logClose(fmt.Errorf("the log: %w", err))
			k.close()
			return
		}
		for _, e := range page {
			if !k.put(e) {
				return
			}
			from = e.Seq
		}
		if len(page) == pageSize {
			continue
		}
		select {
		case <-wake:
		case <-k.done:
			return
		}
	}
}
