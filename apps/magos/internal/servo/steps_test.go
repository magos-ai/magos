package servo

import (
	"context"
	json "encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// taskStarts gives a start of the agent of a task, and one of a step of it.
func taskStarts(harness string) (agent, step protocol.Start) {
	agent = protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: harness, Prompt: "Hello."}
	agent.Task = &agent.Session
	step = protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: harness, Prompt: "Hello.", Task: &agent.Session}
	return agent, step
}

func TestClaudeHarness_command(t *testing.T) {
	agent, step := taskStarts("claude")
	config := `{"mcpServers":{"magos":{"type":"stdio","command":"/Magos.app/magos","args":["mcp","--core","/data/magos.sock",` +
		`"--session","` + agent.Session.String() + `"],"alwaysLoad":true}}}`
	model := func(m protocol.Start, model, effort string) protocol.Start {
		m.Model, m.Effort = &model, &effort
		return m
	}
	for _, row := range []struct {
		name string
		m    protocol.Start
		want []string
	}{
		{"an agent gets the server of Magos", agent, []string{"--mcp-config", config}},
		{"an agent with a model", model(agent, "opus", "max"), []string{"--model=opus", "--effort=max", "--mcp-config", config}},
		{"a step asks the person nothing", step, []string{"--disallowedTools=AskUserQuestion"}},
		{"a step with a model", model(step, "sonnet", "low"), []string{"--model=sonnet", "--effort=low", "--disallowedTools=AskUserQuestion"}},
		{"a model is never a flag", model(step, "--dangerous", ""), []string{"--model=--dangerous", "--disallowedTools=AskUserQuestion"}},
		{"a start of an older build", protocol.Start{Session: agent.Session, Harness: "claude"}, nil},
	} {
		for flag, re := range map[string]*resumption{"--session-id": nil, "--resume": {}} {
			t.Run(row.name+" "+flag, func(t *testing.T) {
				c := &claudeHarness{start: row.m, self: "/Magos.app/magos", core: "/data/magos.sock"}
				argv, err := c.command(t.TempDir(), sessionItems{}, "hid", re)
				require.NoError(t, err)
				want := append([]string{"claude"}, claudeArgs...)
				want = append(append(want, "--settings", claudeSettings(nil)), row.want...)
				assert.Equal(t, append(want, flag, "hid"), argv)
			})
		}
	}
}

func TestCodexHarness_stepParams(t *testing.T) {
	agent, step := taskStarts("codex")
	step.Model, step.Effort = new("gpt-5"), new("high")
	const stepWords = "You work on a step for another agent, which reads your last message. The person does not read along: " +
		"do not ask them with request_user_input_async. When you need an answer, end your turn with the question. "
	for _, row := range []struct {
		name          string
		m             protocol.Start
		instructions  string
		model, effort any
	}{
		{"an agent", agent, codexInstructions, nil, nil},
		{"a step", step, stepWords + codexInstructions, "gpt-5", "high"},
	} {
		for method, re := range map[string]*resumption{"thread/start": nil, "thread/resume": {text: "Go on."}} {
			t.Run(row.name+" "+method, func(t *testing.T) {
				s, _, _ := connected(t, Config{})
				_, r := testRun(t, s, row.m)
				c := newCodexHarness()
				_, err := c.command(t.TempDir(), sessionItems{}, "t", re)
				require.NoError(t, err)
				c.begin(r, row.m, re)
				require.True(t, c.line(r, []byte(`{"id":1,"result":{}}`)))
				require.True(t, c.line(r, []byte(`{"id":2,"result":{"thread":{"id":"t"},"model":"fake"}}`)))
				require.True(t, c.line(r, []byte(`{"id":3,"result":{"data":[]}}`)))
				params := map[string]map[string]any{}
				for range len(r.in) {
					var req struct {
						Method string         `json:"method"`
						Params map[string]any `json:"params"`
					}
					require.NoError(t, json.Unmarshal(<-r.in, &req))
					params[req.Method] = req.Params
				}
				require.Contains(t, params, method)
				assert.Equal(t, row.instructions, params[method]["developerInstructions"])
				assert.Equal(t, row.model, params[method]["model"], "the model of the thread")
				require.Contains(t, params, "turn/start")
				assert.Equal(t, row.effort, params["turn/start"]["effort"], "the effort of the turn")
			})
		}
	}
}

// An agent works on when its tools of Magos do not start.
func TestClaudeWithNoMagosServerGoesOn(t *testing.T) {
	for _, row := range []struct {
		name, drop string
		warnings   int
	}{
		{"the server is connected", "", 0},
		{"no server", "1", 1},
		{"a server that failed", "failed", 1},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Setenv("MAGOS_FAKE_DROP_MCP", row.drop)
			logs := captureLog(t)
			s, _, p := connected(t, Config{}, fakeHarness(t, "claude", "chat"))
			m, _ := taskStarts("claude")
			p.send(m)
			p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, claudeStarted, protocol.AgentText{Text: "echo: Hello."}, protocol.TurnEnded{})
			// Each turn gives an init line, and the first one alone warns.
			send := protocol.Send{ID: uuid.NewV7(), Session: m.Session, Text: "More."}
			p.send(send)
			p.bodies(5, m.Session, protocol.Taken{Command: send.ID}, claudeStarted, protocol.AgentText{Text: "echo: More."}, protocol.TurnEnded{})
			assert.Equal(t, row.warnings, logs.count("[WARN] session "+m.Session.String()+": Claude Code did not start the tools of Magos"))
			args := fakeInfoOf(t, s, m.Session).Args
			i := slices.Index(args, "--mcp-config")
			require.Positive(t, i)
			assert.True(t, strings.Contains(args[i+1], s.self) && strings.Contains(args[i+1], s.cfg.Core), args[i+1])
		})
	}
}

// A message of a step waits in a paused run, and goes with its next message.
func TestServo_forward_messageOfAStepWakesNoPausedRun(t *testing.T) {
	eachHarness(t, func(t *testing.T, harness string) {
		x := pausedRun(t, harness, idleFact)
		x.starts(t)
		send := protocol.Send{ID: uuid.NewV7(), Session: x.sid, Text: "The step ended.", Step: new(uuid.NewV7())}
		x.p.send(send)
		x.p.bodies(1, x.sid, protocol.Taken{Command: send.ID})
		x.noHarness(t)
		assert.True(t, rowOf(t, x.s, x.sid).paused, "the row of the run")
		x.goOn(2)
		x.p.bodies(3, x.sid, startedOf[harness], protocol.AgentText{Text: "echo: " + sentWhilePausedWords + "\n\nThe step ended."},
			protocol.TurnEnded{})
	})
}

// Claude Code starts the tools in the folder of the task, so the Servo takes
// the full path of the socket, also for its own link.
func TestRun_takesTheFullPathOfTheCore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), strings.Repeat("a", maxSocketPath))
	require.NoError(t, os.Mkdir(dir, 0o700))
	require.NoError(t, os.Symlink(t.TempDir(), filepath.Join(dir, "link")))
	t.Chdir(dir)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	err := Run(ctx, Config{Dir: t.TempDir(), Core: "link/../magos.sock"})
	// The folder over the target of a link is not the one over the link.
	require.ErrorContains(t, err, filepath.Base(dir)+"/link/../magos.sock")
	assert.ErrorContains(t, err, "give a shorter --core")
}
