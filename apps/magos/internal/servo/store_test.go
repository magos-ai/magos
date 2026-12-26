package servo

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
	"github.com/magos-ai/magos/apps/magos/internal/sqlite"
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

// sampleRun gives a run with each field of its row set, and no fact.
func sampleRun() run {
	sid := uuid.NewV7()
	start := protocol.Start{ID: uuid.NewV7(), Session: sid, Harness: "claude", Prompt: "Fix the bug."}
	return run{start: start, hid: sid.String(), own: true, step: 2, pid: 4242, since: "1766000000.123456", quick: 1, resume: 1766000000123}
}

// storedFacts gives facts as a write stores them: fact i gets the seq
// from+i.
func storedFacts(from int64, facts ...fact) []storedFact {
	out := make([]storedFact, len(facts))
	for i, f := range facts {
		out[i] = storedFact{seq: from + int64(i), fact: f}
	}
	return out
}

// factSeqs gives the seq of each row of the table facts, in order.
func factSeqs(t *testing.T, st *servoStore) []int64 {
	t.Helper()
	var seqs []int64
	require.NoError(t, st.db.Select(&seqs, `SELECT seq FROM facts ORDER BY seq`))
	return seqs
}

// An event and the row of its run stay after a reopen, with last.
func TestStoreKeepsAnEventAndItsRun(t *testing.T) {
	dir := t.TempDir()
	st := openTestStore(t, dir)
	r := sampleRun()
	ev := protocol.Event{Seq: 7, Session: r.start.Session, At: 1766000000000, Body: protocol.Taken{Command: r.start.ID}}
	require.NoError(t, st.numbered(ev, &runWrite{sid: r.start.Session, row: &r}))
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
	taken := protocol.Event{Seq: 1, Session: sid, Body: protocol.Taken{Command: r.start.ID}}
	require.NoError(t, st.numbered(taken, &runWrite{sid: sid, row: &r}))
	require.Len(t, loaded(t, st).runs, 1, "the runs after the taken")
	ended := protocol.Event{Seq: 2, Session: sid, Body: protocol.Ended{Outcome: protocol.EndingDone}}
	require.NoError(t, st.numbered(ended, &runWrite{sid: sid, end: true}))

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
	require.NoError(t, st.saveRun(runWrite{sid: r.start.Session, row: &r}))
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

// The facts of a write go in its transaction, and a load folds them into the
// state of their run, in the order of their seqs.
func TestFactsGoWithTheirWrite(t *testing.T) {
	dir := t.TempDir()
	st := openTestStore(t, dir)
	r := sampleRun()
	sid := r.start.Session
	q := factQuestion("c", "Q?")
	facts := []fact{
		{Kind: kindText, ID: r.start.ID, Text: r.start.Prompt},
		{Kind: kindWrote, IDs: []uuid.UUID{r.start.ID}},
		{Kind: kindQuestion, Question: &q, InTurn: true},
	}
	ev := protocol.Event{Seq: 1, Session: sid, Body: protocol.Taken{Command: r.start.ID}}
	require.NoError(t, st.numbered(ev, &runWrite{sid: sid, row: &r, facts: storedFacts(1, facts[:2]...)}))
	require.NoError(t, st.saveRun(runWrite{sid: sid, facts: storedFacts(3, facts[2])}))
	require.NoError(t, st.Close())

	sv := loaded(t, openTestStore(t, dir))
	assert.EqualValues(t, 3, sv.factSeq, "the highest seq of a fact")
	want := r
	want.state = *foldAll(facts)
	assert.Equal(t, []run{want}, sv.runs, "the runs")
}

// The trim at a turnEnded deletes each earlier fact of the run that keep does
// not hold, and keeps the turnEnded and the facts of another run.
func TestTrimKeepsWhatTheStateKeeps(t *testing.T) {
	st := openTestStore(t, t.TempDir())
	other := sampleRun()
	require.NoError(t, st.saveRun(runWrite{sid: other.start.Session, row: &other,
		facts: storedFacts(1, fact{Kind: kindText, ID: other.start.ID, Text: other.start.Prompt})}))
	r := sampleRun()
	sid := r.start.Session
	q := factQuestion("c", "Q?")
	s, s2 := uuid.NewV7(), uuid.NewV7()
	facts := storedFacts(2,
		fact{Kind: kindQuestion, Question: &q},
		fact{Kind: kindText, ID: s, Text: "S"},
		fact{Kind: kindWrote, IDs: []uuid.UUID{s}},
		fact{Kind: kindText, ID: s2, Text: "S2"},
		fact{Kind: kindTurnEnded},
	)
	require.NoError(t, st.saveRun(runWrite{sid: sid, row: &r, facts: facts, trim: 6, keep: []int64{2, 5}}))
	assert.Equal(t, []int64{1, 2, 5, 6}, factSeqs(t, st), "the seqs of the facts")
}

// An Ended deletes the facts of its run with its row.
func TestEndedDeletesTheFacts(t *testing.T) {
	st := openTestStore(t, t.TempDir())
	r := sampleRun()
	sid := r.start.Session
	facts := storedFacts(1, fact{Kind: kindText, ID: r.start.ID, Text: r.start.Prompt}, fact{Kind: kindActive})
	require.NoError(t, st.saveRun(runWrite{sid: sid, row: &r, facts: facts}))
	ended := protocol.Event{Seq: 1, Session: sid, Body: protocol.Ended{Outcome: protocol.EndingDone}}
	require.NoError(t, st.numbered(ended, &runWrite{sid: sid, end: true}))
	assert.Empty(t, factSeqs(t, st), "the facts")
}

// A reset deletes the facts of each run with the rows.
func TestResetDeletesTheFacts(t *testing.T) {
	st := openTestStore(t, t.TempDir())
	r := sampleRun()
	facts := storedFacts(1, fact{Kind: kindText, ID: r.start.ID, Text: r.start.Prompt}, fact{Kind: kindActive})
	require.NoError(t, st.saveRun(runWrite{sid: r.start.Session, row: &r, facts: facts}))
	require.NoError(t, st.reset(uuid.NewV7()))
	assert.Empty(t, factSeqs(t, st), "the facts")
}

// A fact of a kind that this build does not know refuses servo.db, as a later
// build can have written it.
func TestUnknownFactRefusesTheStore(t *testing.T) {
	st := openTestStore(t, t.TempDir())
	r := sampleRun()
	require.NoError(t, st.saveRun(runWrite{sid: r.start.Session, row: &r}))
	_, err := st.db.Exec(`INSERT INTO facts (seq, session, fact) VALUES (1, ?, '{"kind":"later"}')`, r.start.Session.String())
	require.NoError(t, err)
	_, err = st.load()
	require.ErrorContains(t, err, `this build does not read the fact 1 of kind "later"`)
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

// The schema refuses a run and a task with a NULL id.
func TestSchemaRefusesANullID(t *testing.T) {
	st := openTestStore(t, t.TempDir())
	for _, q := range []string{
		`INSERT INTO runs (session, run) VALUES (NULL, '{}')`,
		`INSERT INTO tasks (task, connector, repository, ended) VALUES (NULL, '', '', 1)`,
	} {
		_, err := st.db.Exec(q)
		assert.ErrorContains(t, err, "NOT NULL constraint failed", q)
	}
}

// A servo.db of version 2 keeps its rows, and the facts still go with their run.
func TestVersionTwoKeepsItsRows(t *testing.T) {
	dir := t.TempDir()
	old := fstest.MapFS{}
	for _, name := range []string{"0001_runs.sql", "0002_tasks.sql"} {
		text, err := migrationFiles.ReadFile("migrations/" + name)
		require.NoError(t, err)
		old[name] = &fstest.MapFile{Data: text}
	}
	db, err := sqlite.Open(filepath.Join(dir, "servo.db"), old)
	require.NoError(t, err)
	defer db.Close()
	sid, cmd, task, core := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	for _, s := range []statement{
		{`UPDATE numbers SET last = 4, core = ?`, []any{core.String()}},
		{`INSERT INTO runs (session, run) VALUES (?, ?)`, []any{sid.String(), `{"start":{"id":"` + cmd.String() + `","session":"` +
			sid.String() + `","harness":"claude","prompt":"p"},"hid":"h","own":true,"step":1,"pid":2,"since":"3","quick":0,"resume":0}`}},
		{`INSERT INTO facts (seq, session, fact) VALUES (9, ?, '{"kind":"active"}')`, []any{sid.String()}},
		{`INSERT INTO tasks (task, connector, repository, ended) VALUES (?, 'acme-git', 'acme/shop', 5)`, []any{task.String()}},
	} {
		_, err = db.Exec(s.query, s.args...)
		require.NoError(t, err, s.query)
	}
	require.NoError(t, db.Close())

	st := openTestStore(t, dir)
	sv := loaded(t, st)
	assert.EqualValues(t, 4, sv.last, "last")
	assert.Equal(t, core, sv.core, "the core")
	assert.EqualValues(t, 9, sv.factSeq, "the highest seq of a fact")
	require.Len(t, sv.runs, 1, "the runs")
	assert.Equal(t, sid, sv.runs[0].start.Session)
	rows, err := st.finished(5)
	require.NoError(t, err)
	assert.Equal(t, []taskRow{{Task: task, Connector: "acme-git", Repository: "acme/shop", Ended: 5}}, rows, "the finished tasks")
	require.NoError(t, st.saveRun(runWrite{sid: sid, end: true}))
	assert.Empty(t, factSeqs(t, st), "the facts after the end of the run")
}
