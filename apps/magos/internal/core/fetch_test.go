package core

import (
	"testing"
	"time"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// fetched seeds a session S of Servo V with a file F in a fresh core, and
// connects a client C. The Servo does not connect.
func fetched(t *testing.T) (sock string, v, s, f uuid.UUID, c *peer) {
	t.Helper()
	dir := shortDir(t)
	v, s, f = uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	seed(t, dir, dispatched(v, s),
		entryOf(v, s, protocol.FileRef{ID: f, Name: "a.txt", MediaType: "text/plain", Size: 3, SHA256: "x"}))
	sock = startCore(t, Config{Dir: dir})
	c, _ = client(t, sock, nil)
	return sock, v, s, f, c
}

// answer reads until the next part or result, and drops the entries before
// it.
func (p *peer) answer() protocol.Message {
	p.t.Helper()
	for {
		switch m := p.next().(type) {
		case protocol.LogEntry:
		default:
			return m
		}
	}
}

// wantFetch reads the fetch that the core forwards to the Servo.
func (p *peer) wantFetch() protocol.Fetch {
	p.t.Helper()
	m, ok := p.next().(protocol.Fetch)
	if !ok {
		p.t.Fatalf("got %#v, want a fetch", m)
	}
	return m
}

func TestFetchPassesParts(t *testing.T) {
	sock, v, _, f, c := fetched(t)
	sv, _ := servo(t, sock, v, nil, 0)
	id := uuid.NewV7()
	c.send(protocol.Fetch{ID: id, File: &f})
	got := sv.wantFetch()
	if got.File == nil || *got.File != f || got.Session != nil {
		t.Fatalf("fetch %+v, want file %v", got, f)
	}
	sv.send(protocol.Part{ID: got.ID, Data: []byte("ab")})
	sv.send(protocol.Part{ID: got.ID, Data: []byte("c"), Last: true})
	same(t, c.answer(), protocol.Part{ID: id, Data: []byte("ab")})
	same(t, c.answer(), protocol.Part{ID: id, Data: []byte("c"), Last: true})
	same(t, c.answer(), protocol.CommandResult{ID: id, Outcome: protocol.OutcomeDone})
}

func TestFetchHarnessLog(t *testing.T) {
	sock, v, s, _, c := fetched(t)
	sv, _ := servo(t, sock, v, nil, 0)
	c.send(protocol.Fetch{ID: uuid.NewV7(), Session: &s})
	got := sv.wantFetch()
	if got.Session == nil || *got.Session != s || got.File != nil {
		t.Fatalf("fetch %+v, want session %v", got, s)
	}
}

func TestFetchRefusedAndUnavailable(t *testing.T) {
	_, v, s, f, c := fetched(t)
	for name, m := range map[string]protocol.Fetch{
		"unknown file":    {ID: uuid.NewV7(), File: &[]uuid.UUID{uuid.NewV7()}[0]},
		"unknown session": {ID: uuid.NewV7(), Session: &[]uuid.UUID{uuid.NewV7()}[0]},
		"both":            {ID: uuid.NewV7(), File: &f, Session: &s},
		"neither":         {ID: uuid.NewV7()},
	} {
		c.send(m)
		r, ok := c.answer().(protocol.CommandResult)
		if !ok || r.ID != m.ID || r.Outcome != protocol.OutcomeRefused || r.Reason == nil {
			t.Fatalf("%s: got %+v, want refused with a reason", name, r)
		}
	}
	for name, m := range map[string]protocol.Fetch{
		"file":    {ID: uuid.NewV7(), File: &f},
		"session": {ID: uuid.NewV7(), Session: &s},
	} {
		c.send(m)
		r, ok := c.answer().(protocol.CommandResult)
		if !ok || r.ID != m.ID || r.Outcome != protocol.OutcomeUnavailable {
			t.Fatalf("%s of %v away: got %+v, want unavailable", name, v, r)
		}
	}
}

func TestFetchServoGoesAwayMidway(t *testing.T) {
	sock, v, _, f, c := fetched(t)
	sv, _ := servo(t, sock, v, nil, 0)
	id := uuid.NewV7()
	c.send(protocol.Fetch{ID: id, File: &f})
	got := sv.wantFetch()
	sv.send(protocol.Part{ID: got.ID, Data: []byte("a")})
	same(t, c.answer(), protocol.Part{ID: id, Data: []byte("a")})
	start := time.Now()
	sv.conn.Close()
	r, ok := c.answer().(protocol.CommandResult)
	why := "the Servo went away"
	if !ok || r.ID != id || r.Outcome != protocol.OutcomeUnavailable || r.Reason == nil || *r.Reason != why {
		t.Fatalf("got %+v, want unavailable: %s", r, why)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("the result came after %v", d)
	}
}

func TestFetchErrorOfTheServo(t *testing.T) {
	sock, v, _, f, c := fetched(t)
	sv, _ := servo(t, sock, v, nil, 0)
	id := uuid.NewV7()
	c.send(protocol.Fetch{ID: id, File: &f})
	got := sv.wantFetch()
	why := "no such file"
	sv.send(protocol.Part{ID: got.ID, Last: true, Error: &why})
	same(t, c.answer(), protocol.Part{ID: id, Last: true, Error: &why})
	same(t, c.answer(), protocol.CommandResult{ID: id, Outcome: protocol.OutcomeUnavailable, Reason: &why})
}

func TestFetchAgainAfterAReconnect(t *testing.T) {
	sock, v, _, f, c := fetched(t)
	sv, _ := servo(t, sock, v, nil, 0)
	id := uuid.NewV7()
	c.send(protocol.Fetch{ID: id, File: &f})
	first := sv.wantFetch()
	sv.send(protocol.Part{ID: first.ID, Data: []byte("old")})
	same(t, c.answer(), protocol.Part{ID: id, Data: []byte("old")})
	c.conn.Close()

	c2, _ := client(t, sock, nil)
	c2.send(protocol.Fetch{ID: id, File: &f})
	second := sv.wantFetch()
	if second.ID == first.ID {
		t.Fatalf("the second fetch has the id of the first")
	}
	sv.send(protocol.Part{ID: first.ID, Data: []byte("stale"), Last: true})
	sv.send(protocol.Part{ID: second.ID, Data: []byte("new"), Last: true})
	same(t, c2.answer(), protocol.Part{ID: id, Data: []byte("new"), Last: true})
	same(t, c2.answer(), protocol.CommandResult{ID: id, Outcome: protocol.OutcomeDone})
}

func TestFetchFileOfAQuestion(t *testing.T) {
	dir := shortDir(t)
	v, s, f := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	q := ask(uuid.NewV7(), protocol.FreeText{})
	q.Attachments = []protocol.Attachment{
		protocol.LinkRef{URL: "https://example.com"},
		protocol.FileRef{ID: f, Name: "b", MediaType: "text/plain", Size: 1, SHA256: "x"},
	}
	seed(t, dir, dispatched(v, s), entryOf(v, s, q))
	sock := startCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	sv, _ := servo(t, sock, v, nil, 0)
	c.send(protocol.Fetch{ID: uuid.NewV7(), File: &f})
	sv.wantFetch()
}
