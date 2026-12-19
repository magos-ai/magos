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
	path, ref, kind := deref(e.Path), deref(e.Ref), deref(e.Kind)
	// The nil one of the two binds NULL, which matches no row.
	if _, err := tx.Exec(`UPDATE extensions SET removed = 1
		WHERE NOT removed AND source = ? AND path = ? AND (workspace = ? OR project = ?)`,
		e.Source, path, nullable(workspace), nullable(project)); err != nil {
		return fmt.Errorf("replace the extension of %v: %w", e.ID, err)
	}
	if _, err := tx.Exec(`INSERT INTO extensions (id, workspace, project, source, path, sha, name, ref, kind)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID.String(), nullable(workspace), nullable(project), e.Source, path, e.Commit, e.Name, ref, kind); err != nil {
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

// clash gives the name of the place of the workspace or the project and the
// source of its live item of the kind and the name of e, from another source
// or path; "" for none, and for an e of no kind.
func (s *store) clash(e protocol.Extension, workspace, project *uuid.UUID) (place, source string, err error) {
	if e.Kind == nil {
		return "", "", nil
	}
	err = s.db.QueryRow(`SELECT COALESCE(w.name, p.name, ''), e.source FROM extensions e
		LEFT JOIN workspaces w ON w.id = e.workspace LEFT JOIN projects p ON p.id = e.project
		WHERE NOT e.removed AND (e.workspace = ? OR e.project = ?) AND e.kind = ? AND e.name = ?
		AND NOT (e.source = ? AND e.path = ?) LIMIT 1`,
		nullable(workspace), nullable(project), *e.Kind, e.Name, e.Source, deref(e.Path)).Scan(&place, &source)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	if err != nil {
		return "", "", fmt.Errorf("find an item named %s: %w", e.Name, err)
	}
	return place, source, nil
}

// scanExtension reads the columns id, source, path, sha, name, ref and kind,
// then those of extra.
func scanExtension(rows *sql.Rows, e *protocol.Extension, extra ...any) error {
	var id, path, ref, kind string
	if err := rows.Scan(append([]any{&id, &e.Source, &path, &e.Commit, &e.Name, &ref, &kind}, extra...)...); err != nil {
		return fmt.Errorf("scan: %w", err)
	}
	var err error
	if e.ID, err = uuid.Parse(id); err != nil {
		return fmt.Errorf("parse id: %w", err)
	}
	if path != "" {
		e.Path = &path
	}
	if ref != "" {
		e.Ref = &ref
	}
	if kind != "" {
		e.Kind = &kind
	}
	return nil
}

// readExtensions adds each live extension to its workspace or its project in
// out, in the order of the adds.
func (s *store) readExtensions(out []protocol.Workspace, byID map[uuid.UUID]int, projects map[uuid.UUID]place) error {
	rows, err := s.db.Query(`SELECT id, source, path, sha, name, ref, kind, workspace, project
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
// workspace, the project's first. An item whose source and path, or whose
// kind and name, an earlier one has is dropped, so the project's wins; an
// item of no kind takes no part in the rule of the name. It gives nil for
// none. project may be nil.
func (s *store) placeExtensions(workspace uuid.UUID, project *uuid.UUID) ([]protocol.Extension, error) {
	rows, err := s.db.Query(`SELECT id, source, path, sha, name, ref, kind FROM extensions
		WHERE NOT removed AND (workspace = ? OR project = ?)
		ORDER BY project IS NULL, rowid`, workspace.String(), nullable(project))
	if err != nil {
		return nil, fmt.Errorf("read the extensions of %v: %w", workspace, err)
	}
	defer rows.Close()
	type key struct{ a, b, c string }
	seen := map[key]bool{}
	var out []protocol.Extension
	for rows.Next() {
		var e protocol.Extension
		if err = scanExtension(rows, &e); err != nil {
			return nil, fmt.Errorf("read the extensions of %v: %w", workspace, err)
		}
		at, named := key{"source", e.Source, deref(e.Path)}, key{"name", deref(e.Kind), e.Name}
		if seen[at] || (e.Kind != nil && seen[named]) {
			continue
		}
		seen[at] = true
		if e.Kind != nil {
			seen[named] = true
		}
		out = append(out, e)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read the extensions of %v: %w", workspace, err)
	}
	return out, nil
}

// deref gives the value of s, or "" for nil.
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
