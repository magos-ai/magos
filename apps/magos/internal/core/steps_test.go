package core

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// agent connects as the tools of session s, and reads the welcome.
func agent(t *testing.T, sock string, s uuid.UUID) *peer {
	t.Helper()
	p := dial(t, sock)
	p.send(protocol.Hello{Role: protocol.RoleSession, Version: protocol.Version, Session: &s})
	w := p.welcome()
	require.Nil(t, w.Overview, "a session gets no overview")
	return p
}

// brief is a dispatch of the agent of a task.
func brief(text string) protocol.Dispatch {
	return protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: text}
}

func TestSession_startsAStepOfItsOwnTask(t *testing.T) {
	sock, _ := runCore(t, Config{Dir: shortDir(t)})
	c, _ := client(t, sock, nil)
	l := newLayout(t, c)
	v := uuid.NewV7()
	sv, _ := servo(t, sock, v, resume{})
	servo(t, sock, uuid.NewV7(), resume{})
	r := c.do(protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "[]", Servo: &v, Workspace: l.ref("W0")})
	require.Equal(t, protocol.OutcomeDone, r.Outcome, show(r))
	task := *r.Session
	require.IsType(t, protocol.Start{}, sv.next())

	// The tools name no place and no Servo, and what they name is dropped.
	d := brief("Read the change.")
	d.Task, d.Workspace, d.Servo = new(uuid.NewV7()), l.ref("W1"), new(uuid.NewV7())
	d.Step, d.Model, d.Effort = new("Review"), new("sonnet"), new("high")
	r = agent(t, sock, task).do(d)
	require.Equal(t, protocol.OutcomeDone, r.Outcome, show(r))
	assert.Equal(t, protocol.Start{ID: d.ID, Session: *r.Session, Harness: "script", Prompt: "Read the change.",
		Task: &task, Model: new("sonnet"), Effort: new("high")}, sv.next())
}

func TestSession_sameIDStartsOneStep(t *testing.T) {
	sock, _ := runCore(t, Config{Dir: shortDir(t)})
	c, _, task := dispatchOne(t, sock)
	a, d := agent(t, sock, task), brief("[]")
	first := a.do(d)
	require.Equal(t, protocol.OutcomeDone, first.Outcome, show(first))
	// The first result stands, also when the task was paused since.
	require.Equal(t, "done", show(c.do(pause(task))))
	again := a.do(d)
	assert.Equal(t, protocol.OutcomeAlreadyDone, again.Outcome, show(again))
	assert.Equal(t, first.Session, again.Session)
}

func TestSession_refused(t *testing.T) {
	sock, _ := runCore(t, Config{Dir: shortDir(t)})
	c, sv, task := dispatchOne(t, sock)
	start := func(d protocol.Dispatch) uuid.UUID {
		d.ID, d.Harness, d.Prompt = uuid.NewV7(), "script", "[]"
		r := c.do(d)
		require.Equal(t, protocol.OutcomeDone, r.Outcome, show(r))
		require.IsType(t, protocol.Start{}, sv.next())
		return *r.Session
	}
	second, asks, over := start(protocol.Dispatch{Task: &task}), start(protocol.Dispatch{Task: &task}), start(protocol.Dispatch{Task: &task})
	paused := start(protocol.Dispatch{})
	inPaused := start(protocol.Dispatch{Task: &paused})
	failed, finishes := start(protocol.Dispatch{}), start(protocol.Dispatch{})
	// Event 1 is the taken of dispatchOne.
	sv.event(2, asks, ask(uuid.NewV7(), protocol.FreeText{}))
	sv.event(3, over, protocol.Ended{Outcome: protocol.EndingDone})
	sv.event(4, failed, protocol.Ended{Outcome: protocol.EndingFailed})
	require.Equal(t, "done", show(c.do(pause(paused))))
	require.Equal(t, "done", show(c.do(protocol.Cancel{ID: uuid.NewV7(), Session: finishes})))

	text := func(to uuid.UUID) protocol.Send { return protocol.Send{ID: uuid.NewV7(), Session: to, Text: "go on"} }
	name := func(of uuid.UUID, s string) protocol.NameTask {
		return protocol.NameTask{ID: uuid.NewV7(), Task: of, Name: s}
	}
	for _, row := range []struct {
		name string
		from uuid.UUID
		m    protocol.Message
		want string
	}{
		{"no such session", uuid.NewV7(), brief("[]"), "the session is not the agent of a task"},
		{"a step starts none", second, brief("[]"), "the session is not the agent of a task"},
		{"a step names no task", second, name(task, "Name"), "the session is not the agent of a task"},
		{"an agent that ended", failed, brief("[]"), "the session is failed"},
		{"an agent that finishes", finishes, brief("[]"), "the task finishes"},
		{"a step in a paused task", paused, brief("[]"), "the task is paused"},
		{"a message in a paused task", paused, text(inPaused), "the task is paused"},
		{"a message to itself", task, text(task), "the step is not a step of this task"},
		{"a message to another task", task, text(inPaused), "the step is not a step of this task"},
		{"a message to no session", task, text(uuid.NewV7()), "the step is not a step of this task"},
		{"a message to a step that asks", task, text(asks), "the step waits for an answer of the person"},
		{"a message to a step that ended", task, text(over), "the session is done"},
		{"another task", task, name(paused, "Name"), "the session is not the agent of a task"},
		{"an empty name", task, name(task, " "), "the name is empty"},
		{"a long name", task, name(task, strings.Repeat("a", 101)), "the name is longer than 100 characters"},
	} {
		t.Run(row.name, func(t *testing.T) {
			assert.Equal(t, "refused: "+row.want, show(agent(t, sock, row.from).do(row.m)))
		})
	}
}

func TestSession_dispatchWaitsForTheServo(t *testing.T) {
	sock, _ := runCore(t, Config{Dir: shortDir(t)})
	v := uuid.NewV7()
	_, sv, task := dispatchOn(t, sock, v)
	sv.conn.Close()
	require.Eventually(t, func() bool {
		_, w := overviewClient(t, sock, nil)
		return len(*w.Servos) == 0
	}, waitLimit, 10*time.Millisecond)
	a, d := agent(t, sock, task), brief("[]")
	r := a.do(d)
	require.Equal(t, protocol.OutcomeUnavailable, r.Outcome, show(r))
	assert.Equal(t, new("the Servo is not connected"), r.Reason)
	servo(t, sock, v, resume{live: []uuid.UUID{task}})
	r = a.do(d)
	assert.Equal(t, protocol.OutcomeDone, r.Outcome, show(r))
}

func TestSession_messagesAStep(t *testing.T) {
	sock, _ := runCore(t, Config{Dir: shortDir(t)})
	c, sv, task := dispatchOne(t, sock)
	s := step(t, c, task)
	require.IsType(t, protocol.Start{}, sv.next())
	// The step of a message is the core's to name.
	m := protocol.Send{ID: uuid.NewV7(), Session: s, Text: "Look at main.go too.", Step: &task}
	require.Equal(t, "done", show(agent(t, sock, task).do(m)))
	m.Step = nil
	assert.Equal(t, m, sv.next())
}

func TestSession_namesItsTask(t *testing.T) {
	dir := shortDir(t)
	sock, stop := runCore(t, Config{Dir: dir})
	c, _, task := dispatchOne(t, sock)
	a := agent(t, sock, task)
	require.Equal(t, "done", show(c.do(pause(task))))
	require.Equal(t, "done", show(a.do(protocol.NameTask{ID: uuid.NewV7(), Task: task, Name: " #41 Steps "})))
	_, w := overviewClient(t, sock, nil)
	require.Len(t, w.Overview.Sessions, 1)
	assert.Equal(t, "#41 Steps", w.Overview.Sessions[0].Title)
	es := finalLog(t, dir, stop)
	assert.Equal(t, 1, strings.Count(kinds(es), "TaskNamed"))
}

// A session gets its results and no entry, also while the log grows.
// A name stands in one line of a menu, a notification and a row.
func TestSession_namesAreOneLine(t *testing.T) {
	sock, _ := runCore(t, Config{Dir: shortDir(t)})
	_, _, task := dispatchOne(t, sock)
	a := agent(t, sock, task)
	require.Equal(t, "done", show(a.do(protocol.NameTask{ID: uuid.NewV7(), Task: task, Name: " #41 Steps\r\non another\tharness\n"})))
	d := brief("[]")
	d.Step = new("Review\nthe diff")
	require.Equal(t, protocol.OutcomeDone, a.do(d).Outcome)
	_, w := overviewClient(t, sock, nil)
	require.Len(t, w.Overview.Sessions, 2)
	assert.Equal(t, "#41 Steps on another harness", w.Overview.Sessions[0].Title)
	assert.Equal(t, new("Review the diff"), w.Overview.Sessions[1].Step)
}

func TestSession_getsNoEntries(t *testing.T) {
	sock, _ := runCore(t, Config{Dir: shortDir(t)})
	c, _, task := dispatchOne(t, sock)
	a := agent(t, sock, task)
	step(t, c, task)
	m := protocol.NameTask{ID: uuid.NewV7(), Task: task, Name: "Name"}
	a.send(m)
	assert.Equal(t, protocol.CommandResult{ID: m.ID, Outcome: protocol.OutcomeDone}, a.next())
}

func TestSession_otherCommandsAreSkipped(t *testing.T) {
	logs := captureLog(t)
	sock, _ := runCore(t, Config{Dir: shortDir(t)})
	_, _, task := dispatchOne(t, sock)
	a := agent(t, sock, task)
	others := []protocol.Message{
		protocol.Cancel{ID: uuid.NewV7(), Session: task}, pause(task),
		protocol.AddWorkspace{ID: uuid.NewV7(), Name: "Shop"}, protocol.ReadTask{ID: uuid.NewV7(), Task: task},
		protocol.Fetch{ID: uuid.NewV7(), Session: &task},
	}
	for _, m := range others {
		a.send(m)
	}
	m := protocol.NameTask{ID: uuid.NewV7(), Task: task, Name: "Name"}
	a.send(m)
	assert.Equal(t, protocol.CommandResult{ID: m.ID, Outcome: protocol.OutcomeDone}, a.next(), "the first answer")
	assert.Equal(t, len(others), logs.count("[WARN] skipped: session "+task.String()))
}

func TestSession_helloNamesNoSession(t *testing.T) {
	sock, _ := runCore(t, Config{Dir: shortDir(t)})
	p := dial(t, sock)
	p.send(protocol.Hello{Role: protocol.RoleSession, Version: protocol.Version})
	assert.True(t, p.closed())
}

// reporting is a core with a task: its agent, and its step "Review".
type reporting struct {
	t             *testing.T
	c, sv         *peer
	servo         uuid.UUID
	task, step    uuid.UUID
	seq           int64
	dir           string
	stop          func()
	sock, heading string
}

func newReporting(t *testing.T) *reporting {
	t.Helper()
	r := &reporting{t: t, dir: shortDir(t), servo: uuid.NewV7(), seq: 1}
	r.sock, r.stop = runCore(t, Config{Dir: r.dir})
	r.c, r.sv, r.task = dispatchOn(t, r.sock, r.servo)
	res := r.c.do(protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "Read it", Task: &r.task, Step: new("Review")})
	require.Equal(t, protocol.OutcomeDone, res.Outcome, show(res))
	r.step = *res.Session
	require.IsType(t, protocol.Start{}, r.sv.next())
	r.heading = `The step "Review" (id ` + r.step.String() + `, script)`
	return r
}

// silent sends events of session s that give the agent no message.
func (r *reporting) silent(s uuid.UUID, bodies ...protocol.EventBody) {
	r.t.Helper()
	for _, b := range bodies {
		r.seq++
		r.sv.event(r.seq, s, b)
	}
}

// told sends an event of the step, and gives the text that the agent gets.
func (r *reporting) told(body protocol.EventBody) string {
	r.t.Helper()
	r.seq++
	r.sv.send(protocol.Event{Seq: r.seq, Session: r.step, At: 7, Body: body})
	m, ok := r.sv.next().(protocol.Send)
	require.True(r.t, ok, "no message to the agent")
	assert.Equal(r.t, r.task, m.Session, "the session of the message")
	assert.Equal(r.t, &r.step, m.Step, "the step of the message")
	r.sv.ack(r.seq)
	return m.Text
}

func said(text string) protocol.AgentText { return protocol.AgentText{Text: text} }

func TestReport_theLastTextOfTheTurn(t *testing.T) {
	r := newReporting(t)
	r.silent(r.step, said("I look."), said("Two findings.\nOne is real."))
	assert.Equal(t, r.heading+" ended its turn. Its last text:\n\nTwo findings.\nOne is real.", r.told(protocol.TurnEnded{}))
	assert.Equal(t, r.heading+" ended its turn with no text.", r.told(protocol.TurnEnded{}), "a turn with no text of its own")
	// The end of a turn of the agent hides no text of its step.
	r.silent(r.step, said("Three."))
	r.silent(r.task, protocol.TurnEnded{})
	assert.Equal(t, r.heading+" ended its turn. Its last text:\n\nThree.", r.told(protocol.TurnEnded{}))
	// A message in the turn hides no text of it.
	r.silent(r.step, said("Done."))
	require.Equal(t, "done", show(r.c.do(protocol.Send{ID: uuid.NewV7(), Session: r.step, Text: "One more."})))
	require.IsType(t, protocol.Send{}, r.sv.next())
	assert.Equal(t, r.heading+" ended its turn. Its last text:\n\nDone.", r.told(protocol.TurnEnded{}))
}

func TestReport_noNameGivesTheTitle(t *testing.T) {
	r := newReporting(t)
	res := r.c.do(protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "Read it\nand say", Task: &r.task})
	require.Equal(t, protocol.OutcomeDone, res.Outcome, show(res))
	r.step = *res.Session
	require.IsType(t, protocol.Start{}, r.sv.next())
	assert.Equal(t, `The step "Read it" (id `+r.step.String()+`, script) ended its turn with no text.`, r.told(protocol.TurnEnded{}))
}

func TestReport_longTextIsCut(t *testing.T) {
	r := newReporting(t)
	// The cut falls inside a character: each é takes 2 bytes.
	r.silent(r.step, said("a"+strings.Repeat("é", 150<<10)))
	got := r.told(protocol.TurnEnded{})
	assert.True(t, utf8.ValidString(got))
	want := r.heading + " ended its turn. Its last text:\n\na" + strings.Repeat("é", 128<<10-1) + "\n\n[Magos cut 45058 bytes]"
	require.Len(t, got, len(want))
	assert.Equal(t, want[len(want)-40:], got[len(got)-40:])
}

func TestReport_openQuestionHoldsIt(t *testing.T) {
	r := newReporting(t)
	q := ask(uuid.NewV7(), protocol.FreeText{})
	r.silent(r.step, said("Which way?"), q, protocol.TurnEnded{})
	require.Equal(t, "done", show(r.c.do(protocol.Answer{ID: uuid.NewV7(), Question: q.ID, Text: new("Left")})))
	require.IsType(t, protocol.Reply{}, r.sv.next())
	r.silent(r.step, said("Left it is."))
	assert.Equal(t, r.heading+" ended its turn. Its last text:\n\nLeft it is.", r.told(protocol.TurnEnded{}))
}

func TestReport_failed(t *testing.T) {
	r := newReporting(t)
	assert.Equal(t, r.heading+" failed: no such model", r.told(protocol.Ended{Outcome: protocol.EndingFailed, Text: "no such model"}))
}

func TestReport_lost(t *testing.T) {
	r := newReporting(t)
	r.sv.conn.Close()
	r.sv, _ = servo(t, r.sock, r.servo, resume{live: []uuid.UUID{r.task}, last: r.seq})
	m, ok := r.sv.next().(protocol.Send)
	require.True(t, ok, "no message to the agent")
	assert.Equal(t, r.heading+" failed: its session was lost", m.Text)
}

func TestReport_none(t *testing.T) {
	failed := protocol.Ended{Outcome: protocol.EndingFailed, Text: "no"}
	for _, row := range []struct {
		name string
		run  func(r *reporting)
	}{
		{"a step that is done", func(r *reporting) { r.silent(r.step, protocol.Ended{Outcome: protocol.EndingDone}) }},
		{"a step that the person stopped", func(r *reporting) { r.silent(r.step, protocol.Ended{Outcome: protocol.EndingCancelled}) }},
		{"the turn of the agent", func(r *reporting) { r.silent(r.task, said("Hello."), protocol.TurnEnded{}) }},
		{"an agent that ended", func(r *reporting) { r.silent(r.task, failed); r.silent(r.step, protocol.TurnEnded{}, failed) }},
		{"an agent that finishes", func(r *reporting) {
			require.Equal(r.t, "done", show(r.c.do(protocol.Cancel{ID: uuid.NewV7(), Session: r.task})))
			require.IsType(r.t, protocol.Stop{}, r.sv.next())
			r.silent(r.step, protocol.TurnEnded{})
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			r := newReporting(t)
			row.run(r)
			assert.NotContains(t, kinds(finalLog(t, r.dir, r.stop)), "Sent")
		})
	}
}

func TestReport_aCopyOfTheEventReportsOnce(t *testing.T) {
	r := newReporting(t)
	r.told(protocol.TurnEnded{})
	r.sv.event(r.seq, r.step, protocol.TurnEnded{})
	assert.Equal(t, 1, strings.Count(kinds(finalLog(t, r.dir, r.stop)), "Sent"))
}

// A core that stops after the store and before the forward leaves both entries
// in the log, and the next core gives the message to the agent.
func TestReport_survivesAStopAfterTheStore(t *testing.T) {
	dir := shortDir(t)
	v, task, s := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	first, second := dispatched(v, task), dispatched(v, s)
	for _, e := range []*protocol.LogEntry{&first, &second} {
		b, ok := e.Body.(protocol.Dispatched)
		require.True(t, ok)
		b.Task = &task
		e.Body = b
	}
	seed(t, dir, first, second)
	st, err := openStore(dir)
	require.NoError(t, err)
	sent := protocol.Sent{Command: uuid.NewV7(), Text: "It ended.", Step: &s}
	_, err = st.addEvent(entryOf(v, s, protocol.TurnEnded{}), 1, []protocol.LogEntry{entryOf(v, task, sent)})
	require.NoError(t, err)
	require.NoError(t, st.Close())

	sock, _ := runCore(t, Config{Dir: dir})
	sv, _ := servo(t, sock, v, resume{live: []uuid.UUID{task, s}, last: 1})
	assert.Equal(t, protocol.Send{ID: sent.Command, Session: task, Text: "It ended.", Step: &s}, sv.next())
}

func TestReport_inAPauseWaitsForTheWayOn(t *testing.T) {
	r := newReporting(t)
	require.Equal(t, "done", show(r.c.do(pause(r.task))))
	for range 3 {
		r.sv.next() // the paused tasks, and a pause for each session
	}
	r.told(protocol.TurnEnded{})
	_, w := overviewClient(t, r.sock, nil)
	assert.Equal(t, new(true), w.Overview.Sessions[0].Paused, "the agent stays paused")
	require.Equal(t, "done", show(r.c.do(protocol.ContinueTask{ID: uuid.NewV7(), Task: r.task})))
	require.IsType(t, protocol.PausedTasks{}, r.sv.next())
	m, ok := r.sv.next().(protocol.Continue)
	require.True(t, ok)
	assert.Equal(t, r.task, m.Session)
}

func TestStore_addEvent(t *testing.T) {
	st, err := openStore(t.TempDir())
	require.NoError(t, err)
	defer st.Close()
	v, s, a := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	report := []protocol.LogEntry{entryOf(v, a, protocol.Sent{Command: uuid.NewV7(), Text: "It ended.", Step: &s})}
	es, err := st.addEvent(entryOf(v, s, protocol.TurnEnded{}), 1, report)
	require.NoError(t, err)
	assert.Equal(t, "TurnEnded Sent", kinds(es))

	// The report of another event with the same command is dropped, and then
	// the log takes neither entry, and the event is not acked.
	_, err = st.addEvent(entryOf(v, s, protocol.TurnEnded{}), 2, report)
	require.Error(t, err)
	acked, err := st.servoAcked(v)
	require.NoError(t, err)
	assert.Equal(t, int64(1), acked)
	last, err := st.last()
	require.NoError(t, err)
	assert.Equal(t, int64(2), last)
}
