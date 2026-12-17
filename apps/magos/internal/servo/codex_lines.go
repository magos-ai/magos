package servo

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"strings"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// codexParams is the part of the params of a notification of Codex that the
// adapter reads.
type codexParams struct {
	ThreadID string         `json:"threadId"`
	Turn     codexTurn      `json:"turn"`
	Item     jsontext.Value `json:"item"`
	Status   struct {
		Type string `json:"type"`
	} `json:"status"`
}

// codexTurn is the part of a turn that the adapter reads.
type codexTurn struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// codexThread is the part of the response of thread/start that the adapter
// reads.
type codexThread struct {
	Thread struct {
		ID string `json:"id"`
	} `json:"thread"`
	Model string `json:"model"`
}

// codexHook is a hook of Codex, as hooks/list gives it.
type codexHook struct {
	Enabled     bool   `json:"enabled"`
	TrustStatus string `json:"trustStatus"`
	SourcePath  string `json:"sourcePath"`
}

// untrusted reports whether the hook runs with no trust of the person: it is
// enabled, and neither trusted nor managed.
func (h codexHook) untrusted() bool {
	return h.Enabled && h.TrustStatus != "trusted" && h.TrustStatus != "managed"
}

// codexItem is the part of an item of a thread that the adapter reads. Each
// kind of item fills in its own fields.
type codexItem struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	Text      string `json:"text"`
	Questions []struct {
		Title   string   `json:"title"`
		Options []string `json:"options"`
	} `json:"questions"`
	Command        string `json:"command"`
	CommandActions []struct {
		Command string `json:"command"`
	} `json:"commandActions"`
	AggregatedOutput string `json:"aggregatedOutput"`
	ExitCode         *int64 `json:"exitCode"`
	Status           string `json:"status"`
	Changes          []struct {
		Path string `json:"path"`
	} `json:"changes"`
	Server string `json:"server"`
	Tool   string `json:"tool"`
	Result *struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"result"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
	Query         string `json:"query"`
	Kind          string `json:"kind"`
	AgentThreadID string `json:"agentThreadId"`
	AgentPath     string `json:"agentPath"`
}

// parseItem reads an item of a thread.
func parseItem(raw jsontext.Value) (codexItem, error) {
	var it codexItem
	if err := json.Unmarshal(raw, &it, lenient); err != nil {
		return it, fmt.Errorf("read an item of codex: %w", err)
	}
	return it, nil
}

// stepCall gives the toolCall of a step at its item/started, with the item as
// its input. It reports false for an item that is no step.
func stepCall(it codexItem, raw jsontext.Value) (protocol.ToolCall, bool) {
	var name, arg string
	switch it.Type {
	case "commandExecution":
		name, arg = "Shell", it.Command
		if len(it.CommandActions) == 1 {
			arg = it.CommandActions[0].Command
		}
	case "fileChange":
		name = "Edit"
		if len(it.Changes) > 0 {
			arg = it.Changes[0].Path
		}
	case "mcpToolCall":
		name = it.Server + "/" + it.Tool
	case "webSearch":
		name, arg = "WebSearch", it.Query
	case "collabAgentToolCall":
		name, arg = "Agent", it.Tool
	default:
		return protocol.ToolCall{}, false
	}
	return protocol.ToolCall{CallID: it.ID, Name: name, Arg: arg, Input: string(raw)}, true
}

// stepResult gives the toolResult of a step at its item/completed. It reports
// false for an item that is no step.
func stepResult(it codexItem) (protocol.ToolResult, bool) {
	r := protocol.ToolResult{CallID: it.ID}
	switch it.Type {
	case "commandExecution":
		r.Output = it.AggregatedOutput
		r.IsError = it.Status != "completed" || it.ExitCode != nil && *it.ExitCode != 0
	case "fileChange":
		r.IsError = it.Status != "completed"
	case "mcpToolCall":
		// A tool that gave an error has a result, and its call failed.
		r.IsError = it.Status == "failed" || it.Error != nil
		switch {
		case it.Error != nil:
			r.Output = it.Error.Message
		case it.Result != nil:
			var texts []string
			for _, c := range it.Result.Content {
				if c.Type == "text" {
					texts = append(texts, c.Text)
				}
			}
			r.Output = strings.Join(texts, "\n")
		}
	case "webSearch":
	case "collabAgentToolCall":
		r.IsError = it.Status == "failed"
	default:
		return protocol.ToolResult{}, false
	}
	return r, true
}

// askedOf gives the questions of an agentMessage, and none when it asks none.
func askedOf(it codexItem) []askedQuestion {
	qs := make([]askedQuestion, 0, len(it.Questions))
	for _, q := range it.Questions {
		aq := askedQuestion{Text: q.Title}
		for _, label := range q.Options {
			aq.Options = append(aq.Options, askedOption{Label: label})
		}
		qs = append(qs, aq)
	}
	return qs
}

// answerText gives the user message that answers c: for each question a line
// "<title>: <answer>", and after it "Note: <note>" when it has a note.
func answerText(c *questionCall) string {
	var lines []string
	for i, q := range c.questions {
		answer, note := c.answerOf(i)
		lines = append(lines, q.Text+": "+answer)
		if note != "" {
			lines = append(lines, "Note: "+note)
		}
	}
	return strings.Join(lines, "\n")
}
