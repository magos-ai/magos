package core

import (
	"fmt"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// maxKeepTaskDays is the longest time that a Servo keeps the folder of a
// finished task. 0 days keeps each folder.
const maxKeepTaskDays = 365

// changeSettings stores the settings, and sends them to each connected Servo.
// The caller holds c.mu.
func (c *core) changeSettings(m protocol.ChangeSettings) (protocol.Outcome, string, error) {
	if d := m.Settings.KeepTaskDays; d < 0 || d > maxKeepTaskDays {
		return refuse(fmt.Sprintf("keep the tasks for 0 to %d days", maxKeepTaskDays))
	}
	isNew, err := c.store.setSettings(m.ID, m.Settings)
	if err != nil {
		return "", "", err
	}
	if !isNew {
		// Another client can have changed them since.
		return protocol.OutcomeAlreadyDone, "", nil
	}
	for _, sc := range c.servos {
		sc.send(protocol.SettingsChanged{Settings: m.Settings})
	}
	return protocol.OutcomeDone, "", nil
}
