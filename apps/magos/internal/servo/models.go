package servo

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

// harnessInfo is what an agent reads of a harness before it starts a step.
type harnessInfo struct {
	Harness   string      `json:"harness"`           // its name for a step
	Installed bool        `json:"installed"`         // its CLI is on the PATH
	SignedIn  bool        `json:"signedIn"`          // the person is signed in to it
	Models    []modelInfo `json:"models"`            // the models that it offers, never nil
	Problem   string      `json:"problem,omitempty"` // why models is empty
}

// modelInfo is a model of a harness, in the words of the harness.
type modelInfo struct {
	ID          string   `json:"id"`          // its name for a step
	Name        string   `json:"name"`        // its name for a person
	Description string   `json:"description"` // what it is good for
	Efforts     []string `json:"efforts"`     // the efforts that it takes, none for a model with no choice
}

// harnessCLI is how the Servo asks the CLI of a harness for its models. ask
// gives the list as the CLI writes it and nothing else of its answer, and read
// gives its models.
type harnessCLI struct {
	name  string
	login []string // the command that exits with 0 when the person is signed in
	ask   func(ctx context.Context, dir string, env []string) (jsontext.Value, error)
	read  func(list jsontext.Value) ([]modelInfo, error)
}

// harnessCLIs are the CLIs of the harnesses that a step can name.
var harnessCLIs = []harnessCLI{
	{"claude", []string{"claude", "auth", "status"}, askClaude, claudeModels},
	{"codex", []string{"codex", "login", "status"}, askCodex, codexModels},
}

// listHarnesses asks each harness for its models, all at once, and each one
// for at most wait. No CLI starts a turn. The CLIs run with env.
func listHarnesses(ctx context.Context, env []string, wait time.Duration) []harnessInfo {
	out := make([]harnessInfo, len(harnessCLIs))
	var wg sync.WaitGroup
	for i, c := range harnessCLIs {
		wg.Go(func() { out[i] = c.info(ctx, env, wait) })
	}
	wg.Wait()
	return out
}

// info asks the CLI, in an empty folder of its own: the settings of the folder
// of the task are not its business.
func (c harnessCLI) info(ctx context.Context, env []string, wait time.Duration) harnessInfo {
	h := harnessInfo{Harness: c.name, Models: []modelInfo{}}
	if _, err := exec.LookPath(c.name); err != nil {
		h.Problem = c.name + " is not installed"
		return h
	}
	h.Installed = true
	dir, err := os.MkdirTemp("", "magos-models")
	if err != nil {
		h.Problem = err.Error()
		return h
	}
	defer func() { _ = os.RemoveAll(dir) }() // a folder left in the temporary folder harms nothing
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	// The output names the account of the person, so only the exit code counts.
	_, _, err = runCommand(ctx, dir, c.login, env)
	h.SignedIn = err == nil
	list, err := c.ask(ctx, dir, env)
	var models []modelInfo
	if err == nil {
		models, err = c.read(list)
	}
	switch {
	case ctx.Err() != nil:
		h.Problem = fmt.Sprintf("%s did not answer in %v", c.name, wait)
	case err != nil:
		h.Problem = err.Error()
	default:
		h.Models = append(h.Models, models...)
	}
	return h
}

// askClaude gives the models in the answer of Claude Code to initialize. The
// answer holds the account of the person too, which nothing reads.
func askClaude(ctx context.Context, dir string, env []string) (jsontext.Value, error) {
	// Another user can put a .mcp.json into the temporary folder, above dir.
	argv := append(append([]string{"claude"}, claudeArgs...), "--settings", claudeSettings(nil),
		"--no-session-persistence", "--strict-mcp-config")
	var (
		list    jsontext.Value
		refused error
	)
	err := converse(ctx, command{dir, argv, env}, `{"type":"control_request","request_id":"1","request":{"subtype":"initialize"}}`,
		func(_ io.Writer, line []byte) bool {
			var l struct {
				Type     string `json:"type"`
				Response struct {
					Error    string `json:"error"`
					Response struct {
						Models jsontext.Value `json:"models"`
					} `json:"response"`
				} `json:"response"`
			}
			if json.Unmarshal(line, &l, lenient) != nil || l.Type != "control_response" {
				return false // another line, as of a hook
			}
			if l.Response.Error != "" {
				refused = errors.New(l.Response.Error)
			}
			list = l.Response.Response.Models
			return true
		})
	if err == nil {
		err = refused
	}
	return list, err
}

// claudeModels reads the models of askClaude.
func claudeModels(list jsontext.Value) ([]modelInfo, error) {
	var models []struct {
		Value       string   `json:"value"`
		DisplayName string   `json:"displayName"`
		Description string   `json:"description"`
		Efforts     []string `json:"supportedEffortLevels"`
	}
	if err := json.Unmarshal(list, &models, lenient); err != nil {
		return nil, fmt.Errorf("read the models of claude: %w", err)
	}
	var out []modelInfo
	for _, m := range models {
		out = append(out, modelInfo{ID: m.Value, Name: m.DisplayName, Description: m.Description, Efforts: m.Efforts})
	}
	return out, nil
}

// askCodex gives the models of model/list, which the app server of Codex
// answers after initialize.
func askCodex(ctx context.Context, dir string, env []string) (jsontext.Value, error) {
	var rpc rpcClient
	first, err := rpc.request("initialize", map[string]any{
		"clientInfo": map[string]any{"name": "magos", "title": "Magos", "version": "dev"},
	})
	if err != nil {
		return nil, err
	}
	var (
		list    jsontext.Value
		refused error
	)
	err = converse(ctx, command{dir, append([]string{"codex"}, codexArgs...), env}, string(bytes.TrimSpace(first)),
		func(w io.Writer, line []byte) bool {
			l, notRPC := parseRPC(line)
			if notRPC != nil || l.Method != "" {
				return false // another line, as a notification
			}
			method, _ := rpc.response(l)
			switch {
			case l.Error != nil:
				refused = errors.New(l.Error.Message)
			case method == "initialize":
				// ponytail: one page of 100 models; read nextCursor when a list is longer.
				var next []byte
				next, refused = rpc.request("model/list", map[string]any{"limit": 100})
				// A CLI that ended reads nothing, and converse says so.
				_, _ = fmt.Fprintf(w, "{\"method\":\"initialized\"}\n%s\n", bytes.TrimSpace(next))
				return refused != nil
			case method == "model/list":
				var res struct {
					Data jsontext.Value `json:"data"`
				}
				if json.Unmarshal(l.Result, &res, lenient) != nil {
					refused = errors.New("codex gave no list of models")
				}
				list = res.Data
			default:
				return false
			}
			return true
		})
	if err == nil {
		err = refused
	}
	return list, err
}

// codexModels reads the models of askCodex. Codex hides a model that it does
// not offer in its own list.
func codexModels(list jsontext.Value) ([]modelInfo, error) {
	var models []struct {
		Model       string `json:"model"`
		DisplayName string `json:"displayName"`
		Description string `json:"description"`
		Hidden      bool   `json:"hidden"`
		Efforts     []struct {
			Effort string `json:"reasoningEffort"`
		} `json:"supportedReasoningEfforts"`
	}
	if err := json.Unmarshal(list, &models, lenient); err != nil {
		return nil, fmt.Errorf("read the models of codex: %w", err)
	}
	var out []modelInfo
	for _, m := range models {
		if m.Hidden {
			continue
		}
		info := modelInfo{ID: m.Model, Name: m.DisplayName, Description: m.Description}
		for _, e := range m.Efforts {
			info.Efforts = append(info.Efforts, e.Effort)
		}
		out = append(out, info)
	}
	return out, nil
}
