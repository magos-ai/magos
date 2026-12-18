package servo

import (
	"flag"
	"slices"
	"testing"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

var recordClaude = flag.Bool("record-claude", false, "TestClaudeCases records each case again with the real claude, on Claude Haiku")

// claudeRecordings are the recorded sessions of Claude Code, on Claude Haiku.
var claudeRecordings = harnessCases{
	harness: "claude",
	dir:     "testdata/claude",
	cases:   claudeCases,
	args: func(sid uuid.UUID) []string {
		return append(slices.Clone(claudeArgs), "--settings", claudeSettings(nil), "--session-id", sid.String())
	},
	model: []string{"--model", "haiku"},
}

var claudeCases = []recordedCase{
	{"question", `Use the AskUserQuestion tool once: ask which greeting I prefer, with the options hello and hi, ` +
		`and put " (Recommended)" at the end of the label of hello. Then say my answer and follow my note.`,
		func(d *driver) {
			q := d.until("question").(protocol.Question)
			d.reply(q, []int64{0}, "say it twice")
			d.until("turnEnded")
			d.stop()
		}},
	{"two-questions", `Use the AskUserQuestion tool once, with two questions: my color, with the options red and blue, ` +
		`and my fruits, with the options apple, pear and plum, as a multiSelect. Then repeat my answers.`,
		func(d *driver) {
			q1 := d.until("question").(protocol.Question)
			q2 := d.until("question").(protocol.Question)
			d.reply(q1, []int64{1}, "")
			d.reply(q2, []int64{0, 2}, "")
			d.until("turnEnded")
			d.stop()
		}},
	{"send-during-bash", "Run `sleep 3` with the Bash tool, then say done.",
		func(d *driver) {
			d.until("toolCall")
			d.send("Also end your reply with the word banana.")
			d.until("turnEnded")
			d.stop()
		}},
	{"send-during-question", "Use the AskUserQuestion tool once: ask if I want tea or coffee. Then say my answer.",
		func(d *driver) {
			q := d.until("question").(protocol.Question)
			d.send("Hello.")
			d.reply(q, []int64{0}, "")
			d.until("turnEnded")
			d.stop()
		}},
	{"stop-during-bash", "Run `sleep 30` with the Bash tool, then say done.",
		func(d *driver) {
			d.until("toolCall")
			d.stop()
		}},
	{"turn-then-send", "Say hi in one word.",
		func(d *driver) {
			d.until("turnEnded")
			d.send("Now say bye in one word.")
			d.until("turnEnded")
			d.stop()
		}},
	{"sub-agent", "Use the Agent tool with run_in_background set to false: a sub-agent runs `echo hi` with the Bash tool " +
		"and tells you its output. Wait for it, then tell me that output.",
		func(d *driver) {
			d.until("turnEnded")
			d.stop()
		}},
	{"background", "Start `ping -c 4 127.0.0.1` with the Bash tool with run_in_background set to true. " +
		"Do not wait for it: end your turn at once with the word started. When it finishes, say its packet loss.",
		func(d *driver) {
			d.until("turnEnded")
			d.until("turnEnded")
			d.stop()
		}},
	{"exit-by-hand", "",
		func(d *driver) { d.until("ended") }},
	// A reply to a question that Claude Code took back writes nothing, and a
	// stop in a turn that Claude Code starts by itself cancels it.
	{"controls-by-hand", "",
		func(d *driver) {
			q := d.until("question").(protocol.Question)
			d.until("turnEnded")
			d.reply(q, []int64{0}, "")
			d.until("toolCall")
			d.stop()
		}},
}

// Each recorded session of Claude Code plays again through the adapter.
func TestClaudeCases(t *testing.T) {
	testCases(t, claudeRecordings, *recordClaude)
}
