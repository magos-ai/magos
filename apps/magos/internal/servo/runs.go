package servo

import "github.com/magos-ai/magos/apps/magos/internal/protocol"

// run is one run of the Servo: its row in the table runs, and the state that
// its facts give.
type run struct {
	start  protocol.Start // the start that made the run
	hid    string         // the session id of Claude Code, the thread id of Codex
	own    bool           // the harness has its own session
	step   int            // the script of the tests: the next step
	pid    int            // the process id of the harness, and 0 before its start
	since  string         // the start time of the process pid, as procStart gives it
	quick  int            // the count of quick resumes
	resume int64          // the time of the last resume, in Unix ms
	paused bool           // the person paused the run: no harness runs until they go on
	state  factState      // the state that the facts of the run give; not in the row
}
