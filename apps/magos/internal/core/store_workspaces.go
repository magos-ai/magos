package core

import (
	"database/sql"
	"errors"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// workspaceExists tells whether a workspace has that id.
func (s *store) workspaceExists(id uuid.UUID) (bool, error) {
	var ok bool
	err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM workspaces WHERE id = ?)`,
		id.String()).Scan(&ok)
	return ok, err
}

// projectWorkspace gives the workspace of a project, and false for no such
// project.
func (s *store) projectWorkspace(id uuid.UUID) (uuid.UUID, bool, error) {
	var w string
	err := s.db.QueryRow(`SELECT workspace FROM projects WHERE id = ?`,
		id.String()).Scan(&w)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil(), false, nil
	}
	if err != nil {
		return uuid.Nil(), false, err
	}
	workspace, err := uuid.Parse(w)
	return workspace, err == nil, err
}

// grantState tells whether a grant with that id exists, and whether it is
// removed.
func (s *store) grantState(id uuid.UUID) (found, removed bool, err error) {
	err = s.db.QueryRow(`SELECT removed FROM grants WHERE id = ?`,
		id.String()).Scan(&removed)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	return err == nil, removed, err
}

func (s *store) insertWorkspace(id uuid.UUID, name string, color, glyph *string) error {
	_, err := s.db.Exec(`INSERT INTO workspaces (id, name, color, glyph) VALUES (?, ?, ?, ?)`,
		id.String(), name, color, glyph)
	return err
}

func (s *store) insertProject(id, workspace uuid.UUID, name string) error {
	_, err := s.db.Exec(`INSERT INTO projects (id, workspace, name) VALUES (?, ?, ?)`,
		id.String(), workspace.String(), name)
	return err
}

// insertGrant stores a grant for a workspace or for a project: exactly one of
// them is not nil.
func (s *store) insertGrant(id uuid.UUID, workspace, project *uuid.UUID, connector, resource, hint string) error {
	_, err := s.db.Exec(`INSERT INTO grants (id, workspace, project, connector, resource, hint)
		VALUES (?, ?, ?, ?, ?, ?)`,
		id.String(), nullable(workspace), nullable(project), connector, resource, hint)
	return err
}

// liveGrant tells whether the workspace or the project has a grant of that
// resource that is not removed. The nil one of the two binds NULL, which
// matches no row.
func (s *store) liveGrant(workspace, project *uuid.UUID, connector, resource string) (bool, error) {
	var ok bool
	err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM grants
		WHERE NOT removed AND connector = ? AND resource = ?
		AND (workspace = ? OR project = ?))`,
		connector, resource, nullable(workspace), nullable(project)).Scan(&ok)
	return ok, err
}

func (s *store) removeGrant(id uuid.UUID) error {
	_, err := s.db.Exec(`UPDATE grants SET removed = 1 WHERE id = ?`, id.String())
	return err
}

// covers tells whether a github grant that is not removed, of the workspace
// or of the project, has the resource owner or repository. A nil project
// binds NULL, which matches no row.
func (s *store) covers(workspace uuid.UUID, project *uuid.UUID, owner, repository string) (bool, error) {
	var ok bool
	err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM grants
		WHERE NOT removed AND connector = 'github'
		AND (workspace = ? OR project = ?) AND resource IN (?, ?))`,
		workspace.String(), nullable(project), owner, repository).Scan(&ok)
	return ok, err
}

// workspaces gives each workspace with its projects and their live grants,
// in the order of the adds. It never gives nil.
func (s *store) workspaces() ([]protocol.Workspace, error) {
	out := []protocol.Workspace{}
	byID := map[uuid.UUID]int{}
	rows, err := s.db.Query(`SELECT id, name, color, glyph FROM workspaces ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		var color, glyph *string
		if err := rows.Scan(&id, &name, &color, &glyph); err != nil {
			return nil, err
		}
		w := protocol.Workspace{Name: name, Color: color, Glyph: glyph, Grants: []protocol.Grant{}, Projects: []protocol.Project{}}
		if w.ID, err = uuid.Parse(id); err != nil {
			return nil, err
		}
		byID[w.ID] = len(out)
		out = append(out, w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	// project id -> its place in out: the workspace and the project index.
	type place struct{ w, p int }
	projects := map[uuid.UUID]place{}
	rows, err = s.db.Query(`SELECT id, workspace, name FROM projects ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, workspace, name string
		if err := rows.Scan(&id, &workspace, &name); err != nil {
			return nil, err
		}
		p := protocol.Project{Name: name, Grants: []protocol.Grant{}}
		wid, err := uuid.Parse(workspace)
		if err != nil {
			return nil, err
		}
		if p.ID, err = uuid.Parse(id); err != nil {
			return nil, err
		}
		w := byID[wid]
		projects[p.ID] = place{w, len(out[w].Projects)}
		out[w].Projects = append(out[w].Projects, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	rows, err = s.db.Query(`SELECT id, workspace, project, connector, resource, hint
		FROM grants WHERE NOT removed ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id, connector, resource, hint string
			workspace, project            sql.NullString
		)
		if err := rows.Scan(&id, &workspace, &project, &connector, &resource, &hint); err != nil {
			return nil, err
		}
		g := protocol.Grant{Connector: connector, Resource: resource, Hint: hint}
		if g.ID, err = uuid.Parse(id); err != nil {
			return nil, err
		}
		if workspace.Valid {
			wid, err := uuid.Parse(workspace.String)
			if err != nil {
				return nil, err
			}
			w := byID[wid]
			out[w].Grants = append(out[w].Grants, g)
			continue
		}
		pid, err := uuid.Parse(project.String)
		if err != nil {
			return nil, err
		}
		at := projects[pid]
		p := &out[at.w].Projects[at.p]
		p.Grants = append(p.Grants, g)
	}
	return out, rows.Err()
}
