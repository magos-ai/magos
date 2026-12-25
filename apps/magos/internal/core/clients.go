package core

import (
	"log"
	"maps"
	"slices"
	"uuid"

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
		switch m := m.(type) {
		case protocol.Fetch:
			c.startFetch(k, m)
		case protocol.Inspect:
			c.startInspect(k, m)
		case protocol.ReadTask:
			c.readTask(k, m)
		default:
			if !c.command(k, m) && !c.manage(k, m) {
				log.Printf("[WARN] skipped: %s sent the message %s", k.who, protocol.Name(m))
			}
		}
	}
}

// helloClient answers the hello of a client, and registers the wake channel
// of its entry stream. A client that asks for the overview gets a copy of it
// in the welcome, with the workspaces (ADR 0009), the settings, the Servos online in the
// order of their ids, and stored, the last number that it holds, and its
// stream starts after stored: c.mu keeps each new entry out until all are
// read (ADR 0008). Else the stream starts after the
// cursor. It starts at 1 with no cursor, and when the cursor names another
// core or a number past the end of the log: then the welcome says reset. An
// error of the store fails the hello.
func (c *core) helloClient(k *conn, h protocol.Hello) (int64, chan struct{}, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var from int64
	last, err := c.store.last()
	if err != nil {
		return 0, nil, err
	}
	welcome := protocol.Welcome{Version: protocol.Version, Core: c.store.coreID()}
	switch cur := h.Cursor; {
	case h.Overview != nil && *h.Overview:
		// ponytail: the welcome holds every session and every open question,
		// so it passes MaxMessageBytes near 15,000 sessions, or sooner with
		// questions of megabytes (one can take MaxBodyBytes), and the writer
		// then closes the connection at each connect; send only the sessions
		// that have not ended, or pages, or the questions apart, then.
		o := c.fold.Copy()
		// ponytail: the welcome holds every workspace, project and live grant;
		// about 2,700 grants at their longest fill MaxMessageBytes; send them
		// apart, or in pages, then.
		ws, err := c.store.workspaces()
		if err != nil {
			return 0, nil, err
		}
		servos := slices.SortedFunc(maps.Keys(c.servos), uuid.UUID.Compare)
		settings, err := c.store.settings()
		if err != nil {
			return 0, nil, err
		}
		welcome.Settings = &settings
		welcome.Overview, welcome.Stored, welcome.Workspaces, from = &o, last, &ws, last
		welcome.Servos, welcome.Connectors = &servos, &builtIn.list
	case cur != nil:
		welcome.Reset = cur.Core != c.store.coreID() || cur.Seq > last
		if !welcome.Reset {
			from = cur.Seq
		}
	}
	wake := make(chan struct{}, 1)
	c.clients[k] = wake
	k.send(welcome)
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
			k.logClose(err)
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
