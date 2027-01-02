# 0005 The core keeps its data in SQLite through modernc.org/sqlite

- Status: accepted
- Date: 2026-11-28

## Updates

- 2026-12-03 #8: Decision. Was: "The pragmas `busy_timeout` and `journal_mode` are in the DSN, so each new connection gets them."
- 2026-12-18 #14: Consequences. Was: "The Servo needs SQLite too (#14). Then the code that opens the database moves from `internal/core` to a package of its own, as I-2 keeps the Servo from importing the core."
- 2026-12-26 #126: Options considered and Decision. Was: no part on sqlx and on the rules that the schema holds.
- 2026-12-26 #126: Consequences. Was: no cost of the rules in the schema.
- 2026-12-26 #167: Decision. Was: "The store of the core runs its plain SQL through `github.com/jmoiron/sqlx`", with no word on the store of the Servo; "The rows of a table go into a struct of its own with `db` tags, and its method `toDomain` gives the type of the protocol."; and no NOT NULL on the ids of `servo.db`.
- 2026-12-26 #167: Consequences. Was: "`0009_checks.sql` adds a CHECK with `ALTER TABLE`", and only the core named as what an old row stops.
- 2027-01-02 the move to modernc.org/sqlite v1.64.0: Decision. Was:
  "through modernc.org/sqlite v1.63.0".

## Context

The core keeps an event log that the clients read from their own
cursor (#9). Later issues add the workspaces, the threads and the
search of PDR 0008. ADR 0001 says that `magos` builds with no cgo for
darwin/arm64, linux/arm64 and linux/amd64, and its numbers come from a
build with `modernc.org/sqlite`. The owner chose the driver on
2026-11-28, from options with their costs.

## Options considered

- modernc.org/sqlite: chosen. It is SQLite translated to Go, so it needs
  no cgo. The numbers of ADR 0001 were measured with it.
- ncruces/go-sqlite3: no cgo either, but the spike did not measure it.
- mattn/go-sqlite3: it needs cgo, and the numbers of ADR 0001 come from
  a build with no cgo. It was not offered.
- The rules of a row in Go only, as before: dropped in #126, as the
  schema took a NULL id and a second row of `core`, and a write that
  skips the checks in Go could keep bad data.

## Decision

We will keep the core's data in `<core data folder>/core.db`, in WAL
mode, through modernc.org/sqlite, at the release in `go.mod`.

- The tables change through numbered SQL files, embedded in the binary,
  and `PRAGMA user_version`. A test checks that the numbers run from 1
  with no gap and no copy. A database with a higher `user_version` than
  the binary knows stops the core with an error.
- The driver asks for the exact version of `modernc.org/libc` that it
  was built with: v1.80.1. `go.mod` keeps that version, and the two
  update together.
- `database/sql` opens connections with no limit, and the driver does
  not handle that (its `doc.go`). So the core sets one open
  connection. A query made while rows or a transaction are open waits
  for good, so the store closes its rows before the next query, and
  inside a transaction it uses only the transaction.
- The pragmas `busy_timeout`, `journal_mode` and `foreign_keys` are in
  the DSN, so each new connection gets them. SQLite checks foreign keys
  only on a connection that turns `foreign_keys` on (ADR 0009).
- The store of the core and the store of the Servo run their plain SQL
  through `github.com/jmoiron/sqlx` (ADR 0011), over the `*sql.DB` that
  `internal/sqlite` opens. The rows of a table go into a struct of its
  own with `db` tags. Where the code needs another type, as one of the
  protocol, the method `toDomain` of the struct gives it.
  `database/sql` of Go 1.27 reads and binds a `uuid.UUID`, and a nil
  pointer to one as NULL, so no code parses an id.
- The schema holds the simple rules of a row, beside the check in Go
  that gives the client its reason: a NOT NULL on each id, one row of
  `core`, 0 or 1 for a flag, the limits of the texts, and the form of a
  commit and of a kind (`0009_checks.sql`). A write that skips the check
  in Go then fails. Other rules stay in Go only, as the form of a path, a
  source and a ref, and the list of connectors. `length()` of SQLite
  stops at a NUL, so a limit does not count what follows one. In
  `servo.db`, each id that is a key is NOT NULL too (`0003_ids.sql`).
- The build for darwin/arm64 has FTS5, which the search of PDR 0008
  needs.
- The licence of the driver is BSD 3-clause. I-7 allows it as a
  dependency.

## Consequences

Good:

- One binary with no cgo for the three platforms.
- No server and no second process for the data.
- The Servo keeps its own file, `servo.db`, with the same driver and
  the same open (ADR 0018). `internal/sqlite` holds the open, with the
  DSN, the one connection, the migrations and the mode 0600, for both
  files, as I-2 keeps the Servo from importing the core.

Bad:

- One connection means one query at a time. The core's log is one
  writer, so this costs nothing now. A reader that needs more must
  weigh a second, read-only connection.
- `go.mod` is tied to the `libc` version of the driver. A newer `libc`
  that `go get` selects must be pinned back.
- A limit of a text is in Go and in the schema: a higher one needs a
  migration too. A migration that adds a rule fails, and the core or
  the Servo does not start, when an old row breaks it, so each new rule
  must hold for the rows of each older version.
- `0009_checks.sql` of the core and `0003_ids.sql` of the Servo add
  their rules with `ALTER TABLE`, which SQLite 3.52 and older do not
  have: the driver cannot go back to such a version.
- The driver is a big dependency: SQLite translated to Go adds to the
  build time and to the size of `magos` (ADR 0001).

## Invariants

None added.

## Confirmation

`make check-magos` runs the tests of the store, including the check of
the migration numbers, and builds `magos` with `CGO_ENABLED=0` for
linux/arm64.
