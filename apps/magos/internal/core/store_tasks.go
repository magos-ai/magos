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
	if err := s.db.Get(&v.KeepTaskDays, `SELECT keep_task_days FROM settings ORDER BY id DESC LIMIT 1`); err != nil {
		return v, fmt.Errorf("read the settings: %w", err)
	}
	return v, nil
}

// setSettings stores the settings v of the command, and gives false when it
// stored the command before.
func (s *store) setSettings(command uuid.UUID, v protocol.Settings) (bool, error) {
	res, err := s.db.Exec(`INSERT INTO settings (command, keep_task_days) VALUES (?, ?) ON CONFLICT (command) DO NOTHING`,
		command, v.KeepTaskDays)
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
	return s.readEntries(`SELECT seq, at, servo, session, body FROM log
		WHERE session IN (SELECT value FROM json_each(?)) AND seq > ? AND seq <= ?
		ORDER BY seq LIMIT ?`, string(ids), in.after, in.until, in.limit)
}

// cancelled reports whether the log holds a cancel of the session.
func (s *store) cancelled(session uuid.UUID) (bool, error) {
	var ok bool
	err := s.db.Get(&ok, `SELECT EXISTS (SELECT 1 FROM log WHERE session = ? AND kind = 'cancelRequested')`, session)
	if err != nil {
		return false, fmt.Errorf("read the cancels of session %v: %w", session, err)
	}
	return ok, nil
}

// lastText gives the last text of a session since the last turn that the log
// shows ended, or "" for none.
func (s *store) lastText(session uuid.UUID) (string, error) {
	es, err := s.readEntries(`SELECT seq, at, servo, session, body FROM log
		WHERE session = ?1 AND kind = 'text' AND seq > COALESCE(
			(SELECT MAX(seq) FROM log WHERE session = ?1 AND kind = 'turnEnded'), 0)
		ORDER BY seq DESC LIMIT 1`, session)
	if err != nil || len(es) == 0 {
		return "", err
	}
	text, _ := es[0].Body.(protocol.AgentText)
	return text.Text, nil
}
