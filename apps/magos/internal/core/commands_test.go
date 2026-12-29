package core

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// twoOptions are the options of a choice in the tests.
var twoOptions = []protocol.Option{{Label: "a"}, {Label: "b"}}

// result reads until the next result, and drops the entries before it.
func (p *peer) result() protocol.CommandResult {
	p.t.Helper()
	for {
		switch m := p.next().(type) {
		case protocol.CommandResult:
			return m
		case protocol.LogEntry:
		default:
			require.Fail(p.t, fmt.Sprintf("got %#v, want a result", m))
		}
	}
}

// do sends command m and gives its result, which must carry the id of m.
func (p *peer) do(m protocol.Message) protocol.CommandResult {
	p.t.Helper()
	var id uuid.UUID
	switch m := m.(type) {
	case protocol.Dispatch:
		id = m.ID
	case protocol.Send:
		id = m.ID
	case protocol.Answer:
		id = m.ID
	case protocol.Cancel:
		id = m.ID
	case protocol.AddWorkspace:
		id = m.ID
	case protocol.AddProject:
		id = m.ID
	case protocol.AddGrant:
		id = m.ID
	case protocol.RemoveGrant:
		id = m.ID
	case protocol.ChangeGrant:
		id = m.ID
	case protocol.AddExtension:
		id = m.ID
	case protocol.RemoveExtension:
		id = m.ID
	case protocol.PauseTask:
		id = m.ID
	case protocol.ContinueTask:
		id = m.ID
	case protocol.ChangeSettings:
		id = m.ID
	case protocol.NameTask:
		id = m.ID
	}
	p.send(m)
	r := p.result()
	require.Equal(p.t, id, r.ID, "the id of the result")
	return r
}

// show gives the outcome of a result, its session and its reason, as
// "refused: the session is lost".
func show(r protocol.CommandResult) string {
	s := string(r.Outcome)
	if r.Session != nil {
		s += " " + r.Session.String()
	}
	if r.Reason != nil {
		s += ": " + *r.Reason
	}
	return s
}

// same fails the test when got and want differ as JSON.
func same(t *testing.T, got, want any) {
	t.Helper()
	g, err := protocol.Marshal(got)
	require.NoError(t, err)
	w, err := protocol.Marshal(want)
	require.NoError(t, err)
	assert.Equal(t, string(w), string(g))
}

// ask is a question of a test, with form f.
func ask(id uuid.UUID, f protocol.QuestionForm) protocol.Question {
	return protocol.Question{ID: id, Header: "h", Text: "q", Form: f}
}

// entryOf is an entry of the core for session s of Servo v.
func entryOf(v, s uuid.UUID, body protocol.EventBody) protocol.LogEntry {
	return protocol.LogEntry{At: 1, Servo: &v, Session: &s, Body: body}
}

// session names a session s of a Servo v.
type session struct{ v, s uuid.UUID }

// seedEvents stores events of the session at, numbered from 1, in the
// log of dir before the core starts.
func seedEvents(t *testing.T, dir string, at session, bodies ...protocol.EventBody) {
	t.Helper()
	st, err := openStore(dir)
	require.NoError(t, err)
	defer st.Close()
	for i, b := range bodies {
		e := protocol.LogEntry{At: 7, Servo: &at.v, Session: &at.s, Body: b}
		_, ok, addErr := st.add(e, int64(i+1))
		require.NoError(t, addErr, "seed event %d", i+1)
		require.True(t, ok, "seed event %d: not stored", i+1)
	}
}

// finalLog stops the core, and gives the whole log of dir.
func finalLog(t *testing.T, dir string, stop func()) []protocol.LogEntry {
	t.Helper()
	stop()
	st, err := openStore(dir)
	require.NoError(t, err)
	defer st.Close()
	es, err := st.after(0, pageSize)
	require.NoError(t, err)
	return es
}

// dispatchOne connects a new Servo and client c to the core at sock, and lets c
// dispatch session S on the Servo. The Servo takes the start: that is its
// event 1.
func dispatchOne(t *testing.T, sock string) (c, sv *peer, s uuid.UUID) {
	t.Helper()
	return dispatchOn(t, sock, uuid.NewV7())
}

// dispatchOn is dispatchOne with the Servo v.
func dispatchOn(t *testing.T, sock string, v uuid.UUID) (c, sv *peer, s uuid.UUID) {
	t.Helper()
	c, _ = client(t, sock, nil)
	sv, _ = servo(t, sock, v, resume{})
	d := protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "[]"}
	r := c.do(d)
	require.Equal(t, protocol.OutcomeDone, r.Outcome, "dispatch outcome")
	require.NotNil(t, r.Session, "dispatch session")
	s = *r.Session
	same(t, sv.next(), protocol.Start{ID: d.ID, Session: s, Harness: d.Harness, Prompt: d.Prompt, Task: &s})
	sv.event(1, s, protocol.Taken{Command: d.ID})
	return c, sv, s
}

func TestDispatchStartsOnce(t *testing.T) {
	dir := shortDir(t)
	sock, stop := runCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	v := uuid.NewV7()
	sv, _ := servo(t, sock, v, resume{})

	d := protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: `[{"step":"end"}]`}
	r := c.do(d)
	require.Equal(t, protocol.OutcomeDone, r.Outcome, "the outcome of the result")
	require.NotNil(t, r.Session, "the session of the result")
	s := *r.Session
	same(t, sv.next(), protocol.Start{ID: d.ID, Session: s, Harness: d.Harness, Prompt: d.Prompt, Task: &s})
	require.Equal(t, "alreadyDone "+s.String(), show(c.do(d)), "the same dispatch again")
	// The ack comes next, so no second start came before it.
	sv.event(1, s, protocol.Taken{Command: d.ID})

	es := finalLog(t, dir, stop)
	require.Equal(t, "ServoConnected Dispatched Taken", kinds(es), "log, want one dispatched")
	gv, gs := ids(es[1])
	require.Equal(t, v, gv, "the Servo of the dispatched")
	require.Equal(t, s, gs, "the session of the dispatched")
	same(t, es[1].Body, protocol.Dispatched{Command: d.ID, Servo: v, Harness: d.Harness, Prompt: d.Prompt, Task: &s})
}

func TestDispatchRefused(t *testing.T) {
	dir := shortDir(t)
	sock, stop := runCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	d := protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "[]"}
	require.Equal(t, "refused: no Servo is connected", show(c.do(d)), "with no Servo")

	// The refusal stored nothing, so the same id runs once a Servo connects.
	v, w, away := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	sv, _ := servo(t, sock, v, resume{})
	r := c.do(d)
	require.Equal(t, protocol.OutcomeDone, r.Outcome, "the outcome with a Servo")
	require.NotNil(t, r.Session, "the session with a Servo")
	same(t, sv.next(), protocol.Start{ID: d.ID, Session: *r.Session, Harness: d.Harness, Prompt: d.Prompt, Task: r.Session})

	sw, _ := servo(t, sock, w, resume{})
	require.Equal(t, "refused: more than one Servo is connected, and the dispatch names none",
		show(c.do(protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "[]"})), "with two Servos and none named")
	require.Equal(t, "refused: the Servo is not connected",
		show(c.do(protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "[]", Servo: &away})),
		"to a Servo that is not connected")
	named := protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "[]", Servo: &w}
	r = c.do(named)
	require.Equal(t, protocol.OutcomeDone, r.Outcome, "the outcome to Servo W")
	require.NotNil(t, r.Session, "the session to Servo W")
	same(t, sw.next(), protocol.Start{ID: named.ID, Session: *r.Session, Harness: named.Harness, Prompt: named.Prompt, Task: r.Session})

	es := finalLog(t, dir, stop)
	require.Equal(t, "ServoConnected Dispatched ServoConnected Dispatched", kinds(es),
		"log, want only the two dispatches that are done")
	first := es[1].Body.(protocol.Dispatched)
	require.Equal(t, d.ID, first.Command, "the command of the first dispatched")
	require.Equal(t, v, first.Servo, "the Servo of the first dispatched")
	second := es[3].Body.(protocol.Dispatched)
	require.Equal(t, named.ID, second.Command, "the command of the second dispatched")
	require.Equal(t, w, second.Servo, "the Servo of the second dispatched")
}

func TestCommandsAreForwarded(t *testing.T) {
	dir := shortDir(t)
	sock, stop := runCore(t, Config{Dir: dir})
	v := uuid.NewV7()
	c, sv, s := dispatchOn(t, sock, v)
	q := uuid.NewV7()
	sv.event(2, s, ask(q, protocol.Choice{Options: twoOptions, FreeText: true}))

	send := protocol.Send{ID: uuid.NewV7(), Session: s, Text: "go on"}
	answer := protocol.Answer{ID: uuid.NewV7(), Question: q, Options: []int64{1}, Text: new("a comment")}
	cancel := protocol.Cancel{ID: uuid.NewV7(), Session: s}
	for _, f := range []struct{ command, forward protocol.Message }{
		{send, send},
		{answer, protocol.Reply{ID: answer.ID, Session: s, Question: q, Options: []int64{1}, Text: new("a comment")}},
		{cancel, protocol.Stop{ID: cancel.ID, Session: s}},
	} {
		require.Equal(t, "done", show(c.do(f.command)), "%T", f.command)
		same(t, sv.next(), f.forward)
		// The command a second time is done already. The Servo gets no second
		// forward: the next forward, or the ack below, comes next.
		require.Equal(t, "alreadyDone", show(c.do(f.command)), "%T again", f.command)
	}
	sv.event(3, s, protocol.AgentText{Text: "after"})

	es := finalLog(t, dir, stop)
	require.Equal(t, "ServoConnected Dispatched Taken Question Sent Answered CancelRequested AgentText", kinds(es), "log")
	for i, want := range []protocol.EventBody{
		protocol.Sent{Command: send.ID, Text: "go on"},
		protocol.Answered{Command: answer.ID, Question: q, Options: []int64{1}, Text: new("a comment")},
		protocol.CancelRequested{Command: cancel.ID},
	} {
		e := es[4+i]
		gv, gs := ids(e)
		require.Equal(t, v, gv, "the Servo of entry %d", e.Seq)
		require.Equal(t, s, gs, "the session of entry %d", e.Seq)
		same(t, e.Body, want)
	}
}

func TestAnswerChecks(t *testing.T) {
	dir := shortDir(t)
	// On a Servo that is away, S3 ended failed and S4 ended cancelled.
	away, s3, s4 := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	seed(t, dir, dispatched(away, s3), entryOf(away, s3, protocol.Ended{Outcome: protocol.EndingFailed}),
		dispatched(away, s4), entryOf(away, s4, protocol.Ended{Outcome: protocol.EndingCancelled}))
	sock, stop := runCore(t, Config{Dir: dir})
	c, sv, s := dispatchOne(t, sock)
	one, many, comment, free, words := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	sv.event(2, s, ask(one, protocol.Choice{Options: twoOptions}))
	sv.event(3, s, ask(many, protocol.Choice{Options: twoOptions, Multiple: true}))
	sv.event(4, s, ask(comment, protocol.Choice{Options: twoOptions, FreeText: true}))
	sv.event(5, s, ask(free, protocol.Choice{Options: twoOptions, FreeText: true}))
	sv.event(6, s, ask(words, protocol.FreeText{}))
	// Session S2 asks a question and ends: the end closes the question.
	d := protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "[]"}
	r := c.do(d)
	require.NotNil(t, r.Session, "dispatch of S2: %s", show(r))
	s2, late := *r.Session, uuid.NewV7()
	same(t, sv.next(), protocol.Start{ID: d.ID, Session: s2, Harness: d.Harness, Prompt: d.Prompt, Task: &s2})
	sv.event(7, s2, ask(late, protocol.FreeText{}))
	sv.event(8, s2, protocol.Ended{Outcome: protocol.EndingDone, Text: "done"})

	for _, tc := range []struct {
		name string
		m    protocol.Message
		want string
	}{
		{"send to no session", protocol.Send{ID: uuid.NewV7(), Session: uuid.NewV7(), Text: "t"},
			"refused: the session does not exist"},
		{"cancel of no session", protocol.Cancel{ID: uuid.NewV7(), Session: uuid.NewV7()},
			"refused: the session does not exist"},
		{"send to a session that ended", protocol.Send{ID: uuid.NewV7(), Session: s2, Text: "t"},
			"refused: the session is done"},
		{"cancel of a session that ended", protocol.Cancel{ID: uuid.NewV7(), Session: s2},
			"refused: the session is done"},
		{"send to a session that failed", protocol.Send{ID: uuid.NewV7(), Session: s3, Text: "t"},
			"refused: the session is failed"},
		{"send to a session that is cancelled", protocol.Send{ID: uuid.NewV7(), Session: s4, Text: "t"},
			"refused: the session is cancelled"},
		{"answer in a session that ended", protocol.Answer{ID: uuid.NewV7(), Question: late, Text: new("t")},
			"refused: the question is not open"},
		{"answer to a question that no session asks", protocol.Answer{ID: uuid.NewV7(), Question: uuid.NewV7(), Text: new("t")},
			"refused: the question is not open"},
		{"choice: no option and no text", protocol.Answer{ID: uuid.NewV7(), Question: one},
			"refused: the answer has no option and no text"},
		{"choice: no option and an empty text", protocol.Answer{ID: uuid.NewV7(), Question: free, Text: new("")},
			"refused: the answer has no option and no text"},
		{"choice: an option past the list", protocol.Answer{ID: uuid.NewV7(), Question: one, Options: []int64{2}},
			"refused: option 2 is not in the list"},
		{"choice: an option below the list", protocol.Answer{ID: uuid.NewV7(), Question: one, Options: []int64{-1}},
			"refused: option -1 is not in the list"},
		{"choice: two options where one is allowed", protocol.Answer{ID: uuid.NewV7(), Question: one, Options: []int64{0, 1}},
			"refused: the question takes one option"},
		{"choice: a text where none is allowed", protocol.Answer{ID: uuid.NewV7(), Question: one, Options: []int64{0}, Text: new("t")},
			"refused: the question takes no text"},
		{"free text: an option", protocol.Answer{ID: uuid.NewV7(), Question: words, Options: []int64{0}, Text: new("t")},
			"refused: the question takes no option"},
		{"free text: no text", protocol.Answer{ID: uuid.NewV7(), Question: words},
			"refused: the answer has no text"},
		{"free text: an empty text", protocol.Answer{ID: uuid.NewV7(), Question: words, Text: new("")},
			"refused: the answer has no text"},
		{"choice with free text: an option and a text",
			protocol.Answer{ID: uuid.NewV7(), Question: comment, Options: []int64{1}, Text: new("a comment")},
			"done"},
		{"choice with free text: a text alone", protocol.Answer{ID: uuid.NewV7(), Question: free, Text: new("t")},
			"done"},
		{"choice of more than one: an option twice", protocol.Answer{ID: uuid.NewV7(), Question: many, Options: []int64{1, 1}},
			"refused: option 1 comes twice"},
		{"choice of more than one: two options", protocol.Answer{ID: uuid.NewV7(), Question: many, Options: []int64{0, 1}},
			"done"},
		{"free text: a text", protocol.Answer{ID: uuid.NewV7(), Question: words, Text: new("t")},
			"done"},
	} {
		assert.Equal(t, tc.want, show(c.do(tc.m)), tc.name)
	}

	// Only the four answers that are done are in the log.
	want := "Dispatched Ended Dispatched Ended ServoLost " +
		"ServoConnected Dispatched Taken Question Question Question Question Question " +
		"Dispatched Question Ended Answered Answered Answered Answered"
	require.Equal(t, want, kinds(finalLog(t, dir, stop)), "log")
}

func TestSecondAnswer(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	c, sv, s := dispatchOne(t, sock)
	q := uuid.NewV7()
	sv.event(2, s, ask(q, protocol.Choice{Options: twoOptions}))

	a1 := protocol.Answer{ID: uuid.NewV7(), Question: q, Options: []int64{0}}
	require.Equal(t, "done", show(c.do(a1)), "A1")
	same(t, sv.next(), protocol.Reply{ID: a1.ID, Session: s, Question: q, Options: []int64{0}})
	a2 := protocol.Answer{ID: uuid.NewV7(), Question: q, Options: []int64{1}}
	require.Equal(t, "alreadyAnswered", show(c.do(a2)), "A2")
	require.Equal(t, "alreadyDone", show(c.do(a1)), "A1 again")
	// The ack comes next, so no second reply came before it.
	sv.event(3, s, protocol.AgentText{Text: "after"})
}

// Two clients answer one question at the same moment: one answer is done, each
// other one is alreadyAnswered, and the Servo gets one reply.
func TestConcurrentAnswers(t *testing.T) {
	dir := shortDir(t)
	sock, stop := runCore(t, Config{Dir: dir})
	a, sv, s := dispatchOne(t, sock)
	b, _ := client(t, sock, nil)
	q := uuid.NewV7()
	sv.event(2, s, ask(q, protocol.FreeText{}))

	waiting := map[uuid.UUID]bool{}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, p := range []*peer{a, b} {
		answers := make([]protocol.Message, 10)
		for i := range answers {
			id := uuid.NewV7()
			waiting[id] = true
			answers[i] = protocol.Answer{ID: id, Question: q, Text: new("an answer")}
		}
		wg.Go(func() {
			<-start
			for _, m := range answers {
				if !assert.NoError(t, p.w.Write(m)) {
					return
				}
			}
		})
	}
	close(start)
	wg.Wait()

	var winner uuid.UUID
	outcomes := map[protocol.Outcome]int{}
	for _, p := range []*peer{a, b} {
		for range 10 {
			r := p.result()
			require.True(t, waiting[r.ID], "result %+v: no answer with that id waits for its result", r)
			delete(waiting, r.ID)
			outcomes[r.Outcome]++
			if r.Outcome == protocol.OutcomeDone {
				winner = r.ID
			}
		}
	}
	require.Equal(t, 1, outcomes[protocol.OutcomeDone], "outcomes %v", outcomes)
	require.Equal(t, 19, outcomes[protocol.OutcomeAlreadyAnswered], "outcomes %v", outcomes)
	same(t, sv.next(), protocol.Reply{ID: winner, Session: s, Question: q, Text: new("an answer")})
	// The ack comes next, so no second reply came before it.
	sv.event(3, s, protocol.AgentText{Text: "after"})
	require.Equal(t, "ServoConnected Dispatched Taken Question Answered AgentText", kinds(finalLog(t, dir, stop)),
		"log, want one answered")
}

func TestForwardsWaitForTheServo(t *testing.T) {
	dir := shortDir(t)
	v, s, q, c0, c1 := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	// The send C0 has no taken in the log, and the send C1 has one.
	seed(t, dir, dispatched(v, s), entryOf(v, s, protocol.Sent{Command: c0, Text: "zero"}),
		entryOf(v, s, protocol.Sent{Command: c1, Text: "one"}))
	seedEvents(t, dir, session{v, s}, protocol.Taken{Command: c1}, ask(q, protocol.FreeText{}))
	sock := startCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)

	// While the Servo is away, an answer, ten sends and a cancel are done.
	// More than 8 forwards wait, so the order of a Go map is not the order of
	// the log: a map of up to 8 keeps its keys in one group.
	answer := protocol.Answer{ID: uuid.NewV7(), Question: q, Text: new("two")}
	commands := append(make([]protocol.Message, 0, 12), answer)
	forwards := append(make([]protocol.Message, 0, 13),
		protocol.Send{ID: c0, Session: s, Text: "zero"},
		protocol.Reply{ID: answer.ID, Session: s, Question: q, Text: new("two")})
	taken := append(make([]uuid.UUID, 0, 12), c0, answer.ID)
	for i := range 10 {
		send := protocol.Send{ID: uuid.NewV7(), Session: s, Text: strconv.Itoa(i)}
		commands, forwards, taken = append(commands, send), append(forwards, send), append(taken, send.ID)
	}
	cancel := protocol.Cancel{ID: uuid.NewV7(), Session: s}
	commands, forwards = append(commands, cancel), append(forwards, protocol.Stop{ID: cancel.ID, Session: s})
	for _, m := range commands {
		require.Equal(t, "done", show(c.do(m)), "%T while the Servo is away", m)
	}

	first, w := servo(t, sock, v, resume{live: []uuid.UUID{s}, last: 4})
	require.Equal(t, int64(2), w.Stored, "stored of the welcome")
	// Each ack comes next, so no forward comes before the replay ends.
	first.event(3, s, protocol.AgentText{Text: "3"})
	first.event(4, s, protocol.AgentText{Text: "4"})
	// Then the forwards come in the order of the log, and C1 does not come.
	for _, want := range forwards {
		same(t, first.next(), want)
	}

	// The Servo takes each forward but the stop, so its next connection gets
	// again only the stop.
	for i, id := range taken {
		first.event(int64(5+i), s, protocol.Taken{Command: id})
	}
	second, _ := servo(t, sock, v, resume{live: []uuid.UUID{s}, last: 0})
	same(t, second.next(), protocol.Stop{ID: cancel.ID, Session: s})
	second.event(int64(5+len(taken)), s, protocol.AgentText{Text: "after"})
}

// A taken takes a forward out of pending only when it is of the session of
// that forward: after a taken with the same id in another session, the next
// connection of the Servo gets the forward again.
func TestTakenOfAnotherSessionKeepsTheForward(t *testing.T) {
	dir := shortDir(t)
	v, s, other, c0 := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	seed(t, dir, dispatched(v, s), dispatched(v, other), entryOf(v, s, protocol.Sent{Command: c0, Text: "zero"}))
	sock := startCore(t, Config{Dir: dir})
	forward := protocol.Send{ID: c0, Session: s, Text: "zero"}
	first, _ := servo(t, sock, v, resume{live: []uuid.UUID{s, other}, last: 0})
	same(t, first.next(), forward)
	first.event(1, other, protocol.Taken{Command: c0})
	second, _ := servo(t, sock, v, resume{live: []uuid.UUID{s, other}, last: 0})
	same(t, second.next(), forward)
}

func TestStartIsNeverSentAgain(t *testing.T) {
	dir := shortDir(t)
	v, gone, kept, toKept := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	// No start has a taken, and no send has one.
	seed(t, dir, dispatched(v, gone), dispatched(v, kept),
		entryOf(v, gone, protocol.Sent{Command: uuid.NewV7(), Text: "lost"}),
		entryOf(v, kept, protocol.Sent{Command: toKept, Text: "kept"}))
	sock := startCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	sv, _ := servo(t, sock, v, resume{live: []uuid.UUID{kept}, last: 0})

	got := c.read(7)
	require.Equal(t, "Dispatched Dispatched Sent Sent ServoLost ServoConnected SessionLost", kinds(got), "entries")
	_, gs := ids(got[6])
	require.Equal(t, gone, gs, "the session of the sessionLost")
	// Only the send to the session that the Servo holds comes, and then the
	// ack: no start of either session, and nothing for the lost one.
	same(t, sv.next(), protocol.Send{ID: toKept, Session: kept, Text: "kept"})
	sv.event(1, kept, protocol.AgentText{Text: "a"})
}

func TestAnswerToALostSession(t *testing.T) {
	dir := shortDir(t)
	v, s, q := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	seed(t, dir, dispatched(v, s))
	seedEvents(t, dir, session{v, s}, ask(q, protocol.FreeText{}))
	sock, stop := runCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	servo(t, sock, v, resume{})
	require.Equal(t, "Dispatched Question ServoLost ServoConnected SessionLost", kinds(c.read(5)),
		"entries, want the sessionLost")

	require.Equal(t, "refused: the session is lost",
		show(c.do(protocol.Answer{ID: uuid.NewV7(), Question: q, Text: new("late")})), "answer")
	var f protocol.Folder
	for _, e := range finalLog(t, dir, stop) {
		f.Add(e)
	}
	o := f.Copy()
	require.Len(t, o.Sessions, 1, "sessions of the overview")
	require.Equal(t, protocol.StatusLost, o.Sessions[0].Status, "the session is lost")
	require.Len(t, o.Sessions[0].Questions, 1, "the question stays open")
	require.Equal(t, q, o.Sessions[0].Questions[0].ID, "the question stays open")
}

// A client dispatches while a Servo that just connected sends its replay. The
// start goes at once, a send to the new session goes after the replay, and
// the new session is not lost: only the session that the hello does not list
// is lost.
func TestDispatchDuringReplayIsNotLost(t *testing.T) {
	dir := shortDir(t)
	v, s0, s9 := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	seed(t, dir, dispatched(v, s0), dispatched(v, s9))
	seedEvents(t, dir, session{v, s0}, protocol.AgentText{Text: "1"}, protocol.AgentText{Text: "2"},
		protocol.AgentText{Text: "3"})
	sock, stop := runCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	sv, w := servo(t, sock, v, resume{live: []uuid.UUID{s0}, last: 5})
	require.Equal(t, int64(3), w.Stored, "stored of the welcome")

	d := protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "[]", Servo: &v}
	r := c.do(d)
	require.Equal(t, protocol.OutcomeDone, r.Outcome, "dispatch outcome")
	require.NotNil(t, r.Session, "dispatch session")
	s := *r.Session
	same(t, sv.next(), protocol.Start{ID: d.ID, Session: s, Harness: d.Harness, Prompt: d.Prompt, Task: &s})
	// A send to S waits for the end of the replay, and then goes, though S is
	// not in the live of the hello.
	send := protocol.Send{ID: uuid.NewV7(), Session: s, Text: "early"}
	require.Equal(t, "done", show(c.do(send)), "send")
	sv.event(4, s0, protocol.AgentText{Text: "4"})
	sv.event(5, s0, protocol.AgentText{Text: "5"})
	same(t, sv.next(), send)

	es := finalLog(t, dir, stop)
	want := "Dispatched Dispatched AgentText AgentText AgentText ServoLost ServoConnected " +
		"Dispatched Sent AgentText AgentText SessionLost"
	require.Equal(t, want, kinds(es), "log")
	_, gs := ids(es[len(es)-1])
	require.Equal(t, s9, gs, "the session of the sessionLost, want S9")
}

// A command whose entry a unique index of the log drops gets no result: its
// connection closes, and the resend gets the outcome of the entry that the
// log holds. A trigger stores a copy of each sent first, with the same
// command id, as a second writer of core.db could.
func TestDroppedEntryClosesTheConnection(t *testing.T) {
	dir := shortDir(t)
	st, err := openStore(dir)
	require.NoError(t, err)
	_, err = st.db.Exec(`CREATE TRIGGER copy BEFORE INSERT ON log WHEN NEW.kind = 'sent' BEGIN
		INSERT INTO log (at, servo, session, kind, body, command)
		VALUES (NEW.at, NEW.servo, NEW.session, NEW.kind, NEW.body, NEW.command);
	END`)
	st.Close()
	require.NoError(t, err)
	sock := startCore(t, Config{Dir: dir})
	c, _, s := dispatchOne(t, sock)
	send := protocol.Send{ID: uuid.NewV7(), Session: s, Text: "go on"}
	c.send(send)
	require.NoError(t, c.conn.SetReadDeadline(time.Now().Add(waitLimit)))
	for {
		m, err := c.r.Read()
		if errors.Is(err, os.ErrDeadlineExceeded) {
			require.Fail(t, "the connection stays open")
		}
		if err != nil {
			break
		}
		if r, ok := m.(protocol.CommandResult); ok {
			require.Fail(t, fmt.Sprintf("the send got the result %s, want none", show(r)))
		}
	}
	again, _ := client(t, sock, nil)
	require.Equal(t, "alreadyDone", show(again.do(send)), "the send again")
}

func TestTooLongIsRefused(t *testing.T) {
	dir := shortDir(t)
	sock, stop := runCore(t, Config{Dir: dir})
	c, _, s := dispatchOne(t, sock)
	id := uuid.NewV7()
	empty, err := protocol.Marshal(protocol.Sent{Command: id})
	require.NoError(t, err)
	long := strings.Repeat("a", protocol.MaxBodyBytes+1-len(empty))
	b, err := protocol.Marshal(protocol.Sent{Command: id, Text: long})
	require.NoError(t, err)
	require.Len(t, b, protocol.MaxBodyBytes+1, "the body")
	require.Equal(t, "refused: the message is too long", show(c.do(protocol.Send{ID: id, Session: s, Text: long})), "send")
	require.Equal(t, "ServoConnected Dispatched Taken", kinds(finalLog(t, dir, stop)), "log, want no sent")
}
