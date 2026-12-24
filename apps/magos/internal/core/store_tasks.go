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
	if err := s.db.QueryRow(`SELECT keep_task_days FROM settings`).Scan(&v.KeepTaskDays); err != nil {
		return v, fmt.Errorf("read the settings: %w", err)
	}
	return v, nil
}

func (s *store) setSettings(v protocol.Settings) error {
	if _, err := s.db.Exec(`UPDATE settings SET keep_task_days = ?`, v.KeepTaskDays); err != nil {
		return fmt.Errorf("store the settings: %w", err)
	}
	return nil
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
