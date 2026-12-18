package core

import (
	"database/sql"
	"errors"
	"fmt"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// extensionState tells whether an extension with that id exists, and whether
// it is removed or replaced.
func (s *store) extensionState(id uuid.UUID) (found, removed bool, err error) {
	err = s.db.QueryRow(`SELECT removed FROM extensions WHERE id = ?`,
		id.String()).Scan(&removed)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, fmt.Errorf("read extension %v: %w", id, err)
	}
	return true, removed, nil
}

// putExtension stores e for a workspace or for a project: exactly one of them
// is not nil. It replaces the live item of the same place, source and path.
func (s *store) putExtension(e protocol.Extension, workspace, project *uuid.UUID) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("add extension %v: %w", e.ID, err)
	}
	defer tx.Rollback()
	path := ""
	if e.Path != nil {
		path = *e.Path
	}
	// The nil one of the two binds NULL, which matches no row.
	if _, err := tx.Exec(`UPDATE extensions SET removed = 1
		WHERE NOT removed AND source = ? AND path = ? AND (workspace = ? OR project = ?)`,
		e.Source, path, nullable(workspace), nullable(project)); err != nil {
		return fmt.Errorf("replace the extension of %v: %w", e.ID, err)
	}
	if _, err := tx.Exec(`INSERT INTO extensions (id, workspace, project, source, path, sha, name)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		e.ID.String(), nullable(workspace), nullable(project), e.Source, path, e.Commit, e.Name); err != nil {
		return fmt.Errorf("add extension %v: %w", e.ID, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("add extension %v: %w", e.ID, err)
	}
	return nil
}

func (s *store) removeExtension(id uuid.UUID) error {
	if _, err := s.db.Exec(`UPDATE extensions SET removed = 1 WHERE id = ?`, id.String()); err != nil {
		return fmt.Errorf("remove extension %v: %w", id, err)
	}
	return nil
}

// scanExtension reads the columns id, source, path, sha and name, then those
// of extra.
func scanExtension(rows *sql.Rows, e *protocol.Extension, extra ...any) error {
	var id, path string
	if err := rows.Scan(append([]any{&id, &e.Source, &path, &e.Commit, &e.Name}, extra...)...); err != nil {
		return fmt.Errorf("scan: %w", err)
	}
	var err error
	if e.ID, err = uuid.Parse(id); err != nil {
		return fmt.Errorf("parse id: %w", err)
	}
	if path != "" {
		e.Path = &path
	}
	return nil
}

// readExtensions adds each live extension to its workspace or its project in
// out, in the order of the adds.
func (s *store) readExtensions(out []protocol.Workspace, byID map[uuid.UUID]int, projects map[uuid.UUID]place) error {
	rows, err := s.db.Query(`SELECT id, source, path, sha, name, workspace, project
		FROM extensions WHERE NOT removed ORDER BY rowid`)
	if err != nil {
		return fmt.Errorf("read the extensions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var e protocol.Extension
		var workspace, project sql.NullString
		if err = scanExtension(rows, &e, &workspace, &project); err != nil {
			return fmt.Errorf("read the extensions: %w", err)
		}
		// An extension has a workspace or a project, never both.
		if workspace.Valid {
			wid, perr := uuid.Parse(workspace.String)
			if perr != nil {
				return fmt.Errorf("read the extensions: %w", perr)
			}
			w := &out[byID[wid]]
			*w.Extensions = append(*w.Extensions, e)
			continue
		}
		pid, perr := uuid.Parse(project.String)
		if perr != nil {
			return fmt.Errorf("read the extensions: %w", perr)
		}
		at := projects[pid]
		p := &out[at.w].Projects[at.p]
		*p.Extensions = append(*p.Extensions, e)
	}
	if err = rows.Err(); err != nil {
		return fmt.Errorf("read the extensions: %w", err)
	}
	return nil
}

// placeExtensions gives the live extensions of a project and of its
// workspace, the project's first. An item whose source and path an earlier
// one has is dropped, so the project's wins. It gives nil for none. project
// may be nil.
func (s *store) placeExtensions(workspace uuid.UUID, project *uuid.UUID) ([]protocol.Extension, error) {
	rows, err := s.db.Query(`SELECT id, source, path, sha, name FROM extensions
		WHERE NOT removed AND (workspace = ? OR project = ?)
		ORDER BY project IS NULL, rowid`, workspace.String(), nullable(project))
	if err != nil {
		return nil, fmt.Errorf("read the extensions of %v: %w", workspace, err)
	}
	defer rows.Close()
	type key struct{ source, path string }
	seen := map[key]bool{}
	var out []protocol.Extension
	for rows.Next() {
		var e protocol.Extension
		if err = scanExtension(rows, &e); err != nil {
			return nil, fmt.Errorf("read the extensions of %v: %w", workspace, err)
		}
		path := ""
		if e.Path != nil {
			path = *e.Path
		}
		if k := (key{e.Source, path}); !seen[k] {
			seen[k] = true
			out = append(out, e)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read the extensions of %v: %w", workspace, err)
	}
	return out, nil
}
