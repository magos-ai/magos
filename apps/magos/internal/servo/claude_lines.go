package servo

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// lenient reads and writes each JSON of Claude Code: Claude Code can cut a
// text inside a UTF-16 pair and write its half as an escape, which becomes
// U+FFFD.
var lenient = jsontext.AllowInvalidUTF8(true)

// claudeLine is the part of a line of stdout of Claude Code that the adapter
// reads.
type claudeLine struct {
	Type            string  `json:"type"`
	Subtype         string  `json:"subtype"`
	Model           string  `json:"model"`
	ParentToolUseID *string `json:"parent_tool_use_id"`
	Message         struct {
		Content jsontext.Value `json:"content"`
	} `json:"message"`
	RequestID string `json:"request_id"`
	Request   struct {
		Subtype   string         `json:"subtype"`
		ToolName  string         `json:"tool_name"`
		Input     jsontext.Value `json:"input"`
		ToolUseID string         `json:"tool_use_id"`
	} `json:"request"`
}

// parseLine reads a line of stdout of Claude Code.
func parseLine(b []byte) (claudeLine, error) {
	var l claudeLine
	if err := json.Unmarshal(b, &l, lenient); err != nil {
		return l, fmt.Errorf("read a line of claude: %w", err)
	}
	return l, nil
}

// contentBlock is a block of the content of a message.
type contentBlock struct {
	Type      string         `json:"type"`
	Text      string         `json:"text"`
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Input     jsontext.Value `json:"input"`
	ToolUseID string         `json:"tool_use_id"`
	Content   jsontext.Value `json:"content"`
	IsError   bool           `json:"is_error"`
}

// claudeEvents turns lines into events. asks holds the ids of the
// AskUserQuestion calls: their tool_use and tool_result give no event.
type claudeEvents struct{ asks map[string]bool }

// events gives the events of l: Started at each init, AgentText, ToolCall and
// ToolResult for the blocks of the main agent, and TurnEnded at each result.
// A line of a sub-agent and each other line give none.
func (c *claudeEvents) events(l claudeLine) []protocol.EventBody {
	if l.ParentToolUseID != nil {
		return nil
	}
	switch {
	case l.Type == "system" && l.Subtype == "init":
		return []protocol.EventBody{protocol.Started{Harness: "claude", Model: l.Model}}
	case l.Type == "result":
		return []protocol.EventBody{protocol.TurnEnded{}}
	case l.Type != "assistant" && l.Type != "user":
		return nil
	}
	// The content of a message of the person is a text, not blocks.
	var blocks []contentBlock
	if json.Unmarshal(l.Message.Content, &blocks, lenient) != nil {
		return nil
	}
	var out []protocol.EventBody
	for _, b := range blocks {
		switch {
		case b.Type == "text" && l.Type == "assistant":
			out = append(out, protocol.AgentText{Text: b.Text})
		case b.Type == "tool_use" && b.Name == "AskUserQuestion":
			if c.asks == nil {
				c.asks = map[string]bool{}
			}
			c.asks[b.ID] = true
		case b.Type == "tool_use":
			out = append(out, protocol.ToolCall{CallID: b.ID, Name: b.Name, Arg: toolArg(b.Name, b.Input), Input: string(b.Input)})
		case b.Type == "tool_result" && c.asks[b.ToolUseID]:
			delete(c.asks, b.ToolUseID)
		case b.Type == "tool_result":
			out = append(out, protocol.ToolResult{CallID: b.ToolUseID, Output: resultText(b.Content), IsError: b.IsError})
		}
	}
	return out
}

// resultText gives the text of the content of a tool result: the text, or
// its text blocks joined with a newline.
func resultText(content jsontext.Value) string {
	var text string
	if json.Unmarshal(content, &text, lenient) == nil {
		return text
	}
	var blocks []contentBlock
	if json.Unmarshal(content, &blocks, lenient) != nil {
		return ""
	}
	var texts []string
	for _, b := range blocks {
		if b.Type == "text" {
			texts = append(texts, b.Text)
		}
	}
	return strings.Join(texts, "\n")
}

// argKeys gives the key of the main argument of each tool that has one.
var argKeys = map[string]string{
	"Bash": "command", "Read": "file_path", "Write": "file_path", "Edit": "file_path",
	"NotebookEdit": "notebook_path", "Glob": "pattern", "Grep": "pattern", "WebFetch": "url",
	"WebSearch": "query", "Agent": "description", "Skill": "skill",
}

// toolArg gives the main argument of a call of the tool name, and "" when it
// has none.
func toolArg(name string, input jsontext.Value) string {
	key := argKeys[name]
	if key == "" {
		return ""
	}
	var fields map[string]jsontext.Value
	if json.Unmarshal(input, &fields, lenient) != nil {
		return ""
	}
	var arg string
	if json.Unmarshal(fields[key], &arg, lenient) != nil {
		return ""
	}
	return arg
}

// askQuestion is a question of an AskUserQuestion call.
type askQuestion struct {
	Question string `json:"question"`
	Header   string `json:"header"`
	Options  []struct {
		Label       string `json:"label"`
		Description string `json:"description"`
	} `json:"options"`
	MultiSelect bool `json:"multiSelect"`
}

// askCall is an open AskUserQuestion call.
type askCall struct {
	requestID string
	input     map[string]jsontext.Value
	questions []askQuestion
	ids       []uuid.UUID
	replies   map[uuid.UUID]protocol.Reply
}

// newAskCall reads a can_use_tool request of AskUserQuestion, and gives the
// call and its questions, in order. The suffix " (Recommended)" of a label
// becomes the mark of its option.
func newAskCall(l claudeLine) (*askCall, []protocol.Question, error) {
	c := &askCall{requestID: l.RequestID, replies: map[uuid.UUID]protocol.Reply{}}
	if err := json.Unmarshal(l.Request.Input, &c.input, lenient); err != nil {
		return nil, nil, fmt.Errorf("read the input of AskUserQuestion: %w", err)
	}
	if err := json.Unmarshal(c.input["questions"], &c.questions, lenient); err != nil {
		return nil, nil, fmt.Errorf("read the questions of AskUserQuestion: %w", err)
	}
	if len(c.questions) == 0 {
		return nil, nil, errors.New("AskUserQuestion asks no question")
	}
	callID := l.Request.ToolUseID
	qs := make([]protocol.Question, 0, len(c.questions))
	for _, q := range c.questions {
		ev := protocol.Question{ID: uuid.NewV7(), Header: q.Header, Text: q.Question, Form: protocol.FreeText{}, CallID: &callID}
		if len(q.Options) > 0 {
			choice := protocol.Choice{Multiple: q.MultiSelect, FreeText: true}
			for _, o := range q.Options {
				label, recommended := strings.CutSuffix(o.Label, " (Recommended)")
				choice.Options = append(choice.Options, protocol.Option{Label: label, Description: o.Description, Recommended: recommended})
			}
			ev.Form = choice
		}
		c.ids = append(c.ids, ev.ID)
		qs = append(qs, ev)
	}
	return c, qs, nil
}

// answer keeps r, a reply to a question of c, and reports whether each
// question of c has its reply. A reply to another question changes nothing.
// An index out of the options of its question is logged, and the response
// skips it.
func (c *askCall) answer(r protocol.Reply) bool {
	i := slices.Index(c.ids, r.Question)
	if i < 0 {
		return false
	}
	q := c.questions[i]
	for _, o := range r.Options {
		if o < 0 || o >= int64(len(q.Options)) {
			log.Printf("[WARN] the reply to %s names the option %d, which it does not have", q.Question, o)
		}
	}
	c.replies[r.Question] = r
	return len(c.replies) == len(c.ids)
}

// response gives the control_response line that answers c: its input, with
// the answers by question, and the text of a reply with options as its
// notes. An answer holds the full labels of the chosen options, joined with
// ", ", or with no option the text of the reply.
func (c *askCall) response() ([]byte, error) {
	answers := map[string]string{}
	notes := map[string]map[string]string{}
	for i, q := range c.questions {
		r := c.replies[c.ids[i]]
		var labels []string
		for _, o := range r.Options {
			if o >= 0 && o < int64(len(q.Options)) {
				labels = append(labels, q.Options[o].Label)
			}
		}
		text := ""
		if r.Text != nil {
			text = *r.Text
		}
		answers[q.Question] = text
		if len(labels) > 0 {
			answers[q.Question] = strings.Join(labels, ", ")
			if text != "" {
				notes[q.Question] = map[string]string{"notes": text}
			}
		}
	}
	input := maps.Clone(c.input)
	var err error
	if input["answers"], err = json.Marshal(answers, lenient); err != nil {
		return nil, fmt.Errorf("write the answers: %w", err)
	}
	if len(notes) > 0 {
		if input["annotations"], err = json.Marshal(notes, lenient); err != nil {
			return nil, fmt.Errorf("write the notes: %w", err)
		}
	}
	all, err := json.Marshal(input, lenient)
	if err != nil {
		return nil, fmt.Errorf("write the input: %w", err)
	}
	return allowLine(c.requestID, all)
}

// userLine gives the line of a user message with text.
func userLine(text string) ([]byte, error) {
	return marshalLine(map[string]any{
		"type":    "user",
		"message": map[string]any{"role": "user", "content": text},
		// A message of the main agent, in the session of the process.
		"parent_tool_use_id": nil, "session_id": "",
	})
}

// allowLine gives the control_response that allows the request requestID,
// with input.
func allowLine(requestID string, input jsontext.Value) ([]byte, error) {
	return marshalLine(map[string]any{"type": "control_response", "response": map[string]any{
		"subtype": "success", "request_id": requestID,
		"response": map[string]any{"behavior": "allow", "updatedInput": input},
	}})
}

// errorLine gives the control_response that refuses the request requestID,
// with why.
func errorLine(requestID, why string) ([]byte, error) {
	return marshalLine(map[string]any{"type": "control_response", "response": map[string]any{
		"subtype": "error", "request_id": requestID, "error": why,
	}})
}

// interruptLine gives a control_request that interrupts the turn, with a new
// request id.
func interruptLine() ([]byte, error) {
	return marshalLine(map[string]any{
		"type": "control_request", "request_id": uuid.NewV7().String(),
		"request": map[string]any{"subtype": "interrupt"},
	})
}

// marshalLine encodes v as one line of JSON, with no newline.
func marshalLine(v any) ([]byte, error) {
	b, err := json.Marshal(v, lenient)
	if err != nil {
		return nil, fmt.Errorf("write a line for claude: %w", err)
	}
	return b, nil
}
