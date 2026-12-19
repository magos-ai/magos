package servo

import (
	"os"
	"path/filepath"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// openTestStore opens the store of dir, and closes it when the test ends.
func openTestStore(t *testing.T, dir string) *servoStore {
	t.Helper()
	st, err := openServoStore(dir)
	require.NoError(t, err)
	t.Cleanup(func() { st.Close() })
	return st
}

// loaded gives what the store holds.
func loaded(t *testing.T, st *servoStore) saved {
	t.Helper()
	sv, err := st.load()
	require.NoError(t, err)
	return sv
}

// sampleRun gives a run with each field set: a question with its reply, an
// open question, and the prompt as a text. Its slices are not nil, as a load
// gives them.
func sampleRun() run {
	sid := uuid.NewV7()
	start := protocol.Start{ID: uuid.NewV7(), Session: sid, Harness: "claude", Prompt: "Fix the bug."}
	ask := func(text string) protocol.Question {
		return protocol.Question{
			ID: uuid.NewV7(), Header: "Pick", Text: text, Form: protocol.FreeText{},
			Attachments: []protocol.Attachment{}, CallID: new("call-1"),
		}
	}
	answered, open := ask("Which file?"), ask("Which branch?")
	reply := protocol.Reply{ID: uuid.NewV7(), Session: sid, Question: answered.ID, Options: []int64{}, Text: new("main.go")}
	return run{
		start: start, hid: sid.String(),
		state: runState{
			Own:   true,
			Asked: []askedEntry{{Question: answered, Reply: &reply, Wrote: true, Order: 1}, {Question: open, Waits: true}},
			Texts: []keptText{{ID: start.ID, Text: start.Prompt, Wrote: true}},
			Step:  2,
			Order: 1,
		},
		pid: 4242, since: "1766000000.123456", quick: 1, resume: 1766000000123,
	}
}

// An event and the row of its run stay after a reopen, with last.
func TestStoreKeepsAnEventAndItsRun(t *testing.T) {
	dir := t.TempDir()
	st := openTestStore(t, dir)
	r := sampleRun()
	ev := protocol.Event{Seq: 7, Session: r.start.Session, At: 1766000000000, Body: protocol.Taken{Command: r.start.ID}}
	require.NoError(t, st.numbered(ev, &r))
	require.NoError(t, st.Close())

	sv := loaded(t, openTestStore(t, dir))
	assert.EqualValues(t, 7, sv.last, "last")
	assert.Equal(t, []protocol.Event{ev}, sv.queue, "the queue")
	assert.Equal(t, []run{r}, sv.runs, "the runs")
	assert.Equal(t, uuid.Nil(), sv.core, "the core before a welcome")
}

// An Ended deletes the row of its run in the transaction of the event.
func TestStoreEndedDeletesTheRun(t *testing.T) {
	st := openTestStore(t, t.TempDir())
	r := sampleRun()
	sid := r.start.Session
	require.NoError(t, st.numbered(protocol.Event{Seq: 1, Session: sid, Body: protocol.Taken{Command: r.start.ID}}, &r))
	require.Len(t, loaded(t, st).runs, 1, "the runs after the taken")
	require.NoError(t, st.numbered(protocol.Event{Seq: 2, Session: sid, Body: protocol.Ended{Outcome: protocol.EndingDone}}, &r))

	sv := loaded(t, st)
	assert.Empty(t, sv.runs, "the runs after the ended")
	assert.Len(t, sv.queue, 2, "the queue keeps the ended")
	assert.EqualValues(t, 2, sv.last, "last")
}

// An ack of 2 of 3 events keeps the third, and last stays.
func TestStoreDropTo(t *testing.T) {
	st := openTestStore(t, t.TempDir())
	sid := uuid.NewV7()
	events := make([]protocol.Event, 3)
	for i := range events {
		events[i] = protocol.Event{Seq: int64(i + 1), Session: sid, Body: protocol.AgentText{Text: "a"}}
		require.NoError(t, st.numbered(events[i], nil))
	}
	require.NoError(t, st.dropTo(2))

	sv := loaded(t, st)
	assert.Equal(t, events[2:], sv.queue, "the queue")
	assert.EqualValues(t, 3, sv.last, "last")
}

// A reset deletes the runs and the queue, sets last to 0, and keeps the id
// of the new core.
func TestStoreReset(t *testing.T) {
	st := openTestStore(t, t.TempDir())
	r := sampleRun()
	require.NoError(t, st.saveRun(r))
	require.NoError(t, st.numbered(protocol.Event{Seq: 1, Session: uuid.NewV7(), Body: protocol.AgentText{Text: "a"}}, nil))
	first, second := uuid.NewV7(), uuid.NewV7()
	require.NoError(t, st.welcomed(first))
	sv := loaded(t, st)
	require.Equal(t, []run{r}, sv.runs, "the runs before the reset")
	require.Len(t, sv.queue, 1, "the queue before the reset")
	require.Equal(t, first, sv.core, "the core before the reset")

	require.NoError(t, st.reset(second))
	sv = loaded(t, st)
	assert.Empty(t, sv.runs, "the runs")
	assert.Empty(t, sv.queue, "the queue")
	assert.Zero(t, sv.last, "last")
	assert.Equal(t, second, sv.core, "the core")
}

// servo.db and its -wal and -shm files have the mode 0600 (ADR 0015).
func TestStoreFilesArePrivate(t *testing.T) {
	dir := t.TempDir()
	st := openTestStore(t, dir)
	require.NoError(t, st.numbered(protocol.Event{Seq: 1, Session: uuid.NewV7(), Body: protocol.AgentText{Text: "a"}}, nil))
	for _, name := range []string{"servo.db", "servo.db-wal", "servo.db-shm"} {
		fi, err := os.Stat(filepath.Join(dir, name))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm(), "the mode of %s", name)
	}
}
