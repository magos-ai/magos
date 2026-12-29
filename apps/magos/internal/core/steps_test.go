package core

import (
	"strings"
	"testing"
	"time"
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
