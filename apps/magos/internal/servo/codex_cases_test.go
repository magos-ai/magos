package servo

import (
	"flag"
	"testing"
	"uuid"
)

var recordCodex = flag.Bool("record-codex", false, "TestCodexCases records each case again with the real codex, on gpt-6-luna")

// codexRecordings are the recorded sessions of Codex, on gpt-6-luna at low
// effort.
var codexRecordings = harnessCases{
	harness: "codex",
	dir:     "testdata/codex",
	cases:   codexCases,
	args:    func(uuid.UUID) []string { return codexArgs },
	model:   []string{"-c", `model="gpt-6-luna"`, "-c", `model_reasoning_effort="low"`},
}

// codexCases are the sessions of Codex. The thread of each case by hand is
// "m", and its first turn "t1".
var codexCases = []recordedCase{
	{"exit-by-hand", "", func(d *driver) { d.until("ended") }},
	// An error of thread/start ends the session.
	{"start-error-by-hand", "", func(d *driver) { d.until("ended") }},
	// Each enabled hook that is neither trusted nor managed stops the session
	// before its first turn.
	{"untrusted-hook-by-hand", "", func(d *driver) { d.until("ended") }},
	// A send before the first turn goes after the prompt.
	{"early-send-by-hand", "", func(d *driver) {
		d.send("two")
		d.until("turnEnded")
		d.stop()
	}},
	// A refused message between turns ends the wait for it; in a turn it
	// only says so.
	{"refused-by-hand", "", func(d *driver) {
		d.until("turnEnded")
		d.send("x")
		d.until("turnEnded")
		d.send("y")
		d.until("started")
		d.send("z")
		d.until("turnEnded")
		d.stop()
	}},
	// A request of Codex gets an error, and a failed turn says why.
	{"failed-turn-by-hand", "", func(d *driver) {
		d.until("turnEnded")
		d.stop()
	}},
	// The end of a turn waits for another thread that is active.
	{"collab-by-hand", "", func(d *driver) {
		d.until("turnEnded")
		d.stop()
	}},
	// While another thread works, the turn has not ended for the person.
	{"collab-never-ends-by-hand", "", func(d *driver) { d.until("ended") }},
	// The end of a turn waits for the result of the Agent step of a
	// sub-agent, which comes after its thread is idle.
	{"sub-agent-by-hand", "", func(d *driver) {
		d.until("turnEnded")
		d.stop()
	}},
}

// Each recorded session of Codex plays again through the adapter.
func TestCodexCases(t *testing.T) {
	testCases(t, codexRecordings, *recordCodex)
}
