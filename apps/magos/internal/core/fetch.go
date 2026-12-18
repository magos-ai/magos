package core

import (
	"log"
	"maps"
	"slices"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// fetch is a fetch of a client that the core forwarded to a Servo. Nothing of
// it is stored. It lives in core.fetches under the id that the core made, and
// ends at its last part, at the close of its Servo connection, and at the
// close of its client.
type fetch struct {
	client   *conn
	clientID uuid.UUID
	servo    *servoConn
	inspect  bool // an inspection of a link: it ends at its inspected, no part
}

// startFetch runs the fetch of a client: it names a file, a session or a
// connector. The core forwards a file or a session to the Servo that holds
// it, and the list command of a connector to the Servo of the first id. The
// result comes after the last part. A refused or an unavailable fetch gets
// its result at once.
func (c *core) startFetch(k *conn, m protocol.Fetch) {
	c.mu.Lock()
	defer c.mu.Unlock()
	answer := func(o protocol.Outcome, why string) {
		k.send(protocol.CommandResult{ID: m.ID, Outcome: o, Reason: &why})
	}
	named := 0
	for _, set := range []bool{m.File != nil, m.Session != nil, m.Connector != nil} {
		if set {
			named++
		}
	}
	var servo uuid.UUID
	forward := protocol.Fetch{File: m.File, Session: m.Session}
	switch {
	case m.Command != nil:
		answer(protocol.OutcomeRefused, "a client sends no command")
		return
	case named != 1:
		answer(protocol.OutcomeRefused, "a fetch names one file, one session or one connector")
		return
	case m.File != nil:
		v, ok := c.files[*m.File]
		if !ok {
			answer(protocol.OutcomeRefused, "the log holds no such file")
			return
		}
		servo = v
	case m.Session != nil:
		s, ok := c.fold.Session(*m.Session)
		if !ok {
			answer(protocol.OutcomeRefused, "the session does not exist")
			return
		}
		servo = s.Servo
	default:
		e, ok := builtIn.byID[*m.Connector]
		switch {
		case !ok:
			answer(protocol.OutcomeRefused, "the core does not know the connector")
			return
		case e.List == nil:
			answer(protocol.OutcomeRefused, "the connector gives no list")
			return
		case len(c.servos) == 0:
			answer(protocol.OutcomeUnavailable, "no Servo is online")
			return
		}
		// ponytail: the first Servo by id; the Servo of the app's computer
		// first when a Servo runs elsewhere (#21).
		servo = slices.MinFunc(slices.Collect(maps.Keys(c.servos)), uuid.UUID.Compare)
		forward = protocol.Fetch{Command: new(slices.Clone(e.List))}
	}
	sc := c.servos[servo]
	if sc == nil {
		answer(protocol.OutcomeUnavailable, "the Servo is not connected")
		return
	}
	forward.ID = uuid.NewV7()
	c.fetches[forward.ID] = &fetch{client: k, clientID: m.ID, servo: sc}
	sc.send(forward)
}

// part passes a part of the Servo sc to the client of its fetch. A part with
// an id that the core does not wait for on this connection is dropped.
func (c *core) part(sc *servoConn, p protocol.Part) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f := c.fetches[p.ID]
	if f == nil || f.servo != sc || f.inspect {
		log.Printf("[WARN] skipped: %s sent a part of a fetch that the core does not wait for", sc.who)
		return
	}
	// ponytail: a fetch of more than 32 parts can close a slow client, as its
	// entry stream can hold the other 32 places of its queue; flow control in
	// the protocol when large files come (#50).
	f.client.send(protocol.Part{ID: f.clientID, Data: p.Data, Last: p.Last, Error: p.Error})
	if !p.Last {
		return
	}
	delete(c.fetches, p.ID)
	r := protocol.CommandResult{ID: f.clientID, Outcome: protocol.OutcomeDone}
	if p.Error != nil {
		r.Outcome, r.Reason = protocol.OutcomeUnavailable, p.Error
	}
	f.client.send(r)
}

// clientFetchesGone ends the fetches of the client k. The caller holds c.mu.
func (c *core) clientFetchesGone(k *conn) {
	for id, f := range c.fetches {
		if f.client == k {
			delete(c.fetches, id)
		}
	}
}

// servoFetchesGone ends the fetches that went on the connection sc, and tells
// their clients. The caller holds c.mu.
func (c *core) servoFetchesGone(sc *servoConn) {
	why := "the Servo went away"
	for id, f := range c.fetches {
		if f.servo == sc {
			delete(c.fetches, id)
			f.client.send(protocol.CommandResult{ID: f.clientID, Outcome: protocol.OutcomeUnavailable, Reason: &why})
		}
	}
}

// trackFiles keeps files in step with the log: the id of each file that a
// body holds, as a file or as an attachment of a question, names its Servo. A
// link is no file. The caller holds c.mu.
func (c *core) trackFiles(e protocol.LogEntry) {
	if e.Servo == nil {
		return
	}
	switch b := e.Body.(type) {
	case protocol.FileRef:
		c.files[b.ID] = *e.Servo
	case protocol.Question:
		for _, a := range b.Attachments {
			if f, ok := a.(protocol.FileRef); ok {
				c.files[f.ID] = *e.Servo
			}
		}
	}
}
