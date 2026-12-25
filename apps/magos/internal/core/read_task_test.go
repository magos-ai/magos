package core

import (
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// readTask asks for the entries of the task past after, and gives them with the
// result, which come between the entries of the stream.
func (p *peer) readTask(task uuid.UUID, after int64) ([]protocol.LogEntry, string) {
	p.t.Helper()
	m := protocol.ReadTask{ID: uuid.NewV7(), Task: task, After: after}
	p.send(m)
	var es []protocol.LogEntry
	for {
		switch got := p.next().(type) {
		case protocol.TaskEntry:
			require.Equal(p.t, m.ID, got.ID)
			es = append(es, got.Entry)
		case protocol.CommandResult:
			require.Equal(p.t, m.ID, got.ID)
			return es, show(got)
		}
	}
}

// taskOf is the entry of the core that starts session s of the task on Servo v.
func taskOf(v, s, task uuid.UUID) protocol.LogEntry {
	return protocol.LogEntry{At: 1, Servo: &v, Session: &s, Body: protocol.Dispatched{
		Command: uuid.NewV7(), Servo: v, Harness: "script", Prompt: "[]", Task: &task,
	}}
}

func TestReadTask(t *testing.T) {
	dir := shortDir(t)
	v, task, second, other, old := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	text := func(s uuid.UUID) protocol.LogEntry { return entryOf(v, s, protocol.AgentText{Text: "t"}) }
	seed(t, dir, taskOf(v, task, task), taskOf(v, other, other), taskOf(v, second, task), text(second), text(other),
		text(task), dispatched(v, old), text(old))
	sock, _ := runCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	for _, row := range []struct {
		name  string
		task  uuid.UUID
		after int64
		want  []int64
		show  string
	}{
		{"both steps", task, 0, []int64{1, 3, 4, 6}, "done"},
		{"past a number", task, 3, []int64{4, 6}, "done"},
		{"past the last", task, 6, nil, "done"},
		{"a session of an older build", old, 0, []int64{7, 8}, "done"},
		{"no such task", uuid.NewV7(), 0, nil, "refused: the task does not exist"},
		{"a later step", second, 0, nil, "refused: the task does not exist"},
	} {
		t.Run(row.name, func(t *testing.T) {
			es, got := c.readTask(row.task, row.after)
			assert.Equal(t, row.show, got)
			var seqs []int64
			for _, e := range es {
				seqs = append(seqs, e.Seq)
			}
			assert.Equal(t, row.want, seqs)
		})
	}
}

func TestReadTask_endsAtItsRequest(t *testing.T) {
	dir := shortDir(t)
	v, task := uuid.NewV7(), uuid.NewV7()
	es := make([]protocol.LogEntry, 0, 1200)
	es = append(es, taskOf(v, task, task))
	for range 1199 {
		es = append(es, entryOf(v, task, protocol.AgentText{Text: "t"}))
	}
	st, err := openStore(dir)
	require.NoError(t, err)
	_, err = st.addAll(es)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	sock, _ := runCore(t, Config{Dir: dir})
	c, _ := client(t, sock, &protocol.Cursor{Core: uuid.NewV7()})
	m := protocol.ReadTask{ID: uuid.NewV7(), Task: task}
	c.send(m)
	// The first entry says that the core took the request. The rest of the
	// answer waits for the client, and an entry comes meanwhile.
	n, late := 0, false
	for n == 0 {
		if _, ok := c.next().(protocol.TaskEntry); ok {
			n++
		}
	}
	sv, _ := servo(t, sock, v, resume{live: []uuid.UUID{task}})
	sv.event(1, task, protocol.AgentText{Text: "late"})
	for done := false; !done || !late; {
		switch got := c.next().(type) {
		case protocol.TaskEntry:
			n++
			assert.LessOrEqual(t, got.Entry.Seq, int64(1201), "the log at the request: 1,200 and a servoLost")
		case protocol.CommandResult:
			assert.Equal(t, protocol.OutcomeDone, got.Outcome)
			done = true
		case protocol.LogEntry:
			b, ok := got.Body.(protocol.AgentText)
			late = late || ok && b.Text == "late"
		}
	}
	assert.Equal(t, 1200, n)
}
