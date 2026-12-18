package core

import (
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// fetchSetup is what fetched makes: the socket of the core, the ids of Servo V,
// session S and file F, and the client C.
type fetchSetup struct {
	sock    string
	v, s, f uuid.UUID
	c       *peer
}

// fetched seeds a session S of Servo V with a file F in a fresh core, and
// connects a client C. The Servo does not connect.
func fetched(t *testing.T) fetchSetup {
	t.Helper()
	dir := shortDir(t)
	fx := fetchSetup{v: uuid.NewV7(), s: uuid.NewV7(), f: uuid.NewV7()}
	seed(t, dir, dispatched(fx.v, fx.s),
		entryOf(fx.v, fx.s, protocol.FileRef{ID: fx.f, Name: "a.txt", MediaType: "text/plain", Size: 3, SHA256: "x"}))
	fx.sock = startCore(t, Config{Dir: dir})
	fx.c, _ = client(t, fx.sock, nil)
	return fx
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
	require.True(p.t, ok, "got %#v, want a fetch", m)
	return m
}

func TestFetchPassesParts(t *testing.T) {
	fx := fetched(t)
	sv, _ := servo(t, fx.sock, fx.v, resume{})
	id := uuid.NewV7()
	fx.c.send(protocol.Fetch{ID: id, File: &fx.f})
	got := sv.wantFetch()
	require.NotNil(t, got.File, "the fetch names the file")
	require.Equal(t, fx.f, *got.File, "the file of the fetch")
	require.Nil(t, got.Session, "the fetch of a file names no session")
	sv.send(protocol.Part{ID: got.ID, Data: []byte("ab")})
	sv.send(protocol.Part{ID: got.ID, Data: []byte("c"), Last: true})
	same(t, fx.c.answer(), protocol.Part{ID: id, Data: []byte("ab")})
	same(t, fx.c.answer(), protocol.Part{ID: id, Data: []byte("c"), Last: true})
	same(t, fx.c.answer(), protocol.CommandResult{ID: id, Outcome: protocol.OutcomeDone})
}

func TestFetchHarnessLog(t *testing.T) {
	fx := fetched(t)
	sv, _ := servo(t, fx.sock, fx.v, resume{})
	fx.c.send(protocol.Fetch{ID: uuid.NewV7(), Session: &fx.s})
	got := sv.wantFetch()
	require.NotNil(t, got.Session, "the fetch names the session")
	require.Equal(t, fx.s, *got.Session, "the session of the fetch")
	require.Nil(t, got.File, "the fetch of a session names no file")
}

func TestFetchRefusedAndUnavailable(t *testing.T) {
	fx := fetched(t)
	for name, m := range map[string]protocol.Fetch{
		"unknown file":    {ID: uuid.NewV7(), File: new(uuid.NewV7())},
		"unknown session": {ID: uuid.NewV7(), Session: new(uuid.NewV7())},
		"both":            {ID: uuid.NewV7(), File: &fx.f, Session: &fx.s},
		"neither":         {ID: uuid.NewV7()},
	} {
		fx.c.send(m)
		r, ok := fx.c.answer().(protocol.CommandResult)
		require.True(t, ok, "%s: the answer is not a result", name)
		require.Equal(t, m.ID, r.ID, "%s: the id of the result", name)
		require.Equal(t, protocol.OutcomeRefused, r.Outcome, "%s: the outcome", name)
		require.NotNil(t, r.Reason, "%s: the reason", name)
	}
	for name, m := range map[string]protocol.Fetch{
		"file":    {ID: uuid.NewV7(), File: &fx.f},
		"session": {ID: uuid.NewV7(), Session: &fx.s},
	} {
		fx.c.send(m)
		r, ok := fx.c.answer().(protocol.CommandResult)
		require.True(t, ok, "%s of %v away: the answer is not a result", name, fx.v)
		require.Equal(t, m.ID, r.ID, "%s of %v away: the id of the result", name, fx.v)
		require.Equal(t, protocol.OutcomeUnavailable, r.Outcome, "%s of %v away: the outcome", name, fx.v)
	}
}

func TestFetchServoGoesAwayMidway(t *testing.T) {
	fx := fetched(t)
	sv, _ := servo(t, fx.sock, fx.v, resume{})
	id := uuid.NewV7()
	fx.c.send(protocol.Fetch{ID: id, File: &fx.f})
	got := sv.wantFetch()
	sv.send(protocol.Part{ID: got.ID, Data: []byte("a")})
	same(t, fx.c.answer(), protocol.Part{ID: id, Data: []byte("a")})
	start := time.Now()
	sv.conn.Close()
	r, ok := fx.c.answer().(protocol.CommandResult)
	why := "the Servo went away"
	require.True(t, ok, "the answer is not a result")
	require.Equal(t, id, r.ID, "the id of the result")
	require.Equal(t, protocol.OutcomeUnavailable, r.Outcome, "the outcome")
	require.NotNil(t, r.Reason, "the reason")
	require.Equal(t, why, *r.Reason, "the reason")
	require.LessOrEqual(t, time.Since(start), time.Second, "the result came late")
}

func TestFetchErrorOfTheServo(t *testing.T) {
	fx := fetched(t)
	sv, _ := servo(t, fx.sock, fx.v, resume{})
	id := uuid.NewV7()
	fx.c.send(protocol.Fetch{ID: id, File: &fx.f})
	got := sv.wantFetch()
	why := "no such file"
	sv.send(protocol.Part{ID: got.ID, Last: true, Error: &why})
	same(t, fx.c.answer(), protocol.Part{ID: id, Last: true, Error: &why})
	same(t, fx.c.answer(), protocol.CommandResult{ID: id, Outcome: protocol.OutcomeUnavailable, Reason: &why})
}

func TestFetchAgainAfterAReconnect(t *testing.T) {
	fx := fetched(t)
	sv, _ := servo(t, fx.sock, fx.v, resume{})
	id := uuid.NewV7()
	fx.c.send(protocol.Fetch{ID: id, File: &fx.f})
	first := sv.wantFetch()
	sv.send(protocol.Part{ID: first.ID, Data: []byte("old")})
	same(t, fx.c.answer(), protocol.Part{ID: id, Data: []byte("old")})
	fx.c.conn.Close()

	c2, _ := client(t, fx.sock, nil)
	c2.send(protocol.Fetch{ID: id, File: &fx.f})
	second := sv.wantFetch()
	require.NotEqual(t, first.ID, second.ID, "the second fetch has the id of the first")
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
	sv, _ := servo(t, sock, v, resume{})
	c.send(protocol.Fetch{ID: uuid.NewV7(), File: &f})
	sv.wantFetch()
}

func TestFetchList(t *testing.T) {
	fx := fetched(t)
	gh := builtIn.list[0].ID
	servo(t, fx.sock, uuid.NewV7(), resume{})
	// The list goes to the Servo of the first id: fx.v is older.
	sv, _ := servo(t, fx.sock, fx.v, resume{})
	id := uuid.NewV7()
	fx.c.send(protocol.Fetch{ID: id, Connector: &gh})
	got := sv.wantFetch()
	e, _ := builtIn.entry(gh)
	same(t, got, protocol.Fetch{ID: got.ID, Command: &e.List})
	sv.send(protocol.Part{ID: got.ID, Data: []byte("Acme/Shop\n"), Last: true})
	same(t, fx.c.answer(), protocol.Part{ID: id, Data: []byte("Acme/Shop\n"), Last: true})
	same(t, fx.c.answer(), protocol.CommandResult{ID: id, Outcome: protocol.OutcomeDone})
}

func TestFetchListRefused(t *testing.T) {
	withConnectors(t, `[{"id":"plain","title":"Plain"},{"id":"git","title":"Git","list":["git","ls"]}]`)
	sock := startCore(t, Config{Dir: shortDir(t)})
	c, _ := client(t, sock, nil)
	ask := func(m protocol.Fetch) string {
		t.Helper()
		c.send(m)
		r, ok := c.answer().(protocol.CommandResult)
		require.True(t, ok, "the answer is not a result")
		require.Equal(t, m.ID, r.ID, "the id of the result")
		return show(r)
	}
	one := "refused: a fetch names one file, one session or one connector"
	for _, row := range []struct {
		name string
		m    protocol.Fetch
		want string
	}{
		{"a command of a client", protocol.Fetch{Connector: new("git"), Command: &[]string{"sh"}}, "refused: a client sends no command"},
		{"a command alone", protocol.Fetch{Command: &[]string{"sh"}}, "refused: a client sends no command"},
		{"a file and a connector", protocol.Fetch{File: new(uuid.NewV7()), Connector: new("git")}, one},
		{"a session and a connector", protocol.Fetch{Session: new(uuid.NewV7()), Connector: new("git")}, one},
		{"an unknown connector", protocol.Fetch{Connector: new("gitlab")}, "refused: the core does not know the connector"},
		{"a connector with no list", protocol.Fetch{Connector: new("plain")}, "refused: the connector gives no list"},
		{"no Servo", protocol.Fetch{Connector: new("git")}, "unavailable: no Servo is online"},
	} {
		t.Run(row.name, func(t *testing.T) {
			row.m.ID = uuid.NewV7()
			require.Equal(t, row.want, ask(row.m))
		})
	}
}
