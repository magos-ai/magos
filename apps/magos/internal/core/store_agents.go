package core

import (
	"fmt"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// agentRow is a row of the table agents.
type agentRow struct {
	ownerRow
	ID     uuid.UUID `db:"id"`
	Name   string    `db:"name"`
	Main   bool      `db:"main"`
	Color  *string   `db:"color"`
	Detail *string   `db:"detail"`
}

func (r agentRow) toDomain() protocol.Agent {
	return protocol.Agent{ID: r.ID, Name: r.Name, Main: r.Main, Color: r.Color, Detail: r.Detail}
}

// agentExists tells whether an agent has that id.
func (s *store) agentExists(id uuid.UUID) (bool, error) {
	var ok bool
	err := s.db.Get(&ok, `SELECT EXISTS (SELECT 1 FROM agents WHERE id = ?)`, id)
	if err != nil {
		return false, fmt.Errorf("find agent %v: %w", id, err)
	}
	return ok, nil
}

// mainAgent gives the main agent of the project, or of the workspace when the
// project is nil. Each place has one from its add, so no row is an error.
func (s *store) mainAgent(workspace uuid.UUID, project *uuid.UUID) (uuid.UUID, error) {
	q, place := `SELECT id FROM agents WHERE workspace = ?`, workspace
	if project != nil {
		q, place = `SELECT id FROM agents WHERE project = ? AND main = 1`, *project
	}
	var agent uuid.UUID
	if err := s.db.Get(&agent, q, place); err != nil {
		return uuid.Nil(), fmt.Errorf("read the main agent of %s: %w", place, err)
	}
	return agent, nil
}

// readAgents gives each workspace in t its main agent, and each project its
// agents, in the order of the adds.
func (s *store) readAgents(t *tree) error {
	var rows []agentRow
	err := s.db.Select(&rows, `SELECT id, workspace, project, name, main, color, detail FROM agents ORDER BY rowid`)
	if err != nil {
		return fmt.Errorf("read the agents: %w", err)
	}
	for _, r := range rows {
		a := r.toDomain()
		w, p := t.owner(r.ownerRow)
		if w != nil {
			w.Agent = &a
			continue
		}
		if p.Agents == nil {
			p.Agents = &[]protocol.Agent{}
		}
		*p.Agents = append(*p.Agents, a)
	}
	return nil
}
