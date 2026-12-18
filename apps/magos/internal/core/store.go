package core

import (
	"bytes"
	"database/sql"
	"embed"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"uuid"

	_ "modernc.org/sqlite"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// store keeps the data of the core in SQLite: the log, and the workspaces, the
// projects and the grants. It is the only code that touches the database. The
// caller holds one mutex around its calls that must not interleave; the store
// needs none of its own, as it has one connection.
type store struct {
	db *sql.DB
	id uuid.UUID
}

// openStore opens <dir>/core.db, runs the migrations, and reads the core's
// id, or makes it at the first open.
func openStore(dir string) (*store, error) {
	// The pragmas are in the DSN, so each new connection gets them.
	dsn := "file:" + filepath.Join(dir, "core.db") +
		"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open core.db: %w", err)
	}
	// One connection: a query made while rows or a transaction are open
	// waits for good, so each method closes its rows before the next query.
	db.SetMaxOpenConns(1)
	s := &store{db: db}
	err = s.init()
	if err != nil {
		db.Close()
		return nil, err
	}
	// SQLite makes core.db with the mode 0644, as an older magos left it, and
	// gives core.db-wal and core.db-shm the mode of core.db.
	for _, name := range []string{"core.db", "core.db-wal", "core.db-shm"} {
		err = os.Chmod(filepath.Join(dir, name), 0o600)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			db.Close()
			return nil, fmt.Errorf("make %s private: %w", name, err)
		}
	}
	return s, nil
}

func (s *store) init() error {
	if err := s.migrate(); err != nil {
		return err
	}
	var id string
	err := s.db.QueryRow(`SELECT id FROM core`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		s.id = uuid.NewV7()
		_, err = s.db.Exec(`INSERT INTO core (id) VALUES (?)`, s.id.String())
		if err != nil {
			return fmt.Errorf("store the id of the core: %w", err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the id of the core: %w", err)
	}
	if s.id, err = uuid.Parse(id); err != nil {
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

func migrationNames() ([]string, error) {
	files, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return nil, fmt.Errorf("read the migrations: %w", err)
	}
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = f.Name()
	}
	return names, nil
}

// checkNumbers checks that the names are NNNN_name.sql, and that their
// numbers run from 0001 with no gap and no copy. ReadDir sorts the names.
func checkNumbers(names []string) error {
	names = slices.Sorted(slices.Values(names))
	for i, name := range names {
		num, _, _ := strings.Cut(name, "_")
		n, err := strconv.Atoi(num)
		if err != nil || len(num) != 4 {
			return fmt.Errorf("migration %q: the name must start with a number of four digits", name)
		}
		if want := i + 1; n != want {
			return fmt.Errorf("migration %q: want number %04d: the numbers run from 0001 with no gap and no copy", name, want)
		}
	}
	return nil
}

func (s *store) migrate() error {
	names, err := migrationNames()
	if err != nil {
		return err
	}
	if err := checkNumbers(names); err != nil {
		return err
	}
	var have int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&have); err != nil {
		return fmt.Errorf("read the version of core.db: %w", err)
	}
	if have > len(names) {
		return fmt.Errorf("core.db is version %d, and this magos knows %d: run a newer magos", have, len(names))
	}
	for i := have; i < len(names); i++ {
		text, err := migrationFiles.ReadFile("migrations/" + names[i])
		if err != nil {
			return fmt.Errorf("migration %s: %w", names[i], err)
		}
		if err := s.runMigration(string(text), i+1); err != nil {
			return fmt.Errorf("migration %s: %w", names[i], err)
		}
	}
	return nil
}

func (s *store) runMigration(text string, n int) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(text); err != nil {
		return fmt.Errorf("run: %w", err)
	}
	// A PRAGMA takes no parameter; n is a number of our own.
	if _, err := tx.Exec("PRAGMA user_version = " + strconv.Itoa(n)); err != nil {
		return fmt.Errorf("set the version: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

func nullable(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return id.String()
}

// errTooLong means that the body of an entry is longer than
// protocol.MaxBodyBytes as JSON, so that the entry does not fit in a line.
var errTooLong = errors.New("the body is longer than protocol.MaxBodyBytes as JSON")

// errUnreadable means that the body of an entry does not encode, or does not
// decode back as an EventBody, as a question with a form of a kind that the
// core does not know.
var errUnreadable = errors.New("the core cannot read the body back")

// add stores e with a new seq, and returns it. servoSeq is the Servo's number
// of an event, and 0 for an entry of the core. It returns false, with no
// error, when a unique index drops the entry. For an event of a Servo, it
// raises acked of that Servo, also when the entry is a copy. It stores only a
// body that after can give back in a line: else it returns errTooLong or
// errUnreadable, and stores nothing.
func (s *store) add(e protocol.LogEntry, servoSeq int64) (protocol.LogEntry, bool, error) {
	body, err := protocol.Marshal(e.Body)
	if err != nil {
		return e, false, fmt.Errorf("%w: %w", errUnreadable, err)
	}
	if len(body) > protocol.MaxBodyBytes {
		return e, false, errTooLong
	}
	var back protocol.EventBody
	if err = protocol.Unmarshal(body, &back); err != nil {
		return e, false, fmt.Errorf("%w: %w", errUnreadable, err)
	}
	kind, err := kindOf(body)
	if err != nil {
		return e, false, err
	}
	var command, question any
	switch b := e.Body.(type) {
	case protocol.Dispatched:
		command = b.Command.String()
	case protocol.Sent:
		command = b.Command.String()
	case protocol.CancelRequested:
		command = b.Command.String()
	case protocol.Answered:
		command, question = b.Command.String(), b.Question.String()
	}
	var seqArg any
	if servoSeq > 0 {
		seqArg = servoSeq
	}

	tx, err := s.db.Begin()
	if err != nil {
		return e, false, fmt.Errorf("add an entry: %w", err)
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT OR IGNORE INTO log
		(at, servo, session, kind, body, servo_seq, command, question)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		e.At, nullable(e.Servo), nullable(e.Session), kind, string(body),
		seqArg, command, question)
	if err != nil {
		return e, false, fmt.Errorf("add an entry: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return e, false, fmt.Errorf("add an entry: %w", err)
	}
	if servoSeq > 0 && e.Servo != nil {
		err = raiseAcked(tx, *e.Servo, servoSeq)
		if err != nil {
			return e, false, err
		}
	}
	var seq int64
	if n > 0 {
		if seq, err = res.LastInsertId(); err != nil {
			return e, false, fmt.Errorf("add an entry: %w", err)
		}
	}
	if err = tx.Commit(); err != nil {
		return e, false, fmt.Errorf("add an entry: %w", err)
	}
	if n == 0 {
		return e, false, nil
	}
	e.Seq = seq
	return e, true, nil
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
		servo.String(), seq)
	if err != nil {
		return fmt.Errorf("raise the acked number of Servo %v: %w", servo, err)
	}
	return nil
}

// after returns up to limit entries with a seq above seq, in order.
func (s *store) after(seq int64, limit int) ([]protocol.LogEntry, error) {
	rows, err := s.db.Query(`SELECT seq, at, servo, session, body FROM log
		WHERE seq > ? ORDER BY seq LIMIT ?`, seq, limit)
	if err != nil {
		return nil, fmt.Errorf("read the log after %d: %w", seq, err)
	}
	defer rows.Close()
	var out []protocol.LogEntry
	for rows.Next() {
		var (
			e           protocol.LogEntry
			servo, sess sql.NullString
			body        string
		)
		if err = rows.Scan(&e.Seq, &e.At, &servo, &sess, &body); err != nil {
			return nil, fmt.Errorf("read the log after %d: %w", seq, err)
		}
		if e, err = decodeEntry(e, servo, sess, body); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the log after %d: %w", seq, err)
	}
	return out, nil
}

func decodeEntry(e protocol.LogEntry, servo, session sql.NullString, body string) (protocol.LogEntry, error) {
	var err error
	if e.Servo, err = parseNullable(servo); err != nil {
		return e, err
	}
	if e.Session, err = parseNullable(session); err != nil {
		return e, err
	}
	var b protocol.EventBody
	if err := protocol.Unmarshal([]byte(body), &b); err != nil {
		return e, fmt.Errorf("decode entry %d: %w", e.Seq, err)
	}
	e.Body = b
	return e, nil
}

func parseNullable(s sql.NullString) (*uuid.UUID, error) {
	if !s.Valid {
		return nil, nil
	}
	id, err := uuid.Parse(s.String)
	if err != nil {
		return nil, fmt.Errorf("read an id: %w", err)
	}
	return &id, nil
}

// last returns the highest seq, and 0 for an empty log.
func (s *store) last() (int64, error) {
	var n int64
	if err := s.db.QueryRow(`SELECT COALESCE(MAX(seq), 0) FROM log`).Scan(&n); err != nil {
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
	err := s.db.QueryRow(`SELECT acked FROM servos WHERE id = ?`, servo.String()).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read the acked number of Servo %v: %w", servo, err)
	}
	return n, nil
}

func (s *store) byCommand(id uuid.UUID) (protocol.LogEntry, bool, error) {
	var (
		e           protocol.LogEntry
		servo, sess sql.NullString
		body        string
	)
	err := s.db.QueryRow(`SELECT seq, at, servo, session, body FROM log WHERE command = ?`,
		id.String()).Scan(&e.Seq, &e.At, &servo, &sess, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return e, false, nil
	}
	if err != nil {
		return e, false, fmt.Errorf("read the entry of command %v: %w", id, err)
	}
	e, err = decodeEntry(e, servo, sess, body)
	return e, err == nil, err
}

func (s *store) answered(question uuid.UUID) (bool, error) {
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM log WHERE question = ?`, question.String()).Scan(&n); err != nil {
		return false, fmt.Errorf("read the answers of question %v: %w", question, err)
	}
	return n > 0, nil
}
