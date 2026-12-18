package servo

import (
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"path/filepath"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
	"github.com/magos-ai/magos/apps/magos/internal/sqlite"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// servoStore keeps the state of the Servo in servo.db: the events that the
// core has not acked, the runs, last, and the id of the core. Each write is
// one transaction. The Servo holds s.mu around each call, so the calls never
// interleave; the store needs no lock of its own, as it has one connection.
type servoStore struct {
	db *sql.DB
}

// saved is what servo.db holds.
type saved struct {
	last  int64
	core  uuid.UUID // the id of the core, and uuid.Nil() before the first welcome
	queue []protocol.Event
	runs  []run
}

// runRow is the JSON of a run in the column run of the table runs.
type runRow struct {
	Start  protocol.Start `json:"start"`
	Hid    string         `json:"hid"`
	State  runState       `json:"state"`
	Pid    int            `json:"pid"`
	Since  string         `json:"since"`
	Quick  int            `json:"quick"`
	Resume int64          `json:"resume"`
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
	return sv, nil
}

// numbered stores ev in the queue and sets last to its number. When r is not
// nil, the same transaction writes the row of r, or deletes it when ev is an
// Ended.
func (st *servoStore) numbered(ev protocol.Event, r *run) error {
	line, err := protocol.Marshal(ev)
	if err != nil {
		return fmt.Errorf("encode event %d: %w", ev.Seq, err)
	}
	stmts := []statement{
		{`INSERT INTO queue (seq, event) VALUES (?, ?)`, []any{ev.Seq, string(line)}},
		{`UPDATE numbers SET last = ?`, []any{ev.Seq}},
	}
	if r != nil {
		put := statement{`DELETE FROM runs WHERE session = ?`, []any{ev.Session.String()}}
		if _, end := ev.Body.(protocol.Ended); !end {
			put, err = putRun(ev.Session, r)
			if err != nil {
				return err
			}
		}
		stmts = append(stmts, put)
	}
	return st.write(fmt.Sprintf("store event %d", ev.Seq), stmts...)
}

// saveRun writes the row of r, with no event.
func (st *servoStore) saveRun(r run) error {
	put, err := putRun(r.start.Session, &r)
	if err != nil {
		return err
	}
	return st.write("store the run "+r.start.Session.String(), put)
}

// dropTo deletes the events up to seq from the queue.
func (st *servoStore) dropTo(seq int64) error {
	return st.write(fmt.Sprintf("drop the events up to %d", seq), statement{`DELETE FROM queue WHERE seq <= ?`, []any{seq}})
}

// welcomed keeps core as the id of the core.
func (st *servoStore) welcomed(core uuid.UUID) error {
	return st.write("store the core "+core.String(), statement{`UPDATE numbers SET core = ?`, []any{core.String()}})
}

// reset deletes the runs and the queue, sets last to 0, and keeps core as
// the id of the core.
func (st *servoStore) reset(core uuid.UUID) error {
	return st.write("drop the runs and the queue for the core "+core.String(),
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

// putRun gives the statement that writes the row of r for the session sid.
func putRun(sid uuid.UUID, r *run) (statement, error) {
	b, err := protocol.Marshal(runRow{
		Start: r.start, Hid: r.hid, State: r.state, Pid: r.pid, Since: r.since, Quick: r.quick, Resume: r.resume,
	})
	if err != nil {
		return statement{}, fmt.Errorf("encode the run %v: %w", sid, err)
	}
	return statement{
		`INSERT INTO runs (session, run) VALUES (?, ?) ON CONFLICT (session) DO UPDATE SET run = excluded.run`,
		[]any{sid.String(), string(b)},
	}, nil
}

func (rr *runRow) toRun() run {
	return run{start: rr.Start, hid: rr.Hid, state: rr.State, pid: rr.Pid, since: rr.Since, quick: rr.Quick, resume: rr.Resume}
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
