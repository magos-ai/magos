package core

import (
	"strings"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// step dispatches one more step of the task on c, and gives its session.
func step(t *testing.T, c *peer, task uuid.UUID) uuid.UUID {
	t.Helper()
	r := c.do(protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "[]", Task: &task})
	require.Equal(t, protocol.OutcomeDone, r.Outcome, show(r))
	return *r.Session
}

// pause pauses the task on c.
func pause(task uuid.UUID) protocol.PauseTask {
	return protocol.PauseTask{ID: uuid.NewV7(), Task: task}
}

func TestDispatch_firstStepNamesItsTask(t *testing.T) {
	dir := shortDir(t)
	sock, stop := runCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	sv, _ := servo(t, sock, uuid.NewV7(), resume{})
	d := protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "[]", Step: new(" Code ")}
	r := c.do(d)
	require.Equal(t, protocol.OutcomeDone, r.Outcome)
	start, ok := sv.next().(protocol.Start)
	require.True(t, ok)
	assert.Equal(t, r.Session, start.Task, "the task of the start")
	es := finalLog(t, dir, stop)
	body, ok := es[len(es)-1].Body.(protocol.Dispatched)
	require.True(t, ok, kinds(es))
	assert.Equal(t, r.Session, body.Task, "the task of the entry")
	assert.Equal(t, new("Code"), body.Step, "the name of the step")
}

func TestDispatch_secondStepTakesTheTask(t *testing.T) {
	dir := shortDir(t)
	sock, stop := runCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	l := newLayout(t, c)
	v := uuid.NewV7()
	servo(t, sock, v, resume{})
	// With a second Servo, a dispatch that names none is refused, but a step
	// goes to the Servo of its task.
	servo(t, sock, uuid.NewV7(), resume{})
	gh := builtIn.list[0].ID
	require.Equal(t, "done", show(c.do(placeGrant{"P00", "magos-ai", false}.add(l, uuid.NewV7()))))
	r := c.do(protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "[]", Servo: &v,
		Project: l.ref("P00"), Repository: new("magos-ai/magos"), Connector: &gh})
	require.Equal(t, protocol.OutcomeDone, r.Outcome, show(r))
	second := step(t, c, *r.Session)
	es := finalLog(t, dir, stop)
	last := es[len(es)-1]
	require.Equal(t, second, *last.Session)
	body, ok := last.Body.(protocol.Dispatched)
	require.True(t, ok, kinds(es))
	assert.Equal(t, v, body.Servo)
	assert.Equal(t, l.ref("W0"), body.Workspace)
	assert.Equal(t, l.ref("P00"), body.Project)
	assert.Equal(t, new("magos-ai/magos"), body.Repository)
	assert.Equal(t, &gh, body.Connector)
	assert.Equal(t, r.Session, body.Task)
}

func TestDispatch_stepRefused(t *testing.T) {
	dir := shortDir(t)
	old, v := uuid.NewV7(), uuid.NewV7()
	seed(t, dir, dispatched(v, old))
	sock, _ := runCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	l := newLayout(t, c)
	servo(t, sock, v, resume{live: []uuid.UUID{old}})
	w := uuid.NewV7()
	servo(t, sock, w, resume{})
	gh := builtIn.list[0].ID
	for _, name := range []string{"W0", "W1"} {
		require.Equal(t, "done", show(c.do(placeGrant{name, "magos-ai", false}.add(l, uuid.NewV7()))))
	}
	first := func(d protocol.Dispatch) uuid.UUID {
		d.ID, d.Harness, d.Prompt, d.Servo = uuid.NewV7(), "script", "[]", &v
		r := c.do(d)
		require.Equal(t, protocol.OutcomeDone, r.Outcome, show(r))
		return *r.Session
	}
	task := first(protocol.Dispatch{Project: l.ref("P00"), Repository: new("magos-ai/magos"), Connector: &gh})
	second := step(t, c, task)
	paused := first(protocol.Dispatch{})
	require.Equal(t, "done", show(c.do(pause(paused))))

	for _, row := range []struct {
		name string
		d    protocol.Dispatch
		want string
	}{
		{"no such task", protocol.Dispatch{Task: new(uuid.NewV7())}, "the task does not exist"},
		{"a later step is no task", protocol.Dispatch{Task: &second}, "the task does not exist"},
		{"an older build", protocol.Dispatch{Task: &old}, "the task is from an older build"},
		{"a paused task", protocol.Dispatch{Task: &paused}, "the task is paused"},
		{"another workspace", protocol.Dispatch{Task: &task, Workspace: l.ref("W1")}, "the task is in another place"},
		{"another project", protocol.Dispatch{Task: &task, Project: l.ref("P01")}, "the task is in another place"},
		{"a place for a task with none", protocol.Dispatch{Task: &old, Workspace: l.ref("W1")}, "the task is from an older build"},
		{"another repository", protocol.Dispatch{Task: &task, Repository: new("magos-ai/other"), Connector: &gh},
			"the task works on another repository"},
		{"another connector", protocol.Dispatch{Task: &task, Connector: new("other")}, "the task works on another repository"},
		{"another Servo", protocol.Dispatch{Task: &task, Servo: &w}, "the files of the task are on another Servo"},
		{"a long name", protocol.Dispatch{Task: &task, Step: new(strings.Repeat("a", 101))},
			"the name of the step is longer than 100 characters"},
	} {
		t.Run(row.name, func(t *testing.T) {
			row.d.ID, row.d.Harness, row.d.Prompt = uuid.NewV7(), "script", "[]"
			assert.Equal(t, "refused: "+row.want, show(c.do(row.d)))
		})
	}
	t.Run("the same values are taken", func(t *testing.T) {
		assert.Equal(t, protocol.OutcomeDone, c.do(protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "[]", Task: &task,
			Servo: &v, Workspace: l.ref("W0"), Project: l.ref("P00"), Repository: new("Magos-AI/magos"), Connector: &gh}).Outcome)
	})
}

func TestDispatch_oldServo(t *testing.T) {
	sock, _ := runCore(t, Config{Dir: shortDir(t)})
	c, _ := client(t, sock, nil)
	servo(t, sock, uuid.NewV7(), resume{old: true})
	assert.Equal(t, "refused: update the Servo", show(c.do(protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "[]"})))
}

func TestPauseTask(t *testing.T) {
	for _, row := range []struct {
		name string
		live int // the steps that have not ended, of two
		want string
	}{
		{"no step runs", 0, "TaskPaused"},
		{"one step runs", 1, "TaskPaused Paused"},
		{"two steps run", 2, "TaskPaused Paused Paused"},
	} {
		t.Run(row.name, func(t *testing.T) {
			dir := shortDir(t)
			sock, stop := runCore(t, Config{Dir: dir})
			c, sv, task := dispatchOne(t, sock)
			second := step(t, c, task)
			sv.next() // the start
			steps := []uuid.UUID{task, second}
			seq := int64(2)
			for _, s := range steps[row.live:] {
				sv.event(seq, s, protocol.Ended{Outcome: protocol.EndingDone})
				seq++
			}
			m := pause(task)
			require.Equal(t, "done", show(c.do(m)))
			require.Equal(t, "alreadyDone", show(c.do(m)), "a resend")
			tasks, ok := sv.next().(protocol.PausedTasks)
			require.True(t, ok, "the Servo gets the list first")
			assert.Equal(t, []uuid.UUID{task}, tasks.Tasks)
			for _, s := range steps[:row.live] {
				p, ok := sv.next().(protocol.Pause)
				require.True(t, ok)
				assert.Equal(t, s, p.Session)
			}
			es := finalLog(t, dir, stop)
			i := len(es) - 1 - row.live
			assert.Equal(t, row.want, kinds(es[i:]))
			assert.Equal(t, task, *es[i].Session, "a read of the task gives the entry")
		})
	}
}

func TestPauseTask_afterAMessage(t *testing.T) {
	dir := shortDir(t)
	sock, stop := runCore(t, Config{Dir: dir})
	c, _, task := dispatchOne(t, sock)
	second := step(t, c, task)
	require.Equal(t, "done", show(c.do(pause(task))))
	require.Equal(t, "done", show(c.do(protocol.Send{ID: uuid.NewV7(), Session: second, Text: "go"})))
	require.Equal(t, "done", show(c.do(pause(task))))
	es := finalLog(t, dir, stop)
	require.Equal(t, "TaskPaused Paused Paused Sent TaskPaused Paused", kinds(es[len(es)-6:]))
	assert.Equal(t, second, *es[len(es)-1].Session)
}

func TestPauseTask_refused(t *testing.T) {
	dir := shortDir(t)
	old, task, v := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	e := dispatched(v, task)
	body, _ := e.Body.(protocol.Dispatched)
	body.Task = &task
	e.Body = body
	seed(t, dir, dispatched(v, old), e)
	sock, stop := runCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	servo(t, sock, v, resume{old: true, live: []uuid.UUID{old, task}})
	assert.Equal(t, "refused: the task does not exist", show(c.do(pause(uuid.NewV7()))))
	assert.Equal(t, "refused: the task is from an older build", show(c.do(pause(old))))
	assert.Equal(t, "refused: update the Servo", show(c.do(pause(task))))
	assert.NotContains(t, kinds(finalLog(t, dir, stop)), "Paused")
}

func TestContinueTask(t *testing.T) {
	dir := shortDir(t)
	sock, stop := runCore(t, Config{Dir: dir})
	c, sv, task := dispatchOne(t, sock)
	on := protocol.ContinueTask{ID: uuid.NewV7(), Task: task}
	early := protocol.ContinueTask{ID: uuid.NewV7(), Task: task}
	require.Equal(t, "done", show(c.do(early)), "a task that is not paused")
	sv.next() // the paused tasks
	require.Equal(t, "done", show(c.do(pause(task))))
	require.Equal(t, "alreadyDone", show(c.do(early)), "a resend, which ends no later pause")
	sv.next() // the paused tasks
	sv.next() // the pause
	require.Equal(t, "done", show(c.do(on)))
	require.Equal(t, "alreadyDone", show(c.do(on)), "a resend")
	assert.Equal(t, protocol.PausedTasks{Tasks: []uuid.UUID{}}, sv.next())
	m, ok := sv.next().(protocol.Continue)
	require.True(t, ok)
	assert.Equal(t, task, m.Session)
	es := finalLog(t, dir, stop)
	assert.Equal(t, "TaskContinued Continued", kinds(es[len(es)-2:]))
}

func TestPauseTask_waitsForTheServo(t *testing.T) {
	dir := shortDir(t)
	sock, _ := runCore(t, Config{Dir: dir})
	v := uuid.NewV7()
	c, sv, task := dispatchOn(t, sock, v)
	sv.conn.Close()
	for e := c.next(); protocol.Name(e.(protocol.LogEntry).Body) != "ServoLost"; {
		e = c.next()
	}
	require.Equal(t, "done", show(c.do(pause(task))))
	sv, w := servo(t, sock, v, resume{live: []uuid.UUID{task}, last: 1})
	require.NotNil(t, w.PausedSessions)
	require.NotNil(t, w.PausedTasks)
	assert.Equal(t, []uuid.UUID{task}, *w.PausedSessions)
	assert.Equal(t, []uuid.UUID{task}, *w.PausedTasks)
	m, ok := sv.next().(protocol.Pause)
	require.True(t, ok)
	assert.Equal(t, task, m.Session)
}

func TestStore_addAll(t *testing.T) {
	st := newStore(t)
	s := uuid.NewV7()
	e := protocol.LogEntry{At: 1, Session: &s, Body: protocol.Paused{Command: uuid.NewV7()}}
	_, err := st.addAll([]protocol.LogEntry{{At: 1, Session: &s, Body: protocol.TaskPaused{Command: uuid.NewV7()}}, e, e})
	require.Error(t, err, "the second copy has the command of the first")
	last, err := st.last()
	require.NoError(t, err)
	assert.Zero(t, last, "a whole pause or none")
}
