package core

import (
	"database/sql"
	"fmt"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// agentExists tells whether an agent has that id.
func (s *store) agentExists(id uuid.UUID) (bool, error) {
	var ok bool
	err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM agents WHERE id = ?)`,
		id.String()).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("find agent %v: %w", id, err)
	}
	return ok, nil
}

// mainAgent gives the main agent of the project, or of the workspace when the
// project is nil. Each place has one from its add, so no row is an error.
func (s *store) mainAgent(workspace uuid.UUID, project *uuid.UUID) (uuid.UUID, error) {
	q, place := `SELECT id FROM agents WHERE workspace = ?`, workspace.String()
	if project != nil {
		q, place = `SELECT id FROM agents WHERE project = ? AND main = 1`, project.String()
	}
	var id string
	if err := s.db.QueryRow(q, place).Scan(&id); err != nil {
		return uuid.Nil(), fmt.Errorf("read the main agent of %s: %w", place, err)
	}
	agent, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil(), fmt.Errorf("read the main agent of %s: %w", place, err)
	}
	return agent, nil
}

// readAgents gives each workspace in out its main agent, and each project its
// agents, in the order of the adds.
func (s *store) readAgents(out []protocol.Workspace, byID map[uuid.UUID]int, projects map[uuid.UUID]place) error {
	rows, err := s.db.Query(`SELECT id, workspace, project, name, main, color, detail FROM agents ORDER BY rowid`)
	if err != nil {
		return fmt.Errorf("read the agents: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id                 string
			workspace, project sql.NullString
			a                  protocol.Agent
		)
		if err = rows.Scan(&id, &workspace, &project, &a.Name, &a.Main, &a.Color, &a.Detail); err != nil {
			return fmt.Errorf("read the agents: %w", err)
		}
		if a.ID, err = uuid.Parse(id); err != nil {
			return fmt.Errorf("read the agents: %w", err)
		}
		// An agent has a workspace or a project, never both.
		owner := workspace
		if !owner.Valid {
			owner = project
		}
		var oid uuid.UUID
		if oid, err = uuid.Parse(owner.String); err != nil {
			return fmt.Errorf("read the agents: %w", err)
		}
		if workspace.Valid {
			out[byID[oid]].Agent = &a
			continue
		}
		at := projects[oid]
		p := &out[at.w].Projects[at.p]
		if p.Agents == nil {
			p.Agents = &[]protocol.Agent{}
		}
		*p.Agents = append(*p.Agents, a)
	}
	if err = rows.Err(); err != nil {
		return fmt.Errorf("read the agents: %w", err)
	}
	return nil
}
