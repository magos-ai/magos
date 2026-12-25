package core

import (
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// readTask sends a client each entry of the sessions of a task past m.After, up
// to the end of the log at the request, and then the result. A session of an
// older build, which has no task, reads by its own id. The read waits for room
// in the queue of its connection, apart from the reader of that connection.
func (c *core) readTask(k *conn, m protocol.ReadTask) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var sessions []uuid.UUID
	if s, ok := c.fold.Session(m.Task); ok && s.Task == nil {
		sessions = []uuid.UUID{s.ID}
	} else {
		steps, why := c.taskSteps(m.Task)
		if why != "" {
			k.send(refused(m.ID, why))
			return
		}
		for _, s := range steps {
			sessions = append(sessions, s.ID)
		}
	}
	until, err := c.store.last()
	if err != nil {
		k.logClose(err)
		k.close()
		return
	}
	c.wg.Go(func() { c.sendTask(k, m, taskRead{sessions, until}) })
}

// taskRead is what a read of a task gives: the entries of the sessions up to
// the number until.
type taskRead struct {
	sessions []uuid.UUID
	until    int64
}

func (c *core) sendTask(k *conn, m protocol.ReadTask, read taskRead) {
	for after := m.After; ; {
		page, err := c.store.ofSessions(read.sessions, span{after, read.until, pageSize})
		if err != nil {
			k.logClose(err)
			k.close()
			return
		}
		for _, e := range page {
			if !k.put(protocol.TaskEntry{ID: m.ID, Entry: e}) {
				return
			}
			after = e.Seq
		}
		if len(page) < pageSize {
			k.put(protocol.CommandResult{ID: m.ID, Outcome: protocol.OutcomeDone})
			return
		}
	}
}
