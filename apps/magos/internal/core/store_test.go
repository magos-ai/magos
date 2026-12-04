package core

import (
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"uuid"

	_ "modernc.org/sqlite"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

func newStore(t *testing.T) *store {
	t.Helper()
	s, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func entry(servo *uuid.UUID, body protocol.EventBody) protocol.LogEntry {
	return protocol.LogEntry{At: 1, Servo: servo, Body: body}
}

func TestMigrationsAreNumbered(t *testing.T) {
	names, err := migrationNames()
	if err != nil {
		t.Fatal(err)
	}
	if err = checkNumbers(names); err != nil {
		t.Fatal(err)
	}
	err = checkNumbers([]string{"0001_a.sql", "0003_b.sql"})
	if err == nil || !strings.Contains(err.Error(), "0002") {
		t.Fatalf("a gap must fail and name 0002, got %v", err)
	}
	if err := checkNumbers([]string{"0001_a.sql", "0001_b.sql"}); err == nil {
		t.Fatal("a copy must fail")
	}
}

func TestNewerDatabaseStops(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("PRAGMA user_version = 99"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	_, err = openStore(dir)
	if err == nil || !strings.Contains(err.Error(), "version 99") {
		t.Fatalf("want an error with version 99, got %v", err)
	}
}

func TestCoreIDStays(t *testing.T) {
	dir := t.TempDir()
	a, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	id := a.coreID()
	if err = a.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if id == uuid.Nil() || b.coreID() != id {
		t.Fatalf("core id changed: %v then %v", id, b.coreID())
	}
}

func TestEventCopyIsDropped(t *testing.T) {
	s := newStore(t)
	v := uuid.NewV7()
	e := entry(&v, protocol.AgentText{Text: "a"})
	if _, ok, err := s.add(e, 4); err != nil || !ok {
		t.Fatalf("first add: %v %v", ok, err)
	}
	if _, ok, err := s.add(e, 4); err != nil || ok {
		t.Fatalf("copy must be dropped: %v %v", ok, err)
	}
	got, err := s.after(0, 10)
	if err != nil || len(got) != 1 {
		t.Fatalf("want one entry, got %d, %v", len(got), err)
	}
}

func TestKindIsTheTagOfTheBody(t *testing.T) {
	s := newStore(t)
	v := uuid.NewV7()
	if _, ok, err := s.add(entry(&v, protocol.AgentText{Text: "a"}), 0); err != nil || !ok {
		t.Fatalf("add: %v %v", ok, err)
	}
	var kind string
	if err := s.db.QueryRow(`SELECT kind FROM log`).Scan(&kind); err != nil || kind != "text" {
		t.Fatalf("kind %q, %v, want text", kind, err)
	}
}

// The kind is the value of the first member, when its name is kind. A body in
// another form is unreadable, and gives no kind.
func TestKindIsTheFirstMember(t *testing.T) {
	if kind, err := kindOf([]byte(`{"kind":"text","text":"a"}`)); err != nil || kind != "text" {
		t.Fatalf("kind %q (%v), want text", kind, err)
	}
	for _, body := range []string{`{"text":"a","kind":"text"}`, `["kind","text"]`, `{"kind":7}`, `{}`} {
		if kind, err := kindOf([]byte(body)); !errors.Is(err, errUnreadable) {
			t.Errorf("%s: kind %q (%v), want errUnreadable", body, kind, err)
		}
	}
}

// A body of protocol.MaxBodyBytes as JSON is stored, and a body of one byte
// more gives errTooLong.
func TestLongestBodyIsStored(t *testing.T) {
	s := newStore(t)
	empty, err := protocol.Marshal(protocol.AgentText{})
	if err != nil {
		t.Fatal(err)
	}
	longest := protocol.AgentText{Text: strings.Repeat("a", protocol.MaxBodyBytes-len(empty))}
	if b, _ := protocol.Marshal(longest); len(b) != protocol.MaxBodyBytes {
		t.Fatalf("the longest body is %d bytes, want %d", len(b), protocol.MaxBodyBytes)
	}
	if _, ok, err := s.add(entry(nil, longest), 0); err != nil || !ok {
		t.Fatalf("a body of MaxBodyBytes: %v %v, want it stored", ok, err)
	}
	longest.Text += "a"
	if _, ok, err := s.add(entry(nil, longest), 0); ok || !errors.Is(err, errTooLong) {
		t.Fatalf("a body of one byte more: %v %v, want errTooLong", ok, err)
	}
}

func TestCoreEntriesOfOneServoDoNotCollide(t *testing.T) {
	s := newStore(t)
	v := uuid.NewV7()
	for range 2 {
		if _, ok, err := s.add(entry(&v, protocol.ServoLost{}), 0); err != nil || !ok {
			t.Fatalf("add: %v %v", ok, err)
		}
	}
}

func TestAckedCountsRefused(t *testing.T) {
	s := newStore(t)
	v := uuid.NewV7()
	if err := s.markAcked(v, 7); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.servoAcked(v); n != 7 {
		t.Fatalf("acked = %d, want 7", n)
	}
	if l, _ := s.last(); l != 0 {
		t.Fatalf("a refused event stored an entry, last = %d", l)
	}
	if _, _, err := s.add(entry(&v, protocol.AgentText{Text: "a"}), 9); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.servoAcked(v); n != 9 {
		t.Fatalf("acked = %d, want 9", n)
	}
	if err := s.markAcked(v, 8); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.servoAcked(v); n != 9 {
		t.Fatalf("acked = %d, want 9", n)
	}
	// A copy of an old event leaves acked at the highest number.
	if _, ok, _ := s.add(entry(&v, protocol.AgentText{Text: "a"}), 5); !ok {
		t.Fatal("event 5 is new")
	}
	if n, _ := s.servoAcked(v); n != 9 {
		t.Fatalf("acked = %d, want 9", n)
	}
	if n, _ := s.servoAcked(uuid.NewV7()); n != 0 {
		t.Fatalf("unknown servo acked = %d, want 0", n)
	}
}

func TestCommandAndAnswerAreUnique(t *testing.T) {
	s := newStore(t)
	v, c, q := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	d := protocol.Dispatched{Command: c, Servo: v, Harness: "h", Prompt: "p"}
	if _, ok, err := s.add(entry(nil, d), 0); err != nil || !ok {
		t.Fatalf("dispatched: %v %v", ok, err)
	}
	if _, ok, _ := s.add(entry(nil, d), 0); ok {
		t.Fatal("a second dispatched with the same command must drop")
	}
	got, ok, err := s.byCommand(c)
	if err != nil || !ok || got.Seq != 1 {
		t.Fatalf("byCommand: %+v %v %v", got, ok, err)
	}
	if _, ok, _ := s.byCommand(uuid.NewV7()); ok {
		t.Fatal("unknown command found")
	}
	if a, _ := s.answered(q); a {
		t.Fatal("not answered yet")
	}
	if _, ok, _ := s.add(entry(nil, protocol.Answered{Command: uuid.NewV7(), Question: q}), 0); !ok {
		t.Fatal("first answered must store")
	}
	if _, ok, _ := s.add(entry(nil, protocol.Answered{Command: uuid.NewV7(), Question: q}), 0); ok {
		t.Fatal("a second answered for a question must drop")
	}
	if a, _ := s.answered(q); !a {
		t.Fatal("answered must be true")
	}
}

func TestAfterReadsInOrder(t *testing.T) {
	s := newStore(t)
	for i := range 1200 {
		e, ok, err := s.add(entry(nil, protocol.Sent{Command: uuid.NewV7(), Text: string(rune('a' + i%26))}), 0)
		if err != nil || !ok || e.Seq != int64(i+1) {
			t.Fatalf("add %d: %+v %v %v", i, e, ok, err)
		}
	}
	if l, _ := s.last(); l != 1200 {
		t.Fatalf("last = %d", l)
	}
	check := func(after int64, first, n int) {
		t.Helper()
		got, err := s.after(after, 500)
		if err != nil || len(got) != n {
			t.Fatalf("after(%d): %d entries, %v", after, len(got), err)
		}
		for i, e := range got {
			if e.Seq != int64(first+i) {
				t.Fatalf("entry %d has seq %d", i, e.Seq)
			}
			b, ok := e.Body.(protocol.Sent)
			if !ok || b.Text != string(rune('a'+(int(e.Seq)-1)%26)) {
				t.Fatalf("body of %d = %#v", e.Seq, e.Body)
			}
		}
	}
	check(0, 1, 500)
	check(1000, 1001, 200)
}

func TestVersionOneKeepsItsLog(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	text, err := migrationFiles.ReadFile("migrations/0001_log.sql")
	if err != nil {
		t.Fatal(err)
	}
	cmd := uuid.NewV7()
	for _, q := range []string{
		string(text),
		`INSERT INTO core (id) VALUES ('` + uuid.NewV7().String() + `')`,
		`INSERT INTO log (at, kind, body) VALUES (1, 'servoLost', '{"kind":"servoLost"}')`,
		`INSERT INTO log (at, kind, body, command) VALUES (2, ` +
			`'dispatched', '{"kind":"dispatched","command":"` + cmd.String() + `"}', '` + cmd.String() + `')`,
		`PRAGMA user_version = 1`,
	} {
		if _, err = db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	db.Close()

	s, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	names, err := migrationNames()
	if err != nil {
		t.Fatal(err)
	}
	var v int
	if err = s.db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil || v != len(names) {
		t.Fatalf("user_version = %d, %v; want %d", v, err, len(names))
	}
	got, err := s.after(0, 10)
	if err != nil || len(got) != 2 || got[0].Seq != 1 || got[1].Seq != 2 {
		t.Fatalf("after = %+v, %v", got, err)
	}
	if e, found, cerr := s.byCommand(cmd); cerr != nil || !found || e.Seq != 2 {
		t.Fatalf("byCommand = %+v, %v, %v", e, found, cerr)
	}
	ws, err := s.workspaces()
	if err != nil || ws == nil || len(ws) != 0 {
		t.Fatalf("workspaces = %#v, %v; want empty non-nil", ws, err)
	}
}

func TestForeignKeysHold(t *testing.T) {
	s := newStore(t)
	if err := s.insertProject(uuid.NewV7(), uuid.NewV7(), "p"); err == nil {
		t.Fatal("a project of a missing workspace must fail")
	}
}

func TestWorkspacesInOrder(t *testing.T) {
	s := newStore(t)
	// The ids increase, and each kind is added out of their order, so the list
	// follows the adds and not the ids.
	w1, w2 := uuid.NewV7(), uuid.NewV7()
	p1, p2 := uuid.NewV7(), uuid.NewV7()
	g0, g1, g2, g3 := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	for _, err := range []error{
		s.insertWorkspace(w2, "W2", nil, nil),
		s.insertWorkspace(w1, "W1", nil, nil),
		s.insertProject(p2, w1, "P2"),
		s.insertProject(p1, w1, "P1"),
		s.insertGrant(protocol.Grant{ID: g1, Connector: "github", Resource: "a/b", Hint: "h1"}, &w1, nil),
		s.insertGrant(protocol.Grant{ID: g2, Connector: "github", Resource: "c", Hint: "h2"}, nil, &p2),
		s.insertGrant(protocol.Grant{ID: g3, Connector: "github", Resource: "gone", Hint: "h3"}, &w1, nil),
		s.insertGrant(protocol.Grant{ID: g0, Connector: "github", Resource: "e", Hint: "h0"}, &w1, nil),
		s.removeGrant(g3),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.workspaces()
	if err != nil {
		t.Fatal(err)
	}
	same(t, got, []protocol.Workspace{
		{ID: w2, Name: "W2", Grants: []protocol.Grant{}, Projects: []protocol.Project{}},
		{ID: w1, Name: "W1",
			Grants: []protocol.Grant{
				{ID: g1, Connector: "github", Resource: "a/b", Hint: "h1"},
				{ID: g0, Connector: "github", Resource: "e", Hint: "h0"},
			},
			Projects: []protocol.Project{
				{ID: p2, Name: "P2", Grants: []protocol.Grant{{ID: g2, Connector: "github", Resource: "c", Hint: "h2"}}},
				{ID: p1, Name: "P1", Grants: []protocol.Grant{}},
			}},
	})
}

func TestLiveGrantIsUnique(t *testing.T) {
	s := newStore(t)
	w := uuid.NewV7()
	if err := s.insertWorkspace(w, "W", nil, nil); err != nil {
		t.Fatal(err)
	}
	first := uuid.NewV7()
	if err := s.insertGrant(protocol.Grant{ID: first, Connector: "github", Resource: "a", Hint: ""}, &w, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.insertGrant(protocol.Grant{ID: uuid.NewV7(), Connector: "github", Resource: "a", Hint: ""}, &w, nil); err == nil {
		t.Fatal("a second live grant must fail")
	}
	if err := s.removeGrant(first); err != nil {
		t.Fatal(err)
	}
	if err := s.insertGrant(protocol.Grant{ID: uuid.NewV7(), Connector: "github", Resource: "a", Hint: ""}, &w, nil); err != nil {
		t.Fatal(err)
	}
}

func TestVersionTwoKeepsItsWorkspaces(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	qs := make([]string, 0, 5)
	for _, f := range []string{"0001_log.sql", "0002_workspaces.sql"} {
		text, rerr := migrationFiles.ReadFile("migrations/" + f)
		if rerr != nil {
			t.Fatal(rerr)
		}
		qs = append(qs, string(text))
	}
	id := uuid.NewV7()
	qs = append(qs,
		`INSERT INTO core (id) VALUES ('`+uuid.NewV7().String()+`')`,
		`INSERT INTO workspaces (id, name) VALUES ('`+id.String()+`', 'old')`,
		`PRAGMA user_version = 2`)
	for _, q := range qs {
		if _, err = db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	db.Close()

	s, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ws, err := s.workspaces()
	if err != nil || len(ws) != 1 || ws[0].ID != id || ws[0].Name != "old" || ws[0].Color != nil || ws[0].Glyph != nil {
		t.Fatalf("workspaces %+v, %v", ws, err)
	}
}
