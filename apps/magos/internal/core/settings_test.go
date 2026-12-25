package core

import (
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

func TestSettings(t *testing.T) {
	dir := shortDir(t)
	sock, stop := runCore(t, Config{Dir: dir})
	c, w := overviewClient(t, sock, nil)
	assert.Equal(t, &protocol.Settings{KeepTaskDays: 7}, w.Settings, "the first value, to the app")
	v := uuid.NewV7()
	sv, w := servo(t, sock, v, resume{})
	assert.Equal(t, &protocol.Settings{KeepTaskDays: 7}, w.Settings, "the first value, to the Servo")
	set := func(days int64) string {
		return show(c.do(protocol.ChangeSettings{ID: uuid.NewV7(), Settings: protocol.Settings{KeepTaskDays: days}}))
	}
	for _, days := range []int64{-1, 366} {
		assert.Equal(t, "refused: keep the tasks for 0 to 365 days", set(days))
	}
	for _, days := range []int64{0, 365} {
		require.Equal(t, "done", set(days))
		assert.Equal(t, protocol.SettingsChanged{Settings: protocol.Settings{KeepTaskDays: days}}, sv.next())
	}
	stop()
	sock, _ = runCore(t, Config{Dir: dir})
	_, w = overviewClient(t, sock, nil)
	assert.Equal(t, &protocol.Settings{KeepTaskDays: 365}, w.Settings, "after a new start")
}

// A client sends a command again when it lost the answer: the choice that
// another client made meanwhile stays.
func TestSettings_resend(t *testing.T) {
	dir := shortDir(t)
	sock, stop := runCore(t, Config{Dir: dir})
	c, _ := overviewClient(t, sock, nil)
	old := protocol.ChangeSettings{ID: uuid.NewV7(), Settings: protocol.Settings{KeepTaskDays: 1}}
	require.Equal(t, "done", show(c.do(old)))
	require.Equal(t, "done", show(c.do(protocol.ChangeSettings{ID: uuid.NewV7(), Settings: protocol.Settings{}})))
	stop()
	sock, _ = runCore(t, Config{Dir: dir})
	c, _ = overviewClient(t, sock, nil)
	require.Equal(t, "alreadyDone", show(c.do(old)))
	_, w := overviewClient(t, sock, nil)
	assert.Equal(t, &protocol.Settings{}, w.Settings)
}
