// Package sqlite opens a SQLite file of Magos and runs its migrations. The
// core and the Servo each keep one file, with the same open.
package sqlite

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"
)

// Open opens the file at path, runs the NNNN_name.sql files at the root of
// migrations that it has not run yet, and gives the file and its -wal and
// -shm files the mode 0600. It holds one connection.
func Open(path string, migrations fs.FS) (*sql.DB, error) {
	base := filepath.Base(path)
	// The pragmas are in the DSN, so each new connection gets them. The URI
	// escapes a ?, # or % of the path, which SQLite decodes. OmitHost keeps a
	// relative path from reading as a host: file:rel/servo.db.
	dsn := &url.URL{
		Scheme:   "file",
		OmitHost: true,
		Path:     path,
		RawQuery: "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)",
	}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", base, err)
	}
	// One connection: a query made while rows or a transaction are open
	// waits for good, so each method closes its rows before the next query.
	db.SetMaxOpenConns(1)
	err = migrate(db, base, migrations)
	if err != nil {
		db.Close()
		return nil, err
	}
	// SQLite makes the file with the mode 0644, as an older magos left it, and
	// gives the -wal and -shm files the mode of the file.
	for _, suffix := range []string{"", "-wal", "-shm"} {
		err = os.Chmod(path+suffix, 0o600)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			db.Close()
			return nil, fmt.Errorf("make %s private: %w", base+suffix, err)
		}
	}
	return db, nil
}

// checkNumbers checks that the names are NNNN_name.sql, and that their
// numbers run from 0001 with no gap and no copy.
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

func migrate(db *sql.DB, base string, migrations fs.FS) error {
	files, err := fs.ReadDir(migrations, ".")
	if err != nil {
		return fmt.Errorf("read the migrations: %w", err)
	}
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = f.Name()
	}
	err = checkNumbers(names)
	if err != nil {
		return err
	}
	var have int
	err = db.QueryRow(`PRAGMA user_version`).Scan(&have)
	if err != nil {
		return fmt.Errorf("read the version of %s: %w", base, err)
	}
	if have > len(names) {
		return fmt.Errorf("%s is version %d, and this magos knows %d: run a newer magos", base, have, len(names))
	}
	for i := have; i < len(names); i++ {
		text, rerr := fs.ReadFile(migrations, names[i])
		if rerr != nil {
			return fmt.Errorf("migration %s: %w", names[i], rerr)
		}
		if rerr = runMigration(db, string(text), i+1); rerr != nil {
			return fmt.Errorf("migration %s: %w", names[i], rerr)
		}
	}
	return nil
}

func runMigration(db *sql.DB, text string, n int) error {
	tx, err := db.Begin()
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
