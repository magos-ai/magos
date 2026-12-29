package servo

import (
	"context"
	_ "embed" // the instructions
	"errors"
	"fmt"
	"io"
	"os"
	"time"
	"uuid"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// modelsWait is how long a harness has to give its models.
const modelsWait = 10 * time.Second

// instructions tell the agent of a task when to use the tools. They name no
// kind of step, no order of the steps and no skill (I-11).
//
//go:embed instructions.md
var instructions string

// MCPConfig says which agent the tools serve.
type MCPConfig struct {
	Core    string    // the socket of the core
	Session uuid.UUID // the session of the agent
}

// RunMCP serves the tools of the agent of a task on in and out, until in ends
// or ctx does.
func RunMCP(ctx context.Context, cfg MCPConfig, in io.ReadCloser, out io.WriteCloser) error {
	return serveTools(ctx, newCoreLink(cfg), in, out)
}

// serveTools is RunMCP with the link l. A line has no limit here: over a limit
// the library ends the connection, and do gives an error for a message that is
// too long.
func serveTools(ctx context.Context, l coreLink, in io.ReadCloser, out io.WriteCloser) error {
	err := toolServer(l).Run(ctx, &mcp.IOTransport{Reader: in, Writer: out, MaxLineLength: -1})
	if err != nil && ctx.Err() == nil {
		return fmt.Errorf("serve the tools: %w", err)
	}
	return nil
}

type (
	noInput struct{}

	harnessList struct {
		Harnesses []harnessInfo `json:"harnesses"`
	}

	stepInput struct {
		Name    string `json:"name" jsonschema:"what the step does, in a few words: the person sees it on the page of the task"`
		Brief   string `json:"brief" jsonschema:"the first message of the step, with all that it needs to know"`
		Harness string `json:"harness" jsonschema:"the harness, as harnesses names it"`
		Model   string `json:"model,omitempty" jsonschema:"the id of a model of the harness; none is the default of the person"`
		Effort  string `json:"effort,omitempty" jsonschema:"an effort of that model; none is the default of the person"`
	}

	stepOutput struct {
		Step string `json:"step" jsonschema:"the id of the step"`
	}

	messageInput struct {
		Step string `json:"step" jsonschema:"the id that start_step gave"`
		Text string `json:"text" jsonschema:"the message"`
	}

	nameInput struct {
		Name string `json:"name" jsonschema:"the name of the task, in a few words"`
	}
)

// toolServer gives the MCP server with the tools, whose commands go through l.
// The error of a call is its result, so the agent reads it.
func toolServer(l coreLink) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: toolsServer, Title: "Magos", Version: "dev"}, &mcp.ServerOptions{Instructions: instructions})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "harnesses",
		Description: "List the harnesses that a step can run on: whether each one is installed and signed in, and its models with their efforts.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, harnessList, error) {
		return nil, harnessList{listHarnesses(ctx, harnessEnv(os.Environ(), l.session), modelsWait)}, nil
	})
	mcp.AddTool(s, &mcp.Tool{
		Name: "start_step",
		Description: "Start a step of the task on a harness. It returns the id of the step at once; " +
			"the last text of the step comes to you as a message.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in stepInput) (*mcp.CallToolResult, stepOutput, error) {
		id := uuid.NewV7()
		r, err := l.do(ctx, id, protocol.Dispatch{
			ID: id, Harness: in.Harness, Prompt: in.Brief, Step: &in.Name, Model: given(in.Model), Effort: given(in.Effort),
		})
		if err != nil {
			return nil, stepOutput{}, err
		}
		if r.Session == nil {
			return nil, stepOutput{}, errors.New("the core gave no id of the step")
		}
		return nil, stepOutput{r.Session.String()}, nil
	})
	mcp.AddTool(s, &mcp.Tool{
		Name: "message_step",
		Description: "Send a message to a step that you started, as an answer to its question or more work. " +
			"Its next text comes to you as a message.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in messageInput) (*mcp.CallToolResult, any, error) {
		step, err := uuid.Parse(in.Step)
		if err != nil {
			return nil, nil, fmt.Errorf("%q is not the id of a step: give the one of start_step", in.Step)
		}
		id := uuid.NewV7()
		_, err = l.do(ctx, id, protocol.Send{ID: id, Session: step, Text: in.Text})
		return said("Sent."), nil, err
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "name_task",
		Description: "Name the task, once you know what it is about. The person sees the name in the list of tasks.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in nameInput) (*mcp.CallToolResult, any, error) {
		id := uuid.NewV7()
		_, err := l.do(ctx, id, protocol.NameTask{ID: id, Task: l.session, Name: in.Name})
		return said("Named."), nil, err
	})
	return s
}

// given gives s, and nil for "": a model can fill a field that it does not need
// with an empty text.
func given(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// said is the result of a call that gives only a text.
func said(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}
