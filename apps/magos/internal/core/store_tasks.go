package core

import (
	json "encoding/json/v2"
	"fmt"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// settings gives the settings of the core.
func (s *store) settings() (protocol.Settings, error) {
	var v protocol.Settings
	if err := s.db.QueryRow(`SELECT keep_task_days FROM settings ORDER BY id DESC LIMIT 1`).Scan(&v.KeepTaskDays); err != nil {
		return v, fmt.Errorf("read the settings: %w", err)
	}
	return v, nil
}

// setSettings stores the settings v of the command, and gives false when it
// stored the command before.
func (s *store) setSettings(command uuid.UUID, v protocol.Settings) (bool, error) {
	res, err := s.db.Exec(`INSERT INTO settings (command, keep_task_days) VALUES (?, ?) ON CONFLICT (command) DO NOTHING`,
		command.String(), v.KeepTaskDays)
	if err != nil {
		return false, fmt.Errorf("store the settings: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store the settings: %w", err)
	}
	return n == 1, nil
}

// span is a part of the log: up to limit entries with a seq above after, and
// not above until.
type span struct {
	after, until int64
	limit        int
}

// ofSessions returns the entries of the sessions in the span, in order.
func (s *store) ofSessions(sessions []uuid.UUID, in span) ([]protocol.LogEntry, error) {
	ids, err := json.Marshal(sessions)
	if err != nil {
		return nil, fmt.Errorf("encode %d sessions: %w", len(sessions), err)
	}
	rows, err := s.db.Query(`SELECT seq, at, servo, session, body FROM log
		WHERE session IN (SELECT value FROM json_each(?)) AND seq > ? AND seq <= ?
		ORDER BY seq LIMIT ?`, string(ids), in.after, in.until, in.limit)
	if err != nil {
		return nil, fmt.Errorf("read the log of %d sessions: %w", len(sessions), err)
	}
	return readEntries(rows)
}
