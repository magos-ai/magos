package protocol

import (
	"bytes"
	"errors"
	"io"
	"math"
	"strings"
	"sync"
	"testing"
	"uuid"
)

// sendOfSize gives a Send whose line, without its \n, is n bytes long.
func sendOfSize(t *testing.T, n int) Send {
	t.Helper()
	m := Send{ID: uuid.New(), Session: uuid.New()}
	empty, err := Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	m.Text = strings.Repeat("a", n-len(empty))
	return m
}

func TestReadsALineAtTheLimit(t *testing.T) {
	m := sendOfSize(t, MaxMessageBytes)
	var buf bytes.Buffer
	if err := NewWriter(&buf).Write(m); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != MaxMessageBytes+1 {
		t.Fatalf("line is %d bytes, want %d", buf.Len(), MaxMessageBytes+1)
	}
	got, err := NewReader(&buf).Read()
	if err != nil {
		t.Fatal(err)
	}
	if got != m {
		t.Fatal("the message read differs from the message written")
	}
}

func TestRefusesALinePastTheLimit(t *testing.T) {
	m := sendOfSize(t, MaxMessageBytes+1)
	line, err := Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	_, err = NewReader(bytes.NewReader(append(line, '\n'))).Read()
	if !errors.Is(err, ErrTooLong) {
		t.Fatalf("got %v, want ErrTooLong", err)
	}
	// A long line with no \n before EOF is refused too.
	_, err = NewReader(bytes.NewReader(line)).Read()
	if !errors.Is(err, ErrTooLong) {
		t.Fatalf("no \\n: got %v, want ErrTooLong", err)
	}
}

func TestWriterRefusesALinePastTheLimit(t *testing.T) {
	var buf bytes.Buffer
	err := NewWriter(&buf).Write(sendOfSize(t, MaxMessageBytes+1))
	if !errors.Is(err, ErrTooLong) {
		t.Fatalf("got %v, want ErrTooLong", err)
	}
	if buf.Len() != 0 {
		t.Fatalf("the writer wrote %d bytes", buf.Len())
	}
}

func TestReadsUnknownAndMalformed(t *testing.T) {
	r := NewReader(strings.NewReader("{\"t\":\"later\"}\n{\"t\":\n{\"t\":\"later\"}"))
	m, err := r.Read()
	if err != nil || m != (UnknownMessage{Tag: "later"}) {
		t.Fatalf("got %v, %v", m, err)
	}
	if _, err = r.Read(); err == nil || errors.Is(err, ErrTooLong) || errors.Is(err, io.EOF) {
		t.Fatalf("got %v, want a decode error", err)
	}
	// The last line has no \n, and it is still a line.
	m, err = r.Read()
	if err != nil || m != (UnknownMessage{Tag: "later"}) {
		t.Fatalf("got %v, %v", m, err)
	}
	// io.EOF comes as it is, not wrapped, as io.Reader gives it.
	if _, err = r.Read(); !errors.Is(err, io.EOF) || errors.Unwrap(err) != nil {
		t.Fatalf("got %v, want io.EOF", err)
	}
}

func TestConcurrentWritesStayWhole(t *testing.T) {
	var buf bytes.Buffer
	w := NewWriter(&buf)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 100 {
				if err := w.Write(Send{ID: uuid.New(), Session: uuid.New(), Text: "hello"}); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	r := NewReader(&buf)
	for i := range 800 {
		if _, err := r.Read(); err != nil {
			t.Fatalf("message %d: %v", i, err)
		}
	}
	if _, err := r.Read(); !errors.Is(err, io.EOF) {
		t.Fatalf("got %v, want io.EOF", err)
	}
}

func TestEntryOfTheLargestBodyFits(t *testing.T) {
	servo, session := uuid.New(), uuid.New()
	body := AgentText{}
	empty, err := Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	body.Text = strings.Repeat("a", MaxBodyBytes-len(empty))
	if line, err := Marshal(body); err != nil || len(line) != MaxBodyBytes {
		t.Fatalf("body is %d bytes, want %d, err %v", len(line), MaxBodyBytes, err)
	}
	m := LogEntry{Seq: math.MaxInt64, At: math.MaxInt64, Servo: &servo, Session: &session, Body: body}
	if err := NewWriter(io.Discard).Write(m); err != nil {
		t.Fatal(err)
	}
}
