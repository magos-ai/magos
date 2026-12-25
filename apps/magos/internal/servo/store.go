package servo

import (
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
	"github.com/magos-ai/magos/apps/magos/internal/sqlite"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// servoStore keeps the state of the Servo in servo.db: the events that the
// core has not acked, the runs and their facts, last, and the id of the core.
// Each write is one transaction. The Servo holds s.mu around each call, so the
// calls never interleave; the store needs no lock of its own, as it has one
// connection.
type servoStore struct {
	db *sql.DB
}

// saved is what servo.db holds.
type saved struct {
	last    int64
	core    uuid.UUID // the id of the core, and uuid.Nil() before the first welcome
	queue   []protocol.Event
	runs    []run // each with the state that its facts give
	factSeq int64 // the highest seq of a fact, and 0 with none
}

// runRow is the JSON of a run in the column run of the table runs.
type runRow struct {
	Start  protocol.Start `json:"start"`
	Hid    string         `json:"hid"`
	Own    bool           `json:"own"`
	Step   int            `json:"step"`
	Pid    int            `json:"pid"`
	Since  string         `json:"since"`
	Quick  int            `json:"quick"`
	Resume int64          `json:"resume"`
	Paused bool           `json:"paused,omitzero"`
}

// storedFact is a fact with its seq in the table facts.
type storedFact struct {
	seq  int64
	fact fact
}

// runWrite is what one write changes of the run of the session sid, in this
// order: the row, the delete of the row with its facts, the new facts, and the
// trim of the old facts.
type runWrite struct {
	sid   uuid.UUID
	row   *run       // the row to write, and nil to keep the row
	end   bool       // delete the row, and its facts with it
	task  *uuid.UUID // at an end: the task of the session, nil for a run of an older build
	at    int64      // at an end: the time of it, in Unix ms
	facts []storedFact
	trim  int64   // delete each fact below this seq that keep does not hold, and 0 for no trim
	keep  []int64 // the seqs of the facts that the trim keeps
}

// statement is one statement of a write, with its arguments.
type statement struct {
	query string
	args  []any
}

// openServoStore opens <dir>/servo.db, and makes it at the first open.
func openServoStore(dir string) (*servoStore, error) {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return nil, fmt.Errorf("read the migrations: %w", err)
	}
	db, err := sqlite.Open(filepath.Join(dir, "servo.db"), sub)
	if err != nil {
		return nil, err
	}
	return &servoStore{db: db}, nil
}

// load gives what servo.db holds: the queue in the order of its numbers.
func (st *servoStore) load() (saved, error) {
	var sv saved
	var core sql.NullString
	err := st.db.QueryRow(`SELECT last, core FROM numbers`).Scan(&sv.last, &core)
	if err != nil {
		return sv, fmt.Errorf("read last of servo.db: %w", err)
	}
	if core.Valid {
		if sv.core, err = uuid.Parse(core.String); err != nil {
			return sv, fmt.Errorf("read the core of servo.db: %w", err)
		}
	}
	sv.queue, err = rowsOf[protocol.Event](st.db, "the queue", `SELECT event FROM queue ORDER BY seq`)
	if err != nil {
		return sv, err
	}
	rows, err := rowsOf[runRow](st.db, "the runs", `SELECT run FROM runs`)
	if err != nil {
		return sv, err
	}
	for i := range rows {
		sv.runs = append(sv.runs, rows[i].toRun())
	}
	sv.factSeq, err = st.foldFacts(sv.runs)
	return sv, err
}

// foldFacts applies each fact of servo.db to the state of its run in runs, in
// the order of their seqs, and gives the highest seq. A fact that this build
// cannot apply is an error.
func (st *servoStore) foldFacts(runs []run) (int64, error) {
	bySession := make(map[string]*factState, len(runs))
	for i := range runs {
		bySession[runs[i].start.Session.String()] = &runs[i].state
	}
	rows, err := st.db.Query(`SELECT seq, session, fact FROM facts ORDER BY seq`)
	if err != nil {
		return 0, fmt.Errorf("read the facts of servo.db: %w", err)
	}
	defer rows.Close()
	var last int64
	for rows.Next() {
		var session, text string
		if err = rows.Scan(&last, &session, &text); err != nil {
			return 0, fmt.Errorf("read the facts of servo.db: %w", err)
		}
		var f fact
		if err = protocol.Unmarshal([]byte(text), &f); err != nil {
			return 0, fmt.Errorf("read the fact %d of servo.db: %w", last, err)
		}
		if !f.known() {
			return 0, fmt.Errorf("read the facts of servo.db: this build does not read the fact %d of kind %q", last, f.Kind)
		}
		if state := bySession[session]; state != nil {
			state.apply(last, f)
		}
	}
	if err = rows.Err(); err != nil {
		return 0, fmt.Errorf("read the facts of servo.db: %w", err)
	}
	return last, nil
}

// numbered stores ev in the queue and sets last to its number. When rw is not
// nil, the same transaction makes the write of the run that rw gives.
func (st *servoStore) numbered(ev protocol.Event, rw *runWrite) error {
	line, err := protocol.Marshal(ev)
	if err != nil {
		return fmt.Errorf("encode event %d: %w", ev.Seq, err)
	}
	stmts := []statement{
		{`INSERT INTO queue (seq, event) VALUES (?, ?)`, []any{ev.Seq, string(line)}},
		{`UPDATE numbers SET last = ?`, []any{ev.Seq}},
	}
	if rw != nil {
		var more []statement
		more, err = rw.statements()
		if err != nil {
			return err
		}
		stmts = append(stmts, more...)
	}
	return st.write(fmt.Sprintf("store event %d", ev.Seq), stmts...)
}

// saveRun makes the write of the run that rw gives, with no event.
func (st *servoStore) saveRun(rw runWrite) error {
	stmts, err := rw.statements()
	if err != nil {
		return err
	}
	return st.write("store the run "+rw.sid.String(), stmts...)
}

// dropTo deletes the events up to seq from the queue.
func (st *servoStore) dropTo(seq int64) error {
	return st.write(fmt.Sprintf("drop the events up to %d", seq), statement{`DELETE FROM queue WHERE seq <= ?`, []any{seq}})
}

// welcomed keeps core as the id of the core.
func (st *servoStore) welcomed(core uuid.UUID) error {
	return st.write("store the core "+core.String(), statement{`UPDATE numbers SET core = ?`, []any{core.String()}})
}

// reset deletes the runs with their facts and the queue, sets last to 0, and
// keeps core as the id of the core. The task of each run ends with it.
func (st *servoStore) reset(core uuid.UUID) error {
	return st.write("drop the runs and the queue for the core "+core.String(),
		statement{`UPDATE tasks SET ended = ? WHERE task IN (SELECT json_extract(run, '$.start.task') FROM runs)`,
			[]any{time.Now().UnixMilli()}},
		statement{`DELETE FROM runs`, nil},
		statement{`DELETE FROM queue`, nil},
		statement{`UPDATE numbers SET last = 0, core = ?`, []any{core.String()}},
	)
}

func (st *servoStore) Close() error {
	if err := st.db.Close(); err != nil {
		return fmt.Errorf("close servo.db: %w", err)
	}
	return nil
}

// write runs stmts in one transaction. what names the write in its error.
func (st *servoStore) write(what string, stmts ...statement) error {
	tx, err := st.db.Begin()
	if err != nil {
		return fmt.Errorf("%s in servo.db: %w", what, err)
	}
	defer tx.Rollback()
	for _, s := range stmts {
		if _, err = tx.Exec(s.query, s.args...); err != nil {
			return fmt.Errorf("%s in servo.db: %w", what, err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("%s in servo.db: %w", what, err)
	}
	return nil
}

// statements gives the statements of rw, in the order of runWrite. The trim
// is one statement.
func (rw *runWrite) statements() ([]statement, error) {
	sid := rw.sid.String()
	stmts := make([]statement, 0, len(rw.facts)+3)
	if r := rw.row; r != nil {
		b, err := protocol.Marshal(runRow{
			Start: r.start, Hid: r.hid, Own: r.own, Step: r.step, Pid: r.pid, Since: r.since, Quick: r.quick, Resume: r.resume,
			Paused: r.paused,
		})
		if err != nil {
			return nil, fmt.Errorf("encode the run %v: %w", rw.sid, err)
		}
		stmts = append(stmts, statement{
			`INSERT INTO runs (session, run) VALUES (?, ?) ON CONFLICT (session) DO UPDATE SET run = excluded.run`,
			[]any{sid, string(b)},
		})
	}
	if rw.end {
		stmts = append(stmts, statement{`DELETE FROM runs WHERE session = ?`, []any{sid}})
		if rw.task != nil {
			stmts = append(stmts, statement{`UPDATE tasks SET ended = ? WHERE task = ?`, []any{rw.at, rw.task.String()}})
		}
	}
	for _, f := range rw.facts {
		b, err := protocol.Marshal(f.fact)
		if err != nil {
			return nil, fmt.Errorf("encode the fact %d of the run %v: %w", f.seq, rw.sid, err)
		}
		stmts = append(stmts, statement{`INSERT INTO facts (seq, session, fact) VALUES (?, ?, ?)`, []any{f.seq, sid, string(b)}})
	}
	if rw.trim > 0 {
		// A list of numbers always encodes.
		keep, _ := protocol.Marshal(rw.keep)
		stmts = append(stmts, statement{
			`DELETE FROM facts WHERE session = ? AND seq < ? AND seq NOT IN (SELECT value FROM json_each(?))`,
			[]any{sid, rw.trim, string(keep)},
		})
	}
	return stmts, nil
}

func (rr *runRow) toRun() run {
	return run{start: rr.Start, hid: rr.Hid, own: rr.Own, step: rr.Step, pid: rr.Pid, since: rr.Since, quick: rr.Quick, resume: rr.Resume,
		paused: rr.Paused}
}

// rowsOf decodes the JSON of each row that query gives, in one column, in
// order. what names the rows in its error.
func rowsOf[T any](db *sql.DB, what, query string) ([]T, error) {
	rows, err := db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("read %s of servo.db: %w", what, err)
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		var text string
		if err = rows.Scan(&text); err != nil {
			return nil, fmt.Errorf("read %s of servo.db: %w", what, err)
		}
		var v T
		if err = protocol.Unmarshal([]byte(text), &v); err != nil {
			return nil, fmt.Errorf("read %s of servo.db: %w", what, err)
		}
		out = append(out, v)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read %s of servo.db: %w", what, err)
	}
	return out, nil
}
