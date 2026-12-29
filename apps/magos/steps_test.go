package main

import (
	"context"
	json "encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"uuid"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
	"github.com/magos-ai/magos/apps/magos/internal/servo"
)

// fakeCLIs are a claude and a codex that are signed in and offer one model.
var fakeCLIs = map[string]string{
	"claude": `#!/bin/sh
[ "$1" = auth ] && exit 0
read -r line
echo '{"type":"control_response","response":{"response":{"models":[{"value":"opus","displayName":"Opus","description":"d"}]}}}'
cat >/dev/null
`,
	"codex": `#!/bin/sh
[ "$1" = login ] && exit 0
read -r line
echo '{"id":1,"result":{}}'
read -r line
read -r line
echo '{"id":2,"result":{"data":[{"model":"gpt","displayName":"GPT","description":"d","hidden":false}]}}'
cat >/dev/null
`,
}

// stepTools is the client of `magos mcp` for one agent.
type stepTools struct {
	t *testing.T
	s *mcp.ClientSession
}

// startTools starts `magos mcp` for the agent sid, as Claude Code does: inside
// the session, with only the fake CLIs and the tools of the system on the PATH.
func (s *scene) startTools(sid uuid.UUID) stepTools {
	s.t.Helper()
	bin := s.t.TempDir()
	for name, text := range fakeCLIs {
		require.NoError(s.t, os.WriteFile(filepath.Join(bin, name), []byte(text), 0o700))
	}
	cmd := exec.Command(os.Args[0], "mcp", "--core", s.sock, "--session", sid.String())
	cmd.Env = []string{"MAGOS_RUN_MAIN=1", "MAGOS_SESSION=" + sid.String(), "PATH=" + bin + ":/usr/bin:/bin"}
	cmd.Stderr = s.t.Output()
	c, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(s.t.Context(), &mcp.CommandTransport{Command: cmd}, nil)
	require.NoError(s.t, err)
	s.t.Cleanup(func() { assert.NoError(s.t, c.Close(), "the end of magos mcp") })
	return stepTools{s.t, c}
}

// call calls a tool, and gives the wait for the text of its result.
func (c stepTools) call(tool string, args map[string]any) func() string {
	type result struct {
		r   *mcp.CallToolResult
		err error
	}
	done := make(chan result, 1)
	ctx, cancel := context.WithTimeout(c.t.Context(), waitLimit)
	go func() {
		defer cancel()
		r, err := c.s.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		done <- result{r, err}
	}()
	return func() string {
		c.t.Helper()
		got := <-done
		require.NoError(c.t, got.err, tool)
		require.Len(c.t, got.r.Content, 1, tool)
		text, ok := got.r.Content[0].(*mcp.TextContent)
		require.True(c.t, ok, tool)
		require.False(c.t, got.r.IsError, "%s: %s", tool, text.Text)
		return text.Text
	}
}

// start starts a step with a script, and gives the wait for its session.
func (c stepTools) start(name string, steps ...servo.Step) func() uuid.UUID {
	c.t.Helper()
	brief, err := protocol.Marshal(steps)
	require.NoError(c.t, err)
	wait := c.call("start_step", map[string]any{"name": name, "brief": string(brief), "harness": "script"})
	return func() uuid.UUID {
		c.t.Helper()
		var out struct {
			Step uuid.UUID `json:"step"`
		}
		require.NoError(c.t, json.Unmarshal([]byte(wait()), &out))
		return out.Step
	}
}

// TestStepsThroughMCP runs the core, the Servo and the tools of an agent as
// three processes. The core stops after it stores the last dispatch, before its
// result: the tool sends it again, and the task has one more step, not two.
func TestStepsThroughMCP(t *testing.T) {
	dir := shortDir(t)
	s := &scene{t: t, coreDir: filepath.Join(dir, "core"), servoDir: filepath.Join(dir, "servo")}
	s.sock = filepath.Join(s.coreDir, "magos.sock")
	t.Cleanup(s.logOnFailure)
	core := s.startCore("")
	s.startServo()
	app := connect(t, "app", s.sock)
	agent := app.session(app.dispatch(s.since, slices.Repeat([]servo.Step{{Step: "turn"}}, 9)...))
	app.status(agent, protocol.StatusWaiting)
	tools := s.startTools(agent)

	assert.JSONEq(t, `{"harnesses":[
		{"harness":"claude","installed":true,"signedIn":true,"models":[{"id":"opus","name":"Opus","description":"d","efforts":null}]},
		{"harness":"codex","installed":true,"signedIn":true,"models":[{"id":"gpt","name":"GPT","description":"d","efforts":null}]}]}`,
		tools.call("harnesses", nil)())

	step := tools.start("Review", servo.Step{Step: "text", Text: "Two findings."}, servo.Step{Step: "turn"},
		servo.Step{Step: "text", Text: "Both are fixed."}, servo.Step{Step: "turn"})()
	reported := func(from uuid.UUID, text string) {
		t.Helper()
		find(app, func(e protocol.LogEntry, m protocol.Sent) bool {
			return *e.Session == agent && m.Step != nil && *m.Step == from && strings.HasSuffix(m.Text, "Its last text:\n\n"+text)
		})
	}
	reported(step, "Two findings.")
	assert.Equal(t, "Sent.", tools.call("message_step", map[string]any{"step": step.String(), "text": "Fix them."})())
	reported(step, "Both are fixed.")
	assert.Equal(t, "Named.", tools.call("name_task", map[string]any{"name": "#41 Steps"})())
	app.wait("name of the task", func() bool {
		a, ok := app.fold.Session(agent)
		return ok && a.Title == "#41 Steps"
	})

	_ = core.stop(t, syscall.SIGKILL) // A killed process exits with an error.
	core = s.startCore("afterDispatch")
	started := tools.start("Tests", servo.Step{Step: "turn"})
	core.stoppedAt(t, "afterDispatch")
	s.startCore("")
	last := started()
	app.wait("the last step", func() bool {
		_, ok := app.fold.Session(last)
		return ok
	})
	app.mu.Lock()
	defer app.mu.Unlock()
	var steps []uuid.UUID
	for _, e := range app.entries {
		if d, ok := e.Body.(protocol.Dispatched); ok && d.Step != nil {
			steps = append(steps, *e.Session)
		}
	}
	assert.Equal(t, []uuid.UUID{step, last}, steps, "the steps of the task")
}
