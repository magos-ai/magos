package core

import (
	"bytes"
	"database/sql"
	"embed"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"uuid"

	"github.com/jmoiron/sqlx"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
	"github.com/magos-ai/magos/apps/magos/internal/sqlite"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// store keeps the data of the core in SQLite: the log, and the workspaces, the
// projects and the grants. It is the only code that touches the database. The
// caller holds one mutex around its calls that must not interleave; the store
// needs none of its own, as it has one connection.
type store struct {
	db *sqlx.DB
	id uuid.UUID
}

// logRow is a row of the table log, with the columns that an entry needs.
type logRow struct {
	Seq     int64      `db:"seq"`
	At      int64      `db:"at"`
	Servo   *uuid.UUID `db:"servo"`
	Session *uuid.UUID `db:"session"`
	Body    string     `db:"body"`
}

func (r logRow) toDomain() (protocol.LogEntry, error) {
	e := protocol.LogEntry{Seq: r.Seq, At: r.At, Servo: r.Servo, Session: r.Session}
	if err := protocol.Unmarshal([]byte(r.Body), &e.Body); err != nil {
		return e, fmt.Errorf("decode entry %d: %w", r.Seq, err)
	}
	return e, nil
}

// openStore opens <dir>/core.db, runs the migrations, and reads the core's
// id, or makes it at the first open.
func openStore(dir string) (*store, error) {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return nil, fmt.Errorf("read the migrations: %w", err)
	}
	db, err := sqlite.Open(filepath.Join(dir, "core.db"), sub)
	if err != nil {
		return nil, err
	}
	s := &store{db: sqlx.NewDb(db, "sqlite")}
	err = s.init()
	if err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *store) init() error {
	err := s.db.Get(&s.id, `SELECT id FROM core`)
	if errors.Is(err, sql.ErrNoRows) {
		s.id = uuid.NewV7()
		_, err = s.db.Exec(`INSERT INTO core (id) VALUES (?)`, s.id)
		if err != nil {
			return fmt.Errorf("store the id of the core: %w", err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the id of the core: %w", err)
	}
	return nil
}

func (s *store) Close() error {
	if err := s.db.Close(); err != nil {
		return fmt.Errorf("close core.db: %w", err)
	}
	return nil
}

func (s *store) coreID() uuid.UUID { return s.id }

// errTooLong means that the body of an entry is longer than
// protocol.MaxBodyBytes as JSON, so that the entry does not fit in a line.
var errTooLong = errors.New("the body is longer than protocol.MaxBodyBytes as JSON")

// errUnreadable means that the body of an entry does not encode, or does not
// decode back as an EventBody, as a question with a form of a kind that the
// core does not know.
var errUnreadable = errors.New("the core cannot read the body back")

// add is addEvent with no report. It returns false when a unique index drops
// the entry.
func (s *store) add(e protocol.LogEntry, servoSeq int64) (protocol.LogEntry, bool, error) {
	es, err := s.addEvent(e, servoSeq, nil)
	if err != nil || len(es) == 0 {
		return e, false, err
	}
	return es[0], true, nil
}

// addEvent stores e with a new seq, and with it the report of the core on e, if
// there is one, in one transaction, and returns the stored entries. servoSeq is
// the Servo's number of an event, and 0 for an entry of the core. It returns no
// entry, with no error, when a unique index drops e, and then it stores no
// report. For an event of a Servo, it raises acked of that Servo, also when the
// entry is a copy. It stores only a body that after can give back in a line:
// else it returns errTooLong or errUnreadable, and stores nothing.
func (s *store) addEvent(e protocol.LogEntry, servoSeq int64, report []protocol.LogEntry) ([]protocol.LogEntry, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("add an entry: %w", err)
	}
	defer tx.Rollback()
	var out []protocol.LogEntry
	stored, added, err := insertEntry(tx, e, servoSeq)
	if err != nil {
		return nil, err
	}
	if added {
		out = append(out, stored)
		for _, r := range report {
			if stored, added, err = insertEntry(tx, r, 0); err != nil {
				return nil, err
			}
			if !added {
				return nil, errors.New("add the report of an event: a unique index of the log dropped it")
			}
			out = append(out, stored)
		}
	}
	if servoSeq > 0 && e.Servo != nil {
		err = raiseAcked(tx, *e.Servo, servoSeq)
		if err != nil {
			return nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("add an entry: %w", err)
	}
	return out, nil
}

// addAll stores the entries of one command of the core, each with a new seq,
// in one transaction, and returns them. An entry that a unique index drops is
// an error, and then the log takes none of them.
func (s *store) addAll(es []protocol.LogEntry) ([]protocol.LogEntry, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("add entries: %w", err)
	}
	defer tx.Rollback()
	out := make([]protocol.LogEntry, len(es))
	for i, e := range es {
		var added bool
		if out[i], added, err = insertEntry(tx, e, 0); err != nil {
			return nil, err
		}
		if !added {
			return nil, fmt.Errorf("add entry %d of %d: a unique index of the log dropped it", i+1, len(es))
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("add entries: %w", err)
	}
	return out, nil
}

// insertEntry inserts e in tx, and returns it with its seq, or false when a
// unique index drops it. servoSeq is as in addEvent.
func insertEntry(tx *sql.Tx, e protocol.LogEntry, servoSeq int64) (protocol.LogEntry, bool, error) {
	body, err := protocol.MarshalBody(e.Body)
	if err != nil {
		return e, false, fmt.Errorf("%w: %w", errUnreadable, err)
	}
	if len(body) > protocol.MaxBodyBytes {
		return e, false, errTooLong
	}
	kind, err := kindOf(body)
	if err != nil {
		return e, false, err
	}
	command, question := commandOf(e.Body)
	var seqArg any
	if servoSeq > 0 {
		seqArg = servoSeq
	}
	res, err := tx.Exec(`INSERT INTO log
		(at, servo, session, kind, body, servo_seq, command, question)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		e.At, e.Servo, e.Session, kind, string(body),
		seqArg, command, question)
	if err != nil {
		return e, false, fmt.Errorf("add an entry: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return e, false, fmt.Errorf("add an entry: %w", err)
	}
	if n == 0 {
		return e, false, nil
	}
	if e.Seq, err = res.LastInsertId(); err != nil {
		return e, false, fmt.Errorf("add an entry: %w", err)
	}
	return e, true, nil
}

// commandOf gives the command that a body of the core records, and the question
// of an answer: nil for none.
func commandOf(body protocol.EventBody) (command, question *uuid.UUID) {
	switch b := body.(type) {
	case protocol.Dispatched:
		return &b.Command, nil
	case protocol.Sent:
		return &b.Command, nil
	case protocol.CancelRequested:
		return &b.Command, nil
	case protocol.TaskPaused:
		return &b.Command, nil
	case protocol.TaskContinued:
		return &b.Command, nil
	case protocol.Paused:
		return &b.Command, nil
	case protocol.Continued:
		return &b.Command, nil
	case protocol.TaskNamed:
		return &b.Command, nil
	case protocol.Answered:
		return &b.Command, &b.Question
	}
	return nil, nil
}

// kindOf gives the kind of a body. Marshal writes the tag of a union first, so
// the kind is the third token of the body: {, the name kind and the tag. A
// body that does not start with these three tokens gives errUnreadable.
func kindOf(body []byte) (string, error) {
	dec := jsontext.NewDecoder(bytes.NewReader(body))
	var toks [3]jsontext.Token
	for i := range toks {
		tok, err := dec.ReadToken()
		if err != nil {
			return "", fmt.Errorf("%w: %w", errUnreadable, err)
		}
		// The next read voids tok, and its clone stays.
		toks[i] = tok.Clone()
	}
	if toks[0].Kind() != '{' || toks[1].String() != "kind" || toks[2].Kind() != '"' {
		return "", fmt.Errorf("%w: its first member is not its kind", errUnreadable)
	}
	return toks[2].String(), nil
}

func raiseAcked(tx *sql.Tx, servo uuid.UUID, seq int64) error {
	_, err := tx.Exec(`INSERT INTO servos (id, acked) VALUES (?, ?)
		ON CONFLICT (id) DO UPDATE SET acked = MAX(acked, excluded.acked)`,
		servo, seq)
	if err != nil {
		return fmt.Errorf("raise the acked number of Servo %v: %w", servo, err)
	}
	return nil
}

// after returns up to limit entries with a seq above seq, in order.
func (s *store) after(seq int64, limit int) ([]protocol.LogEntry, error) {
	return s.readEntries(`SELECT seq, at, servo, session, body FROM log
		WHERE seq > ? ORDER BY seq LIMIT ?`, seq, limit)
}

// readEntries reads the rows of a query of the columns seq, at, servo, session
// and body.
func (s *store) readEntries(query string, args ...any) ([]protocol.LogEntry, error) {
	var rows []logRow
	if err := s.db.Select(&rows, query, args...); err != nil {
		return nil, fmt.Errorf("read the entries of the log: %w", err)
	}
	var out []protocol.LogEntry
	for _, r := range rows {
		e, err := r.toDomain()
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

// last returns the highest seq, and 0 for an empty log.
func (s *store) last() (int64, error) {
	var n int64
	if err := s.db.Get(&n, `SELECT COALESCE(MAX(seq), 0) FROM log`); err != nil {
		return 0, fmt.Errorf("read the last seq: %w", err)
	}
	return n, nil
}

// markAcked records an event that the core refuses or skips, and so does not
// store.
func (s *store) markAcked(servo uuid.UUID, seq int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("mark %d of Servo %v: %w", seq, servo, err)
	}
	defer tx.Rollback()
	if err := raiseAcked(tx, servo, seq); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("mark %d of Servo %v: %w", seq, servo, err)
	}
	return nil
}

// servoAcked is the highest number of that Servo that the core stored,
// refused or skipped, and 0 for none.
func (s *store) servoAcked(servo uuid.UUID) (int64, error) {
	var n int64
	err := s.db.Get(&n, `SELECT acked FROM servos WHERE id = ?`, servo)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read the acked number of Servo %v: %w", servo, err)
	}
	return n, nil
}

func (s *store) byCommand(id uuid.UUID) (protocol.LogEntry, bool, error) {
	var r logRow
	err := s.db.Get(&r, `SELECT seq, at, servo, session, body FROM log WHERE command = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return protocol.LogEntry{}, false, nil
	}
	if err != nil {
		return protocol.LogEntry{}, false, fmt.Errorf("read the entry of command %v: %w", id, err)
	}
	e, err := r.toDomain()
	return e, err == nil, err
}

func (s *store) answered(question uuid.UUID) (bool, error) {
	var ok bool
	if err := s.db.Get(&ok, `SELECT EXISTS (SELECT 1 FROM log WHERE question = ?)`, question); err != nil {
		return false, fmt.Errorf("read the answers of question %v: %w", question, err)
	}
	return ok, nil
}
