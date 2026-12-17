package servo

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// connected runs a Servo of cfg on a new fake core, changed by sets as
// startServo does, and gives the connection after its welcome with stored 0:
// the first event is event 1.
func connected(t *testing.T, cfg Config, sets ...func(*servo)) (*servo, *fakeCore, *peer) {
	t.Helper()
	f := listen(t)
	cfg.Core = f.sock
	s, _ := startServo(t, cfg, sets...)
	p, _ := f.accept()
	p.welcome(s, 0)
	return s, f, p
}

// start sends the start of a new session of the harness script, with steps
// as its prompt.
func (p *peer) start(steps ...Step) protocol.Start {
	p.t.Helper()
	prompt, err := protocol.Marshal(steps)
	require.NoError(p.t, err)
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
		require.Equal(p.t, sid, ev.Session, "session of event %d", ev.Seq)
		same(p.t, ev.Body, w)
	}
}

// body reads event seq, which must be an event of session sid with a body of
// the type T.
func body[T protocol.EventBody](p *peer, seq int64, sid uuid.UUID) T {
	p.t.Helper()
	ev := p.event(seq)
	b, ok := ev.Body.(T)
	require.True(p.t, ok, "event %d is %#v, want a %T", seq, ev.Body, b)
	require.Equal(p.t, sid, ev.Session, "session of event %d", seq)
	return b
}

// quiet checks that no message comes for d. It is a fixed wait, not a wait
// for a message: it checks that nothing comes.
func (p *peer) quiet(d time.Duration) {
	p.t.Helper()
	require.NoError(p.t, p.conn.SetReadDeadline(time.Now().Add(d)))
	m, err := p.r.Read()
	require.ErrorIs(p.t, err, os.ErrDeadlineExceeded, "want no message for %v, got %#v", d, m)
}

// fetched reads the parts of the fetch id up to its last one, and gives their
// data. Each part must hold at most 1 MiB and no error.
func (p *peer) fetched(id uuid.UUID) []byte {
	p.t.Helper()
	var data []byte
	for {
		m := p.next()
		part, ok := m.(protocol.Part)
		require.True(p.t, ok, "want a part of fetch %v, got %#v", id, m)
		require.Equal(p.t, id, part.ID, "fetch of the part")
		require.Nil(p.t, part.Error, "error of the part")
		require.LessOrEqual(p.t, len(part.Data), 1<<20, "bytes of the part")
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
	require.NoError(t, err)
	w, err := protocol.Marshal(want)
	require.NoError(t, err)
	require.Equal(t, string(w), string(g))
}

// logOf is the harness log of steps: one line of JSON for each step.
func logOf(t *testing.T, steps ...Step) string {
	t.Helper()
	var b strings.Builder
	for _, st := range steps {
		line, err := protocol.Marshal(st)
		require.NoError(t, err)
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
	require.NotEqual(t, uuid.Nil(), link.ID, "the link has an id")
	same(t, link, protocol.LinkRef{ID: link.ID, URL: "https://example.com/notes", Title: "Notes"})
	p.bodies(7, m.Session, protocol.Ended{Outcome: protocol.EndingDone, Text: "Done."})
	b, err := os.ReadFile(filepath.Join(s.cfg.Dir, "logs", m.Session.String()+".txt"))
	require.NoError(t, err)
	require.Equal(t, logOf(t, steps...), string(b), "the harness log")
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
	assert.Equal(t, 2, logs.count("[INFO] got start "+m.ID.String()+"\n"), "got start lines")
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
	assert.Equal(t, 1, logs.count(line), "lines %q in the log", line)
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
	require.NotEqual(t, uuid.Nil(), q.ID, "the question has an id")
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
		assert.Equal(t, 1, logs.count("[INFO] "+line+" changes nothing"), "lines %q in the log", line+" changes nothing")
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
	assert.Equal(t, 1, logs.count("[INFO] reply "+reply.ID.String()+" changes nothing"), "lines in the log for the reply that changes nothing")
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
	files, err := os.ReadDir(filepath.Join(s.cfg.Dir, "files"))
	require.NoError(t, err)
	require.Empty(t, files, "the folder files holds no file")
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
		e := body[protocol.Ended](p, seq+1, m.Session)
		require.Equal(t, protocol.EndingFailed, e.Outcome, "outcome for prompt %s", tc.prompt)
		require.True(t, strings.HasPrefix(e.Text, tc.text), "prompt %s: text %q, want the prefix %q", tc.prompt, e.Text, tc.text)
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
	require.NoError(t, err)
	same(t, ref, protocol.FileRef{ID: ref.ID, Name: "file-1.bin", MediaType: "application/octet-stream", Size: size, SHA256: sum(data)})
	require.Len(t, data, size, "bytes of the file")
	// One assertion for each of 3 MiB of bytes is slow: the loop asserts at
	// the first wrong byte only.
	for i, b := range data {
		if b != byte(i%251) {
			require.Failf(t, "a wrong byte in the file", "byte %d is %d, want %d", i, b, i%251)
		}
	}
	q := body[protocol.Question](p, 4, m.Session)
	same(t, q, protocol.Question{
		ID: q.ID, Header: "Look", Text: "Is the file right?", Form: protocol.FreeText{},
		Attachments: []protocol.Attachment{ref}, CallID: new("call-2"),
	})

	fetch := protocol.Fetch{ID: uuid.NewV7(), File: &ref.ID}
	p.send(fetch)
	got := p.fetched(fetch.ID)
	require.Equal(t, ref.SHA256, sum(got), "SHA-256 of the parts")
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
	require.Equal(t, logOf(t, steps...), string(p.fetched(fetch.ID)), "the fetch gives the harness log")
}

func TestHelloListsLiveSessions(t *testing.T) {
	s, f, p := connected(t, Config{Script: true})
	m := p.start(Step{Step: "turn"}, Step{Step: "end", Outcome: protocol.EndingDone})
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, scriptStarted, protocol.TurnEnded{})
	p.conn.Close()
	second, h := f.accept()
	require.Equal(t, []uuid.UUID{m.Session}, h.Live, "live sessions in the hello while the session waits")
	second.welcome(s, 3)
	send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "Go on."}
	second.send(send)
	second.bodies(4, m.Session, protocol.Taken{Command: send.ID}, protocol.Ended{Outcome: protocol.EndingDone})
	second.conn.Close()
	_, h = f.accept()
	require.Empty(t, h.Live, "live sessions in the hello after the end")
}

// fits fails the test when b is longer than protocol.MaxBodyBytes as JSON.
func fits(t *testing.T, b protocol.EventBody) {
	t.Helper()
	raw, err := protocol.Marshal(b)
	require.NoError(t, err)
	require.LessOrEqual(t, len(raw), protocol.MaxBodyBytes, "bytes of the body")
}

// cutFrom checks that text is a cut of from: a start of from that ends at a
// UTF-8 border, and the mark with the count of the bytes that the cut left
// out.
func cutFrom(t *testing.T, text, from string) {
	t.Helper()
	const mark = "\n[magos: cut "
	i := strings.LastIndex(text, mark)
	require.GreaterOrEqual(t, i, 0, "the text of %d bytes has a mark", len(text))
	digits, ok := strings.CutSuffix(text[i+len(mark):], " bytes]")
	n, err := strconv.Atoi(digits)
	kept := text[:i]
	require.True(t, ok, "the mark %q ends with bytes]", text[i:])
	require.NoError(t, err, "the count in the mark")
	require.True(t, strings.HasPrefix(from, kept), "the cut keeps a start of the %d bytes", len(from))
	require.True(t, utf8.ValidString(kept), "the cut ends at a UTF-8 border")
	require.Equal(t, len(from)-len(kept), n, "the count of the bytes the cut left out")
}

func TestFitCutsTheLongestText(t *testing.T) {
	long := strings.Repeat("a", 17<<20)
	// fit gives true only with no error.
	b, ok, _ := fit(protocol.ToolResult{CallID: "call-1", Output: long})
	r, isResult := b.(protocol.ToolResult)
	require.True(t, ok, "fit gave true")
	require.True(t, isResult, "fit gave %T, want a ToolResult", b)
	require.Equal(t, "call-1", r.CallID, "call of the result")
	fits(t, b)
	cutFrom(t, b.(protocol.ToolResult).Output, long)

	// The text of an agent text is cut, and so is the text of an end, whose
	// outcome stays.
	b, ok, _ = fit(protocol.AgentText{Text: long})
	require.True(t, ok, "fit gave true")
	require.IsType(t, protocol.AgentText{}, b, "fit gave an agent text")
	fits(t, b)
	cutFrom(t, b.(protocol.AgentText).Text, long)
	b, ok, _ = fit(protocol.Ended{Outcome: protocol.EndingFailed, Text: long})
	e, isEnd := b.(protocol.Ended)
	require.True(t, ok, "fit gave true")
	require.True(t, isEnd, "fit gave %T, want an end", b)
	require.Equal(t, protocol.EndingFailed, e.Outcome, "outcome of the end")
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
	require.True(t, ok, "fit gave true")
	require.True(t, isQuestion, "fit gave %T, want a question", b)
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
	require.True(t, ok, "fit gave true")
	require.True(t, isCall, "fit gave %T, want a call", b)
	require.Equal(t, call.CallID, gotCall.CallID, "id of the call")
	require.Equal(t, call.Name, gotCall.Name, "name of the call")
	fits(t, b)
	require.Equal(t, "\n[magos: cut 700000 bytes]", gotCall.Input, "the input is cut whole")
	cutFrom(t, gotCall.Arg, call.Arg)

	// Options are not cut, so a question whose options are 17 MiB does not
	// fit.
	huge := protocol.Question{ID: uuid.NewV7(), Form: protocol.Choice{Options: []protocol.Option{{Label: long}}}}
	_, ok, err := fit(huge)
	require.False(t, ok, "fit gives false for a question whose options are 17 MiB")
	require.NoError(t, err)
}

// An event that does not fit, also after its cuts, is logged with no body, and
// an Ended{failed} takes its place: emit reports false, so its session stops.
func TestEventThatDoesNotFitEndsItsSession(t *testing.T) {
	logs := captureLog(t)
	s, _, p := connected(t, Config{})
	sid := uuid.NewV7()
	q := protocol.Question{ID: uuid.NewV7(), Form: protocol.Choice{Options: []protocol.Option{{Label: strings.Repeat("a", 17<<20)}}}}
	raw, err := protocol.Marshal(q)
	require.NoError(t, err)
	require.False(t, s.emit(sid, q), "emit gives false for an event that does not fit")
	text := fmt.Sprintf("an event of %d bytes does not fit in a message", len(raw))
	p.bodies(1, sid, protocol.Ended{Outcome: protocol.EndingFailed, Text: text})
	line := fmt.Sprintf("[WARN] dropped: session %v: the Question of %d bytes does not fit in a message\n", sid, len(raw))
	assert.Equal(t, 1, logs.count(line), "lines %q in the log", line)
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
	require.Error(t, err, "the text \\xff must not encode")
	why := "an event cannot be encoded: " + err.Error()
	require.False(t, s.emit(sid, text), "emit gives false for an event that does not encode")
	p.bodies(1, sid, protocol.Ended{Outcome: protocol.EndingFailed, Text: why})
	line := fmt.Sprintf("[WARN] dropped: session %v: %s\n", sid, why)
	assert.Equal(t, 1, logs.count(line), "lines %q in the log", line)
}

// The reply to the last open question of a session whose turn ended gives the
// harness work, as a send does: Codex ends its turn after a question. So a
// stop right after it, before the harness starts its turn, ends the session
// as cancelled, not as done.
func TestReplyAfterATurnIsWork(t *testing.T) {
	s, _, _ := connected(t, Config{Script: true})
	sid, q := uuid.NewV7(), uuid.NewV7()
	ses := &session{anytime: true, idle: true, open: map[uuid.UUID]bool{q: true}, got: make(chan struct{}, 1), stop: func(error) {}}
	s.mu.Lock()
	s.sessions[sid] = ses
	s.mu.Unlock()
	s.forward(t.Context(), protocol.Reply{ID: uuid.NewV7(), Session: sid, Question: q, Options: []int64{0}})
	assert.False(t, s.waitsForPerson(ses), "the session waits for the person")
}
