package core

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// workspaceExists tells whether a workspace has that id.
func (s *store) workspaceExists(id uuid.UUID) (bool, error) {
	var ok bool
	err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM workspaces WHERE id = ?)`,
		id.String()).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("find workspace %v: %w", id, err)
	}
	return ok, nil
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
		return uuid.Nil(), false, fmt.Errorf("read the workspace of project %v: %w", id, err)
	}
	workspace, err := uuid.Parse(w)
	if err != nil {
		return uuid.Nil(), false, fmt.Errorf("read the workspace of project %v: %w", id, err)
	}
	return workspace, true, nil
}

// grantState tells whether a grant with that id exists, and whether it is
// removed.
func (s *store) grantState(id uuid.UUID) (found, removed bool, err error) {
	err = s.db.QueryRow(`SELECT removed FROM grants WHERE id = ?`,
		id.String()).Scan(&removed)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, fmt.Errorf("read grant %v: %w", id, err)
	}
	return true, removed, nil
}

// insertWorkspace stores workspace w and its main agent, which has the id and
// the name of the workspace.
func (s *store) insertWorkspace(w protocol.AddWorkspace) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("add workspace %v: %w", w.ID, err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO workspaces (id, name, color, glyph) VALUES (?, ?, ?, ?)`,
		w.ID.String(), w.Name, w.Color, w.Glyph); err != nil {
		return fmt.Errorf("add workspace %v: %w", w.ID, err)
	}
	if _, err := tx.Exec(`INSERT INTO agents (id, workspace, name, main) VALUES (?, ?, ?, 1)`,
		w.ID.String(), w.ID.String(), w.Name); err != nil {
		return fmt.Errorf("add the main agent of workspace %v: %w", w.ID, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("add workspace %v: %w", w.ID, err)
	}
	return nil
}

// insertProject stores project p and its main agent, which has the id and the
// name of the project, and the color and the detail of p.
func (s *store) insertProject(p protocol.AddProject) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("add project %v: %w", p.ID, err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO projects (id, workspace, name) VALUES (?, ?, ?)`,
		p.ID.String(), p.Workspace.String(), p.Name); err != nil {
		return fmt.Errorf("add project %v: %w", p.ID, err)
	}
	if _, err := tx.Exec(`INSERT INTO agents (id, project, name, main, color, detail) VALUES (?, ?, ?, 1, ?, ?)`,
		p.ID.String(), p.ID.String(), p.Name, p.Color, p.Detail); err != nil {
		return fmt.Errorf("add the main agent of project %v: %w", p.ID, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("add project %v: %w", p.ID, err)
	}
	return nil
}

// insertGrant stores grant g for a workspace or for a project: exactly one of
// them is not nil.
func (s *store) insertGrant(g protocol.Grant, workspace, project *uuid.UUID) error {
	_, err := s.db.Exec(`INSERT INTO grants (id, workspace, project, connector, resource, hint)
		VALUES (?, ?, ?, ?, ?, ?)`,
		g.ID.String(), nullable(workspace), nullable(project), g.Connector, g.Resource, g.Hint)
	if err != nil {
		return fmt.Errorf("add grant %v: %w", g.ID, err)
	}
	return nil
}

// liveGrant tells whether the workspace or the project has a grant of the
// connector and the resource of g that is not removed. The nil one of the two
// binds NULL, which matches no row.
func (s *store) liveGrant(g protocol.Grant, workspace, project *uuid.UUID) (bool, error) {
	var ok bool
	err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM grants
		WHERE NOT removed AND connector = ? AND resource = ?
		AND (workspace = ? OR project = ?))`,
		g.Connector, g.Resource, nullable(workspace), nullable(project)).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("find a grant of %s: %w", g.Resource, err)
	}
	return ok, nil
}

func (s *store) removeGrant(id uuid.UUID) error {
	if _, err := s.db.Exec(`UPDATE grants SET removed = 1 WHERE id = ?`, id.String()); err != nil {
		return fmt.Errorf("remove grant %v: %w", id, err)
	}
	return nil
}

// changeHint sets the hint of grant id, and reports whether it had another
// one.
func (s *store) changeHint(id uuid.UUID, hint string) (bool, error) {
	r, err := s.db.Exec(`UPDATE grants SET hint = ? WHERE id = ? AND hint <> ?`, hint, id.String(), hint)
	if err != nil {
		return false, fmt.Errorf("change the hint of grant %v: %w", id, err)
	}
	n, err := r.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("change the hint of grant %v: %w", id, err)
	}
	return n > 0, nil
}

// covers tells whether a grant of the connector that is not removed, of the
// workspace or of the project, has the path or a path above it. A nil project
// binds NULL, which matches no row.
func (s *store) covers(workspace uuid.UUID, project *uuid.UUID, connector, path string) (bool, error) {
	above := parents(path)
	args := make([]any, 0, 3+len(above))
	args = append(args, connector, workspace.String(), nullable(project))
	for _, p := range above {
		args = append(args, p)
	}
	var ok bool
	err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM grants
		WHERE NOT removed AND connector = ?
		AND (workspace = ? OR project = ?) AND resource IN (?`+strings.Repeat(", ?", len(above)-1)+`))`,
		args...).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("find a grant of %s: %w", path, err)
	}
	return ok, nil
}

// workspaces gives each workspace with its projects and their live grants,
// in the order of the adds. It never gives nil.
func (s *store) workspaces() ([]protocol.Workspace, error) {
	out, byID, err := s.readWorkspaces()
	if err != nil {
		return nil, err
	}
	projects, err := s.readProjects(out, byID)
	if err != nil {
		return nil, err
	}
	if err := s.readGrants(out, byID, projects); err != nil {
		return nil, err
	}
	if err := s.readExtensions(out, byID, projects); err != nil {
		return nil, err
	}
	if err := s.readAgents(out, byID, projects); err != nil {
		return nil, err
	}
	return out, nil
}

// place is where a project is in the workspaces: the index of its workspace,
// and its index in that workspace.
type place struct{ w, p int }

// readWorkspaces gives the workspaces with no project and no grant, and the
// index of each one by its id.
func (s *store) readWorkspaces() ([]protocol.Workspace, map[uuid.UUID]int, error) {
	out := []protocol.Workspace{}
	byID := map[uuid.UUID]int{}
	rows, err := s.db.Query(`SELECT id, name, color, glyph FROM workspaces ORDER BY rowid`)
	if err != nil {
		return nil, nil, fmt.Errorf("read the workspaces: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		var color, glyph *string
		if err = rows.Scan(&id, &name, &color, &glyph); err != nil {
			return nil, nil, fmt.Errorf("read the workspaces: %w", err)
		}
		w := protocol.Workspace{
			Name: name, Color: color, Glyph: glyph, Grants: []protocol.Grant{}, Projects: []protocol.Project{},
			Extensions: &[]protocol.Extension{},
		}
		if w.ID, err = uuid.Parse(id); err != nil {
			return nil, nil, fmt.Errorf("read the workspaces: %w", err)
		}
		byID[w.ID] = len(out)
		out = append(out, w)
	}
	if err = rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("read the workspaces: %w", err)
	}
	return out, byID, nil
}

// readProjects adds each project to its workspace in out, and gives the place
// of each project by its id.
func (s *store) readProjects(out []protocol.Workspace, byID map[uuid.UUID]int) (map[uuid.UUID]place, error) {
	projects := map[uuid.UUID]place{}
	rows, err := s.db.Query(`SELECT id, workspace, name FROM projects ORDER BY rowid`)
	if err != nil {
		return nil, fmt.Errorf("read the projects: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, workspace, name string
		if err = rows.Scan(&id, &workspace, &name); err != nil {
			return nil, fmt.Errorf("read the projects: %w", err)
		}
		p := protocol.Project{Name: name, Grants: []protocol.Grant{}, Extensions: &[]protocol.Extension{}}
		var wid uuid.UUID
		if wid, err = uuid.Parse(workspace); err != nil {
			return nil, fmt.Errorf("read the projects: %w", err)
		}
		if p.ID, err = uuid.Parse(id); err != nil {
			return nil, fmt.Errorf("read the projects: %w", err)
		}
		w := byID[wid]
		projects[p.ID] = place{w, len(out[w].Projects)}
		out[w].Projects = append(out[w].Projects, p)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read the projects: %w", err)
	}
	return projects, nil
}

// readGrants adds each live grant to its workspace or its project in out.
func (s *store) readGrants(out []protocol.Workspace, byID map[uuid.UUID]int, projects map[uuid.UUID]place) error {
	rows, err := s.db.Query(`SELECT id, workspace, project, connector, resource, hint
		FROM grants WHERE NOT removed ORDER BY rowid`)
	if err != nil {
		return fmt.Errorf("read the grants: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id, connector, resource, hint string
			workspace, project            sql.NullString
		)
		if err = rows.Scan(&id, &workspace, &project, &connector, &resource, &hint); err != nil {
			return fmt.Errorf("read the grants: %w", err)
		}
		g := protocol.Grant{Connector: connector, Resource: resource, Hint: hint}
		if g.ID, err = uuid.Parse(id); err != nil {
			return fmt.Errorf("read the grants: %w", err)
		}
		// A grant has a workspace or a project, never both.
		owner := workspace
		if !owner.Valid {
			owner = project
		}
		var oid uuid.UUID
		if oid, err = uuid.Parse(owner.String); err != nil {
			return fmt.Errorf("read the grants: %w", err)
		}
		if workspace.Valid {
			w := byID[oid]
			out[w].Grants = append(out[w].Grants, g)
			continue
		}
		at := projects[oid]
		p := &out[at.w].Projects[at.p]
		p.Grants = append(p.Grants, g)
	}
	if err = rows.Err(); err != nil {
		return fmt.Errorf("read the grants: %w", err)
	}
	return nil
}
