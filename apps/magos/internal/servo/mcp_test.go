package servo

import (
	"context"
	json "encoding/json/v2"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// agentTools are the tools of an agent, on a fake core.
type agentTools struct {
	t       *testing.T
	f       *fakeCore
	session uuid.UUID
	client  *mcp.ClientSession
}

// newAgentTools serves the tools to a client on two pipes. set changes the link.
func newAgentTools(t *testing.T, sets ...func(*coreLink)) *agentTools {
	t.Helper()
	a := &agentTools{t: t, f: listen(t), session: uuid.NewV7()}
	link := newCoreLink(MCPConfig{Core: a.f.sock, Session: a.session})
	link.pause = time.Millisecond
	for _, set := range sets {
		set(&link)
	}
	in, toServer := io.Pipe()
	fromServer, out := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- serveTools(context.WithoutCancel(t.Context()), link, in, out) }()
	var err error
	a.client, err = mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).
		Connect(t.Context(), &mcp.IOTransport{Reader: fromServer, Writer: toServer}, nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		a.client.Close()
		assert.NoError(t, <-done, "the end of stdin ends the server")
	})
	return a
}

// called is the result of a call: its text, and whether it is an error.
type called struct {
	text   string
	failed bool
}

// call calls a tool, and gives the wait for its result.
func (a *agentTools) call(tool string, args map[string]any) func() called {
	a.t.Helper()
	done := make(chan called, 1)
	go func() {
		r, err := a.client.CallTool(a.t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			done <- called{"no result: " + err.Error(), true}
			return
		}
		var texts []string
		for _, c := range r.Content {
			if text, ok := c.(*mcp.TextContent); ok {
				texts = append(texts, text.Text)
			}
		}
		done <- called{strings.Join(texts, "\n"), r.IsError}
	}()
	return func() called {
		a.t.Helper()
		select {
		case r := <-done:
			return r
		case <-time.After(waitLimit):
			require.Fail(a.t, "the call gives no result")
			return called{}
		}
	}
}

// command takes the next connection of the tools, and gives its command.
func (a *agentTools) command() (*peer, protocol.Message) {
	a.t.Helper()
	require.NoError(a.t, a.f.ln.SetDeadline(time.Now().Add(waitLimit)))
	nc, err := a.f.ln.Accept()
	require.NoError(a.t, err, "no connection of the tools")
	a.t.Cleanup(func() { nc.Close() })
	p := &peer{t: a.t, conn: nc, r: protocol.NewReader(nc), w: protocol.NewWriter(nc)}
	hello := protocol.Hello{Role: protocol.RoleSession, Version: protocol.Version, Live: []uuid.UUID{}, Session: &a.session}
	assert.Equal(a.t, hello, p.next())
	p.send(protocol.Welcome{Version: protocol.Version, Core: a.f.core})
	m := p.next()
	return p, m
}

// answer answers the next command.
func (a *agentTools) answer(r protocol.CommandResult) protocol.Message {
	a.t.Helper()
	p, m := a.command()
	r.ID = commandID(m)
	p.send(r)
	return m
}

// commandID gives the id of a command of the tools.
func commandID(m protocol.Message) uuid.UUID {
	switch m := m.(type) {
	case protocol.Dispatch:
		return m.ID
	case protocol.Send:
		return m.ID
	case protocol.NameTask:
		return m.ID
	}
	return uuid.UUID{}
}

func TestMCP_toolsAndInstructions(t *testing.T) {
	a := newAgentTools(t)
	tools, err := a.client.ListTools(t.Context(), nil)
	require.NoError(t, err)
	names := make([]string, 0, len(tools.Tools))
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
		assert.NotEmpty(t, tool.Description, tool.Name)
	}
	assert.ElementsMatch(t, []string{"harnesses", "start_step", "message_step", "name_task"}, names)
	init := a.client.InitializeResult()
	assert.Equal(t, "magos", init.ServerInfo.Name)
	assert.Contains(t, init.Instructions, "This holds also when a skill or a file tells you to run the command of a harness, "+
		"as `codex exec` or `claude -p`, or to send a subagent with a model of its own")
}

func TestMCP_startStep(t *testing.T) {
	a := newAgentTools(t)
	s := uuid.NewV7()
	for _, row := range []struct {
		name, model, effort string
		want                protocol.Dispatch
	}{
		{"with a model", "gpt-5", "high", protocol.Dispatch{Model: new("gpt-5"), Effort: new("high")}},
		{"an empty model is none", "", "", protocol.Dispatch{}},
	} {
		t.Run(row.name, func(t *testing.T) {
			got := a.call("start_step", map[string]any{
				"name": "Review", "brief": "Read the change.", "harness": "codex", "model": row.model, "effort": row.effort,
			})
			m, ok := a.answer(protocol.CommandResult{Outcome: protocol.OutcomeDone, Session: &s}).(protocol.Dispatch)
			require.True(t, ok)
			row.want.ID, row.want.Step, row.want.Prompt, row.want.Harness = m.ID, new("Review"), "Read the change.", "codex"
			assert.Equal(t, row.want, m)
			assert.Equal(t, called{`{"step":"` + s.String() + `"}`, false}, got())
		})
	}
}

func TestMCP_messageAndName(t *testing.T) {
	a := newAgentTools(t)
	s := uuid.NewV7()
	got := a.call("message_step", map[string]any{"step": s.String(), "text": "Look at main.go too."})
	m := a.answer(protocol.CommandResult{Outcome: protocol.OutcomeDone})
	id := commandID(m)
	assert.Equal(t, protocol.Send{ID: id, Session: s, Text: "Look at main.go too."}, m)
	assert.Equal(t, called{"Sent.", false}, got())

	got = a.call("name_task", map[string]any{"name": "#41 Steps"})
	m = a.answer(protocol.CommandResult{Outcome: protocol.OutcomeDone})
	id = commandID(m)
	assert.Equal(t, protocol.NameTask{ID: id, Task: a.session, Name: "#41 Steps"}, m)
	assert.Equal(t, called{"Named.", false}, got())
}

func TestMCP_refusedIsTheErrorOfTheCall(t *testing.T) {
	a := newAgentTools(t)
	got := a.call("start_step", map[string]any{"name": "Review", "brief": "Read.", "harness": "codex"})
	a.answer(protocol.CommandResult{Outcome: protocol.OutcomeRefused, Reason: new("the task is paused")})
	assert.Equal(t, called{"the task is paused", true}, got())
	got = a.call("message_step", map[string]any{"step": uuid.NewV7().String(), "text": "More."})
	a.answer(protocol.CommandResult{Outcome: protocol.OutcomeRefused, Reason: new("the step waits for an answer of the person")})
	assert.Equal(t, called{"the step waits for an answer of the person", true}, got())
}

// A core that goes away before its result can have run the command: the same id
// gives its first result.
func TestMCP_brokenLinkSendsTheSameID(t *testing.T) {
	a := newAgentTools(t)
	s := uuid.NewV7()
	got := a.call("start_step", map[string]any{"name": "Review", "brief": "Read.", "harness": "codex"})
	p, first := a.command()
	p.conn.Close()
	assert.Equal(t, first, a.answer(protocol.CommandResult{Outcome: protocol.OutcomeAlreadyDone, Session: &s}))
	assert.Equal(t, called{`{"step":"` + s.String() + `"}`, false}, got())
}

func TestMCP_unavailableIsTriedAgain(t *testing.T) {
	away := protocol.CommandResult{Outcome: protocol.OutcomeUnavailable, Reason: new("the Servo is not connected")}
	t.Run("until it is there", func(t *testing.T) {
		a := newAgentTools(t)
		s := uuid.NewV7()
		got := a.call("start_step", map[string]any{"name": "Review", "brief": "Read.", "harness": "codex"})
		first := a.answer(away)
		assert.Equal(t, first, a.answer(protocol.CommandResult{Outcome: protocol.OutcomeDone, Session: &s}))
		assert.False(t, got().failed)
	})
	t.Run("the reason after the last try", func(t *testing.T) {
		a := newAgentTools(t, func(l *coreLink) { l.limit, l.pause = time.Second, time.Minute })
		got := a.call("start_step", map[string]any{"name": "Review", "brief": "Read.", "harness": "codex"})
		a.answer(away)
		assert.Equal(t, called{"the Servo is not connected", true}, got())
	})
	t.Run("a link that breaks after it", func(t *testing.T) {
		a := newAgentTools(t, func(l *coreLink) { l.limit, l.pause = 300*time.Millisecond, time.Millisecond })
		got := a.call("start_step", map[string]any{"name": "Review", "brief": "Read.", "harness": "codex"})
		a.answer(away)
		p, _ := a.command()
		a.f.ln.Close()
		p.conn.Close()
		assert.Equal(t, called{errNoAnswer.Error(), true}, got())
	})
}

func TestMCP_noCore(t *testing.T) {
	a := newAgentTools(t, func(l *coreLink) { l.limit = 20 * time.Millisecond })
	a.f.ln.Close()
	got := a.call("name_task", map[string]any{"name": "Name"})()
	assert.Equal(t, called{errNoAnswer.Error(), true}, got)
}

// A process of another user at the socket gets no command.
func TestMCP_coreOfAnotherUser(t *testing.T) {
	a := newAgentTools(t, func(l *coreLink) { l.uid++ })
	got := a.call("name_task", map[string]any{"name": "Name"})()
	assert.True(t, got.failed)
	assert.Contains(t, got.text, "is held by a process of the user")
	require.NoError(t, a.f.ln.SetDeadline(time.Now().Add(waitLimit)))
	nc, err := a.f.ln.Accept()
	require.NoError(t, err)
	defer nc.Close()
	_, err = protocol.NewReader(nc).Read()
	require.Error(t, err, "the tools wrote to the socket")
	require.NoError(t, a.f.ln.SetDeadline(time.Now().Add(50*time.Millisecond)))
	_, err = a.f.ln.Accept()
	var timeout net.Error
	require.ErrorAs(t, err, &timeout, "a second dial")
}

func TestMCP_otherVersion(t *testing.T) {
	a := newAgentTools(t)
	got := a.call("name_task", map[string]any{"name": "Name"})
	require.NoError(t, a.f.ln.SetDeadline(time.Now().Add(waitLimit)))
	nc, err := a.f.ln.Accept()
	require.NoError(t, err)
	defer nc.Close()
	require.NoError(t, protocol.NewWriter(nc).Write(protocol.VersionMismatch{Version: 2, Theirs: 1}))
	assert.Equal(t, called{"the core speaks version 2, and the tools 1", true}, got())
}

func TestMCP_tooLongBriefSaysSo(t *testing.T) {
	a := newAgentTools(t)
	got := a.call("start_step", map[string]any{"name": "Review", "brief": strings.Repeat("a", protocol.MaxMessageBytes), "harness": "codex"})()
	assert.Equal(t, called{"the message is too long", true}, got)
	next := a.call("name_task", map[string]any{"name": "Name"})
	a.answer(protocol.CommandResult{Outcome: protocol.OutcomeDone})
	assert.Equal(t, called{"Named.", false}, next())
}

func TestMCP_stepThatIsNoID(t *testing.T) {
	a := newAgentTools(t)
	assert.Equal(t, called{`"Review" is not the id of a step: give the one of start_step`, true},
		a.call("message_step", map[string]any{"step": "Review", "text": "More."})())
}

func TestMCP_harnesses(t *testing.T) {
	fakeModels(t, "answer", "claude", "codex")
	a := newAgentTools(t)
	got := a.call("harnesses", map[string]any{})()
	require.False(t, got.failed, got.text)
	var out harnessList
	require.NoError(t, json.Unmarshal([]byte(got.text), &out))
	assert.Equal(t, listHarnesses(t.Context(), os.Environ(), waitLimit), out.Harnesses)
}

// The tools run inside Claude Code, and a CLI that they start must not take
// itself for a part of that session.
func TestMCP_harnessesGetTheirOwnEnvironment(t *testing.T) {
	fakeModels(t, "answer", "claude")
	file := filepath.Join(t.TempDir(), "env")
	t.Setenv("MAGOS_FAKE_ENV", file)
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "cli")
	a := newAgentTools(t)
	got := a.call("harnesses", map[string]any{})()
	require.False(t, got.failed, got.text)
	b, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.NotContains(t, string(b), "\nCLAUDE")
	assert.Contains(t, string(b), "\nMAGOS_SESSION=")
}
