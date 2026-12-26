package core

import (
	"database/sql"
	"errors"
	"fmt"
	"uuid"

	"github.com/jmoiron/sqlx"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// workspaceRow is a row of the table workspaces.
type workspaceRow struct {
	ID    uuid.UUID `db:"id"`
	Name  string    `db:"name"`
	Color *string   `db:"color"`
	Glyph *string   `db:"glyph"`
}

func (r workspaceRow) toDomain() protocol.Workspace {
	return protocol.Workspace{
		ID: r.ID, Name: r.Name, Color: r.Color, Glyph: r.Glyph,
		Grants: []protocol.Grant{}, Projects: []protocol.Project{}, Extensions: &[]protocol.Extension{},
	}
}

// projectRow is a row of the table projects.
type projectRow struct {
	ID        uuid.UUID `db:"id"`
	Workspace uuid.UUID `db:"workspace"`
	Name      string    `db:"name"`
}

func (r projectRow) toDomain() protocol.Project {
	return protocol.Project{ID: r.ID, Name: r.Name, Grants: []protocol.Grant{}, Extensions: &[]protocol.Extension{}}
}

// grantRow is a row of the table grants.
type grantRow struct {
	ownerRow
	ID        uuid.UUID `db:"id"`
	Connector string    `db:"connector"`
	Resource  string    `db:"resource"`
	Hint      string    `db:"hint"`
}

func (r grantRow) toDomain() protocol.Grant {
	return protocol.Grant{ID: r.ID, Connector: r.Connector, Resource: r.Resource, Hint: r.Hint}
}

// workspaceExists tells whether a workspace has that id.
func (s *store) workspaceExists(id uuid.UUID) (bool, error) {
	var ok bool
	err := s.db.Get(&ok, `SELECT EXISTS (SELECT 1 FROM workspaces WHERE id = ?)`, id)
	if err != nil {
		return false, fmt.Errorf("find workspace %v: %w", id, err)
	}
	return ok, nil
}

// projectWorkspace gives the workspace of a project, and false for no such
// project.
func (s *store) projectWorkspace(id uuid.UUID) (uuid.UUID, bool, error) {
	var workspace uuid.UUID
	err := s.db.Get(&workspace, `SELECT workspace FROM projects WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil(), false, nil
	}
	if err != nil {
		return uuid.Nil(), false, fmt.Errorf("read the workspace of project %v: %w", id, err)
	}
	return workspace, true, nil
}

// grantState tells whether a grant with that id exists, and whether it is
// removed.
func (s *store) grantState(id uuid.UUID) (found, removed bool, err error) {
	err = s.db.Get(&removed, `SELECT removed FROM grants WHERE id = ?`, id)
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
		w.ID, w.Name, w.Color, w.Glyph); err != nil {
		return fmt.Errorf("add workspace %v: %w", w.ID, err)
	}
	if _, err := tx.Exec(`INSERT INTO agents (id, workspace, name, main) VALUES (?, ?, ?, 1)`,
		w.ID, w.ID, w.Name); err != nil {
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
		p.ID, p.Workspace, p.Name); err != nil {
		return fmt.Errorf("add project %v: %w", p.ID, err)
	}
	if _, err := tx.Exec(`INSERT INTO agents (id, project, name, main, color, detail) VALUES (?, ?, ?, 1, ?, ?)`,
		p.ID, p.ID, p.Name, p.Color, p.Detail); err != nil {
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
		g.ID, workspace, project, g.Connector, g.Resource, g.Hint)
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
	err := s.db.Get(&ok, `SELECT EXISTS (SELECT 1 FROM grants
		WHERE NOT removed AND connector = ? AND resource = ?
		AND (workspace = ? OR project = ?))`,
		g.Connector, g.Resource, workspace, project)
	if err != nil {
		return false, fmt.Errorf("find a grant of %s: %w", g.Resource, err)
	}
	return ok, nil
}

func (s *store) removeGrant(id uuid.UUID) error {
	if _, err := s.db.Exec(`UPDATE grants SET removed = 1 WHERE id = ?`, id); err != nil {
		return fmt.Errorf("remove grant %v: %w", id, err)
	}
	return nil
}

// changeHint sets the hint of grant id, and reports whether it had another
// one.
func (s *store) changeHint(id uuid.UUID, hint string) (bool, error) {
	r, err := s.db.Exec(`UPDATE grants SET hint = ? WHERE id = ? AND hint <> ?`, hint, id, hint)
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
	query, args, err := sqlx.In(`SELECT EXISTS (SELECT 1 FROM grants
		WHERE NOT removed AND connector = ?
		AND (workspace = ? OR project = ?) AND resource IN (?))`,
		connector, workspace, project, parents(path))
	if err != nil {
		return false, fmt.Errorf("find a grant of %s: %w", path, err)
	}
	var ok bool
	err = s.db.Get(&ok, query, args...)
	if err != nil {
		return false, fmt.Errorf("find a grant of %s: %w", path, err)
	}
	return ok, nil
}

// workspaces gives each workspace with its projects and their live grants,
// in the order of the adds. It never gives nil.
func (s *store) workspaces() ([]protocol.Workspace, error) {
	t := &tree{workspaces: []protocol.Workspace{}, byID: map[uuid.UUID]int{}, projects: map[uuid.UUID]place{}}
	// The projects come after the workspaces, and the rest after both.
	for _, read := range []func(*tree) error{s.readWorkspaces, s.readProjects, s.readGrants, s.readExtensions, s.readAgents} {
		if err := read(t); err != nil {
			return nil, err
		}
	}
	return t.workspaces, nil
}

// tree is the workspaces while the store reads them.
type tree struct {
	workspaces []protocol.Workspace
	byID       map[uuid.UUID]int   // the index of each workspace
	projects   map[uuid.UUID]place // the place of each project
}

// place is where a project is in the workspaces: the index of its workspace,
// and its index in that workspace.
type place struct{ w, p int }

// ownerRow is the owner of a grant, an extension or an agent. A CHECK of each
// table holds that exactly one of the two is set.
type ownerRow struct {
	Workspace *uuid.UUID `db:"workspace"`
	Project   *uuid.UUID `db:"project"`
}

// owner gives the workspace or the project of o, and nil for the other one.
func (t *tree) owner(o ownerRow) (*protocol.Workspace, *protocol.Project) {
	if o.Workspace != nil {
		return &t.workspaces[t.byID[*o.Workspace]], nil
	}
	at := t.projects[*o.Project]
	return nil, &t.workspaces[at.w].Projects[at.p]
}

// readWorkspaces adds the workspaces to t, with no project and no grant.
func (s *store) readWorkspaces(t *tree) error {
	var rows []workspaceRow
	err := s.db.Select(&rows, `SELECT id, name, color, glyph FROM workspaces ORDER BY rowid`)
	if err != nil {
		return fmt.Errorf("read the workspaces: %w", err)
	}
	for _, r := range rows {
		t.byID[r.ID] = len(t.workspaces)
		t.workspaces = append(t.workspaces, r.toDomain())
	}
	return nil
}

// readProjects adds each project to its workspace in t.
func (s *store) readProjects(t *tree) error {
	var rows []projectRow
	err := s.db.Select(&rows, `SELECT id, workspace, name FROM projects ORDER BY rowid`)
	if err != nil {
		return fmt.Errorf("read the projects: %w", err)
	}
	for _, r := range rows {
		i := t.byID[r.Workspace]
		w := &t.workspaces[i]
		t.projects[r.ID] = place{i, len(w.Projects)}
		w.Projects = append(w.Projects, r.toDomain())
	}
	return nil
}

// readGrants adds each live grant to its workspace or its project in t.
func (s *store) readGrants(t *tree) error {
	var rows []grantRow
	err := s.db.Select(&rows, `SELECT id, workspace, project, connector, resource, hint
		FROM grants WHERE NOT removed ORDER BY rowid`)
	if err != nil {
		return fmt.Errorf("read the grants: %w", err)
	}
	for _, r := range rows {
		w, p := t.owner(r.ownerRow)
		if w != nil {
			w.Grants = append(w.Grants, r.toDomain())
			continue
		}
		p.Grants = append(p.Grants, r.toDomain())
	}
	return nil
}
