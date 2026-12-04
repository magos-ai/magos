package servo

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// connected runs a Servo of cfg on a new fake core, and gives the connection
// after its welcome with stored 0: the first event is event 1.
func connected(t *testing.T, cfg Config) (*servo, *fakeCore, *peer) {
	t.Helper()
	f := listen(t)
	cfg.Core = f.sock
	s, _ := startServo(t, cfg)
	p, _ := f.accept()
	p.welcome(s, 0)
	return s, f, p
}

// start sends the start of a new session of the harness script, with steps
// as its prompt.
func (p *peer) start(steps ...Step) protocol.Start {
	p.t.Helper()
	prompt, err := protocol.Marshal(steps)
	if err != nil {
		p.t.Fatal(err)
	}
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "script", Prompt: string(prompt)}
	p.send(m)
	return m
}

// bodies reads the events from seq on, one for each body of want, and checks
// that each is an event of session sid with its body.
func (p *peer) bodies(seq int64, sid uuid.UUID, want ...protocol.EventBody) {
	p.t.Helper()
	for i, w := range want {
		ev := p.event(seq + int64(i))
		if ev.Session != sid {
			p.t.Fatalf("event %d is of session %v, want %v", ev.Seq, ev.Session, sid)
		}
		same(p.t, ev.Body, w)
	}
}

// body reads event seq, which must be an event of session sid with a body of
// the type T.
func body[T protocol.EventBody](p *peer, seq int64, sid uuid.UUID) T {
	p.t.Helper()
	ev := p.event(seq)
	b, ok := ev.Body.(T)
	if !ok || ev.Session != sid {
		p.t.Fatalf("event %d is %#v of session %v, want a %T of session %v", seq, ev.Body, ev.Session, b, sid)
	}
	return b
}

// quiet checks that no message comes for d. It is a fixed wait, not a wait
// for a message: it checks that nothing comes.
func (p *peer) quiet(d time.Duration) {
	p.t.Helper()
	if err := p.conn.SetReadDeadline(time.Now().Add(d)); err != nil {
		p.t.Fatal(err)
	}
	if m, err := p.r.Read(); !errors.Is(err, os.ErrDeadlineExceeded) {
		p.t.Fatalf("got %#v (%v), want no message for %v", m, err, d)
	}
}

// fetched reads the parts of the fetch id up to its last one, and gives their
// data. Each part must hold at most 1 MiB and no error.
func (p *peer) fetched(id uuid.UUID) []byte {
	p.t.Helper()
	var data []byte
	for {
		m := p.next()
		part, ok := m.(protocol.Part)
		if !ok {
			p.t.Fatalf("got %#v, want a part of fetch %v", m, id)
		}
		if part.ID != id || part.Error != nil || len(part.Data) > 1<<20 {
			p.t.Fatalf("got a part of fetch %v with %d bytes and the error %v, want fetch %v, at most 1 MiB and no error",
				part.ID, len(part.Data), part.Error, id)
		}
		data = append(data, part.Data...)
		if part.Last {
			return data
		}
	}
}

// same fails the test when got and want differ as JSON. It is a copy of the
// helper of internal/core.
func same(t *testing.T, got, want any) {
	t.Helper()
	g, err := protocol.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	w, err := protocol.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(g, w) {
		t.Fatalf("got %s, want %s", g, w)
	}
}

// logOf is the harness log of steps: one line of JSON for each step.
func logOf(t *testing.T, steps ...Step) string {
	t.Helper()
	var b strings.Builder
	for _, st := range steps {
		line, err := protocol.Marshal(st)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	return b.String()
}

// sum is the SHA-256 of data, as a FileRef gives it.
func sum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

var scriptStarted = protocol.Started{Harness: "script", Model: "script"}

// Each step gives its events in order. An end with no outcome is done.
func TestScriptRunsItsSteps(t *testing.T) {
	s, _, p := connected(t, Config{Script: true})
	steps := []Step{
		{Step: "text", Text: "Hello."},
		{Step: "tool", Name: "Bash", Arg: "ls", Output: "a.txt"},
		{Step: "link", URL: "https://example.com/notes", Title: "Notes"},
		{Step: "end", Text: "Done."},
	}
	m := p.start(steps...)
	p.bodies(1, m.Session,
		protocol.Taken{Command: m.ID},
		scriptStarted,
		protocol.AgentText{Text: "Hello."},
		protocol.ToolCall{CallID: "call-2", Name: "Bash", Arg: "ls", Input: "{}"},
		protocol.ToolResult{CallID: "call-2", Output: "a.txt"},
	)
	link := body[protocol.LinkRef](p, 6, m.Session)
	if link.ID == uuid.Nil() {
		t.Fatal("the link has no id")
	}
	same(t, link, protocol.LinkRef{ID: link.ID, URL: "https://example.com/notes", Title: "Notes"})
	p.bodies(7, m.Session, protocol.Ended{Outcome: protocol.EndingDone, Text: "Done."})
	b, err := os.ReadFile(filepath.Join(s.cfg.Dir, "logs", m.Session.String()+".txt"))
	if want := logOf(t, steps...); err != nil || string(b) != want {
		t.Fatalf("the harness log is %q (%v), want %q", b, err, want)
	}
}

func TestForwardIsTakenOnce(t *testing.T) {
	logs := captureLog(t)
	_, _, p := connected(t, Config{Script: true})
	m := p.start(Step{Step: "turn"}, Step{Step: "end", Outcome: protocol.EndingDone})
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, scriptStarted, protocol.TurnEnded{})
	p.send(m)
	send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Go on."}
	p.send(send)
	p.send(send)
	p.bodies(4, m.Session, protocol.Taken{Command: send.ID}, protocol.Ended{Outcome: protocol.EndingDone})
	// The Servo reads in order: the taken of this stop is the next event, so
	// the second start and the second send gave none.
	stop := protocol.Stop{ID: uuid.NewV7(), Session: m.Session}
	p.send(stop)
	p.bodies(6, m.Session, protocol.Taken{Command: stop.ID})
	if n := logs.count("[INFO] got start " + m.ID.String() + "\n"); n != 2 {
		t.Errorf("%d got start lines, want 2", n)
	}
}

// A forward for a session that this Servo does not hold is skipped, with a
// line in the log and no taken.
func TestForwardOfASessionNotHeld(t *testing.T) {
	logs := captureLog(t)
	_, _, p := connected(t, Config{Script: true})
	send := protocol.Send{ID: uuid.NewV7(), Session: uuid.NewV7(), Text: "Hello."}
	p.send(send)
	// The Servo reads in order: the taken of this start is event 1, so the
	// send gave no taken.
	m := p.start(Step{Step: "end"})
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID})
	line := fmt.Sprintf("[WARN] skipped: send %v: this Servo holds no session %v\n", send.ID, send.Session)
	if n := logs.count(line); n != 1 {
		t.Errorf("%d lines %q in the log, want 1", n, line)
	}
}

func TestQuestionWaitsForItsReply(t *testing.T) {
	logs := captureLog(t)
	_, _, p := connected(t, Config{Script: true})
	choice := protocol.Choice{
		Options:  []protocol.Option{{Label: "a", Description: "The first.", Recommended: true}, {Label: "b"}},
		FreeText: true,
	}
	m := p.start(
		Step{Step: "question", Header: "Pick", Text: "Which one?", Choice: &choice},
		Step{Step: "end", Outcome: protocol.EndingDone},
	)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, scriptStarted)
	q := body[protocol.Question](p, 3, m.Session)
	if q.ID == uuid.Nil() {
		t.Fatal("the question has no id")
	}
	same(t, q, protocol.Question{ID: q.ID, Header: "Pick", Text: "Which one?", Form: choice, CallID: new("call-1")})
	p.quiet(200 * time.Millisecond)
	// A send, and a reply to another question, are taken and change nothing:
	// the session still waits when the reply comes.
	send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Hello."}
	other := protocol.Reply{ID: uuid.NewV7(), Session: m.Session, Question: uuid.NewV7(), Options: []int64{0}}
	p.send(send)
	p.send(other)
	p.bodies(4, m.Session, protocol.Taken{Command: send.ID}, protocol.Taken{Command: other.ID})
	reply := protocol.Reply{ID: uuid.NewV7(), Session: m.Session, Question: q.ID, Options: []int64{0}, Text: new("c")}
	p.send(reply)
	p.bodies(6, m.Session, protocol.Taken{Command: reply.ID}, protocol.Ended{Outcome: protocol.EndingDone})
	// The Servo reads in order: it logged the first two before it took the
	// reply.
	for _, line := range []string{"send " + send.ID.String(), "reply " + other.ID.String()} {
		if n := logs.count("[INFO] " + line + " changes nothing"); n != 1 {
			t.Errorf("%d lines %q in the log, want 1", n, line+" changes nothing")
		}
	}
}

func TestTurnWaitsForAMessage(t *testing.T) {
	logs := captureLog(t)
	_, _, p := connected(t, Config{Script: true})
	m := p.start(Step{Step: "turn"}, Step{Step: "text", Text: "after"}, Step{Step: "end", Outcome: protocol.EndingDone})
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, scriptStarted, protocol.TurnEnded{})
	// A reply is taken and changes nothing: a turn waits for a send.
	reply := protocol.Reply{ID: uuid.NewV7(), Session: m.Session, Question: uuid.NewV7(), Options: []int64{0}}
	p.send(reply)
	send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Go on."}
	p.send(send)
	p.bodies(4, m.Session,
		protocol.Taken{Command: reply.ID},
		protocol.Taken{Command: send.ID},
		protocol.AgentText{Text: "after"},
		protocol.Ended{Outcome: protocol.EndingDone},
	)
	if n := logs.count("[INFO] reply " + reply.ID.String() + " changes nothing"); n != 1 {
		t.Errorf("%d lines in the log for the reply that changes nothing, want 1", n)
	}
}

func TestStopCancels(t *testing.T) {
	_, _, p := connected(t, Config{Script: true})
	m := p.start(Step{Step: "turn"})
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, scriptStarted, protocol.TurnEnded{})
	stop := protocol.Stop{ID: uuid.NewV7(), Session: m.Session}
	p.send(stop)
	p.bodies(4, m.Session,
		protocol.Taken{Command: stop.ID},
		protocol.Ended{Outcome: protocol.EndingCancelled, Text: "stopped"},
	)

	// A stop also ends a session that runs its steps after its turn. The test
	// sends the stop when the first text event comes, and passes only if the
	// stop comes before the last step ends. So the steps are many: 150000
	// text steps took 0.79 s or more on a Mac.
	steps := append(make([]Step, 0, 150001), Step{Step: "turn"})
	for range 150000 {
		steps = append(steps, Step{Step: "text", Text: "a"})
	}
	m = p.start(steps...)
	p.bodies(6, m.Session, protocol.Taken{Command: m.ID}, scriptStarted, protocol.TurnEnded{})
	send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Go on."}
	p.send(send)
	p.bodies(9, m.Session, protocol.Taken{Command: send.ID}, protocol.AgentText{Text: "a"})
	p.send(protocol.Stop{ID: uuid.NewV7(), Session: m.Session})
	var end protocol.EventBody
	for seq := int64(11); end == nil; seq++ {
		if e, ok := p.event(seq).Body.(protocol.Ended); ok {
			end = e
		}
	}
	same(t, end, protocol.Ended{Outcome: protocol.EndingCancelled, Text: "stopped"})
}

// A stop during the write of a file ends the write: the session ends as
// cancelled, and the file does not stay, as no event names it.
func TestStopDuringAFile(t *testing.T) {
	s, _, p := connected(t, Config{Script: true})
	m := p.start(Step{Step: "file", Size: 67108864})
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, scriptStarted)
	stop := protocol.Stop{ID: uuid.NewV7(), Session: m.Session}
	p.send(stop)
	p.bodies(3, m.Session, protocol.Taken{Command: stop.ID}, protocol.Ended{Outcome: protocol.EndingCancelled, Text: "stopped"})
	if files, err := os.ReadDir(filepath.Join(s.cfg.Dir, "files")); err != nil || len(files) != 0 {
		t.Fatalf("the folder files holds %v (%v), want no file", files, err)
	}
}

func TestNoScriptHarness(t *testing.T) {
	_, _, p := connected(t, Config{})
	m := p.start(Step{Step: "end", Outcome: protocol.EndingDone})
	p.bodies(1, m.Session,
		protocol.Taken{Command: m.ID},
		protocol.Ended{Outcome: protocol.EndingFailed, Text: `this Servo has no harness "script"`},
	)
}

// The whole prompt is checked before its first step: a prompt that is not a
// JSON array of steps, or that has a step of a kind that the Servo does not
// know, a size below 0 or an unknown outcome, ends its session with no step.
func TestPromptIsNoScript(t *testing.T) {
	_, _, p := connected(t, Config{Script: true})
	for i, tc := range []struct{ prompt, text string }{
		{`{"step":"text"}`, "the prompt is not a script: "},
		{`[{"step":"text","text":"a"},{"step":"dance"}]`, `the prompt is not a script: step 2 has the unknown kind "dance"`},
		{`[{"step":"file","size":-1}]`, "the prompt is not a script: step 1 has the size -1, below 0"},
		{`[{"step":"end","outcome":"later"}]`, `the prompt is not a script: step 1 has the unknown outcome "later"`},
	} {
		m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "script", Prompt: tc.prompt}
		p.send(m)
		seq := int64(2*i + 1)
		p.bodies(seq, m.Session, protocol.Taken{Command: m.ID})
		if e := body[protocol.Ended](p, seq+1, m.Session); e.Outcome != protocol.EndingFailed || !strings.HasPrefix(e.Text, tc.text) {
			t.Fatalf("prompt %s: got %+v, want failed with %q", tc.prompt, e, tc.text)
		}
	}
}

func TestFileIsCopiedAndFetched(t *testing.T) {
	s, _, p := connected(t, Config{Script: true})
	const size = 3145728
	m := p.start(
		Step{Step: "file", Size: size},
		Step{Step: "question", Header: "Look", Text: "Is the file right?", Attach: true},
		Step{Step: "file"},
		Step{Step: "end", Outcome: protocol.EndingDone},
	)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, scriptStarted)
	ref := body[protocol.FileRef](p, 3, m.Session)
	data, err := os.ReadFile(filepath.Join(s.cfg.Dir, "files", ref.ID.String()))
	if err != nil {
		t.Fatal(err)
	}
	same(t, ref, protocol.FileRef{ID: ref.ID, Name: "file-1.bin", MediaType: "application/octet-stream", Size: size, SHA256: sum(data)})
	if len(data) != size {
		t.Fatalf("the file holds %d bytes, want %d", len(data), size)
	}
	for i, b := range data {
		if b != byte(i%251) {
			t.Fatalf("byte %d of the file is %d, want %d", i, b, i%251)
		}
	}
	q := body[protocol.Question](p, 4, m.Session)
	same(t, q, protocol.Question{
		ID: q.ID, Header: "Look", Text: "Is the file right?", Form: protocol.FreeText{},
		Attachments: []protocol.Attachment{ref}, CallID: new("call-2"),
	})

	fetch := protocol.Fetch{ID: uuid.NewV7(), File: &ref.ID}
	p.send(fetch)
	if got := p.fetched(fetch.ID); sum(got) != ref.SHA256 {
		t.Fatalf("the parts hold %d bytes with the SHA-256 %s, want %s", len(got), sum(got), ref.SHA256)
	}
	none := protocol.Fetch{ID: uuid.NewV7(), File: new(uuid.NewV7())}
	p.send(none)
	same(t, p.next(), protocol.Part{ID: none.ID, Last: true, Error: new("no such file")})

	reply := protocol.Reply{ID: uuid.NewV7(), Session: m.Session, Question: q.ID, Text: new("Yes.")}
	p.send(reply)
	p.bodies(5, m.Session, protocol.Taken{Command: reply.ID})
	empty := body[protocol.FileRef](p, 6, m.Session)
	same(t, empty, protocol.FileRef{ID: empty.ID, Name: "file-3.bin", MediaType: "application/octet-stream", SHA256: sum(nil)})
	p.bodies(7, m.Session, protocol.Ended{Outcome: protocol.EndingDone})
	fetch = protocol.Fetch{ID: uuid.NewV7(), File: &empty.ID}
	p.send(fetch)
	same(t, p.next(), protocol.Part{ID: fetch.ID, Last: true})
}

func TestFetchHarnessLog(t *testing.T) {
	_, _, p := connected(t, Config{Script: true})
	steps := []Step{{Step: "text", Text: "Hello."}, {Step: "turn"}}
	m := p.start(steps...)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, scriptStarted, protocol.AgentText{Text: "Hello."}, protocol.TurnEnded{})
	fetch := protocol.Fetch{ID: uuid.NewV7(), Session: &m.Session}
	p.send(fetch)
	if got, want := string(p.fetched(fetch.ID)), logOf(t, steps...); got != want {
		t.Fatalf("the fetch gives %q, want the harness log %q", got, want)
	}
}

func TestHelloListsLiveSessions(t *testing.T) {
	s, f, p := connected(t, Config{Script: true})
	m := p.start(Step{Step: "turn"}, Step{Step: "end", Outcome: protocol.EndingDone})
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, scriptStarted, protocol.TurnEnded{})
	p.conn.Close()
	second, h := f.accept()
	if !slices.Equal(h.Live, []uuid.UUID{m.Session}) {
		t.Fatalf("the hello has live %v while the session waits, want %v", h.Live, m.Session)
	}
	second.welcome(s, 3)
	send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Go on."}
	second.send(send)
	second.bodies(4, m.Session, protocol.Taken{Command: send.ID}, protocol.Ended{Outcome: protocol.EndingDone})
	second.conn.Close()
	if _, h := f.accept(); len(h.Live) != 0 {
		t.Fatalf("the hello has live %v after the end, want none", h.Live)
	}
}

// fits fails the test when b is longer than protocol.MaxBodyBytes as JSON.
func fits(t *testing.T, b protocol.EventBody) {
	t.Helper()
	raw, err := protocol.Marshal(b)
	if err != nil || len(raw) > protocol.MaxBodyBytes {
		t.Fatalf("the body is %d bytes (%v), want at most %d", len(raw), err, protocol.MaxBodyBytes)
	}
}

// cutFrom checks that text is a cut of from: a start of from that ends at a
// UTF-8 border, and the mark with the count of the bytes that the cut left
// out.
func cutFrom(t *testing.T, text, from string) {
	t.Helper()
	const mark = "\n[magos: cut "
	i := strings.LastIndex(text, mark)
	if i < 0 {
		t.Fatalf("the text of %d bytes has no mark", len(text))
	}
	digits, ok := strings.CutSuffix(text[i+len(mark):], " bytes]")
	n, err := strconv.Atoi(digits)
	kept := text[:i]
	if !ok || err != nil || !strings.HasPrefix(from, kept) || !utf8.ValidString(kept) || n != len(from)-len(kept) {
		t.Fatalf("the cut keeps %d bytes and has the mark %q, want a start of the %d bytes at a UTF-8 border and the count of the rest",
			len(kept), text[i:], len(from))
	}
}

func TestFitCutsTheLongestText(t *testing.T) {
	long := strings.Repeat("a", 17<<20)
	// fit gives true only with no error.
	b, ok, _ := fit(protocol.ToolResult{CallID: "call-1", Output: long})
	if r, isResult := b.(protocol.ToolResult); !ok || !isResult || r.CallID != "call-1" {
		t.Fatalf("fit gave %T with call %q and %v, want the result of call-1 and true", b, r.CallID, ok)
	}
	fits(t, b)
	cutFrom(t, b.(protocol.ToolResult).Output, long)

	// The text of an agent text is cut, and so is the text of an end, whose
	// outcome stays.
	b, ok, _ = fit(protocol.AgentText{Text: long})
	if _, isText := b.(protocol.AgentText); !ok || !isText {
		t.Fatalf("fit gave %T and %v, want an agent text and true", b, ok)
	}
	fits(t, b)
	cutFrom(t, b.(protocol.AgentText).Text, long)
	b, ok, _ = fit(protocol.Ended{Outcome: protocol.EndingFailed, Text: long})
	if e, isEnd := b.(protocol.Ended); !ok || !isEnd || e.Outcome != protocol.EndingFailed {
		t.Fatalf("fit gave %T with the outcome %q and %v, want a failed end and true", b, e.Outcome, ok)
	}
	fits(t, b)
	cutFrom(t, b.(protocol.Ended).Text, long)

	// The text of a question is cut at a UTF-8 border, and its id, its options
	// and its call stay.
	q := protocol.Question{
		ID: uuid.NewV7(), Header: "Pick", Text: strings.Repeat("€", 6<<20),
		Form:   protocol.Choice{Options: []protocol.Option{{Label: "a"}, {Label: "b"}}},
		CallID: new("call-2"),
	}
	b, ok, _ = fit(q)
	got, isQuestion := b.(protocol.Question)
	if !ok || !isQuestion {
		t.Fatalf("fit gave %T and %v, want a question and true", b, ok)
	}
	fits(t, b)
	cutFrom(t, got.Text, q.Text)
	got.Text, q.Text = "", ""
	same(t, got, q)

	// The longest text is cut first, and then the next one, until the body
	// fits: input is cut whole, and arg in part. A name is not cut.
	call := protocol.ToolCall{
		CallID: "call-3", Name: strings.Repeat("n", 31<<19),
		Arg: strings.Repeat("a", 600_000), Input: strings.Repeat("i", 700_000),
	}
	b, ok, _ = fit(call)
	gotCall, isCall := b.(protocol.ToolCall)
	if !ok || !isCall || gotCall.CallID != call.CallID || gotCall.Name != call.Name {
		t.Fatalf("fit gave %T and %v, want the call with its id and its name, and true", b, ok)
	}
	fits(t, b)
	if in, want := gotCall.Input, "\n[magos: cut 700000 bytes]"; in != want {
		t.Fatalf("the input of %d bytes ends with %q, want %q", len(in), in[max(len(in)-40, 0):], want)
	}
	cutFrom(t, gotCall.Arg, call.Arg)

	// Options are not cut, so a question whose options are 17 MiB does not
	// fit.
	huge := protocol.Question{ID: uuid.NewV7(), Form: protocol.Choice{Options: []protocol.Option{{Label: long}}}}
	if _, ok, err := fit(huge); ok || err != nil {
		t.Fatalf("fit gave %v and %v for a question whose options are 17 MiB, want false and no error", ok, err)
	}
}

// An event that does not fit, also after its cuts, is logged with no body, and
// an Ended{failed} takes its place: emit reports false, so its session stops.
func TestEventThatDoesNotFitEndsItsSession(t *testing.T) {
	logs := captureLog(t)
	s, _, p := connected(t, Config{})
	sid := uuid.NewV7()
	q := protocol.Question{ID: uuid.NewV7(), Form: protocol.Choice{Options: []protocol.Option{{Label: strings.Repeat("a", 17<<20)}}}}
	raw, err := protocol.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	if s.emit(sid, q) {
		t.Fatal("emit gave true for an event that does not fit")
	}
	text := fmt.Sprintf("an event of %d bytes does not fit in a message", len(raw))
	p.bodies(1, sid, protocol.Ended{Outcome: protocol.EndingFailed, Text: text})
	line := fmt.Sprintf("[WARN] dropped: session %v: the Question of %d bytes does not fit in a message\n", sid, len(raw))
	if n := logs.count(line); n != 1 {
		t.Errorf("%d lines %q in the log, want 1", n, line)
	}
}

// An event that does not encode, as a text that is not UTF-8, ends its
// session: an Ended{failed} with the error takes its place, and the log line
// gives the same text.
func TestEventThatDoesNotEncodeEndsItsSession(t *testing.T) {
	logs := captureLog(t)
	s, _, p := connected(t, Config{})
	sid := uuid.NewV7()
	text := protocol.AgentText{Text: "\xff"}
	_, err := protocol.Marshal(text)
	if err == nil {
		t.Fatal("the text \\xff encodes, want an error")
	}
	why := "an event cannot be encoded: " + err.Error()
	if s.emit(sid, text) {
		t.Fatal("emit gave true for an event that does not encode")
	}
	p.bodies(1, sid, protocol.Ended{Outcome: protocol.EndingFailed, Text: why})
	line := fmt.Sprintf("[WARN] dropped: session %v: %s\n", sid, why)
	if n := logs.count(line); n != 1 {
		t.Errorf("%d lines %q in the log, want 1", n, line)
	}
}
