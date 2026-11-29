package core

import (
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
	_ "modernc.org/sqlite"
)

func newStore(t *testing.T) *store {
	t.Helper()
	s, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.close() })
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
	if err := checkNumbers(names); err != nil {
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
	if _, err := db.Exec("PRAGMA user_version = 99"); err != nil {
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
	if err := a.close(); err != nil {
		t.Fatal(err)
	}
	b, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.close()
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
