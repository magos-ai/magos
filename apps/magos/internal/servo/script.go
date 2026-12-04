package servo

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"slices"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// Step is one step of a scripted session. The prompt of a session of
// the harness "script" is a JSON array of steps.
type Step struct {
	Step    string           `json:"step"`             // text, tool, file, link, question, turn, end
	Text    string           `json:"text,omitzero"`    // text, question, end
	Name    string           `json:"name,omitzero"`    // tool
	Arg     string           `json:"arg,omitzero"`     // tool
	Output  string           `json:"output,omitzero"`  // tool
	Size    int64            `json:"size,omitzero"`    // file
	URL     string           `json:"url,omitzero"`     // link
	Title   string           `json:"title,omitzero"`   // link
	Header  string           `json:"header,omitzero"`  // question
	Choice  *protocol.Choice `json:"choice,omitzero"`  // question; absent for a text question
	Attach  bool             `json:"attach,omitzero"`  // question: attach the last file of the session
	Outcome protocol.Ending  `json:"outcome,omitzero"` // end
}

// kinds are the kinds of the steps.
var kinds = []string{"text", "tool", "file", "link", "question", "turn", "end"}

// outcomes are the outcomes that a step can name. An end with none is done.
var outcomes = []protocol.Ending{"", protocol.EndingDone, protocol.EndingFailed, protocol.EndingCancelled}

// parseScript reads the steps of a prompt, and checks each of them before the
// first one runs. A step of an unknown kind, a size below 0 and an unknown
// outcome make the prompt no script.
func parseScript(prompt string) ([]Step, error) {
	var steps []Step
	if err := protocol.Unmarshal([]byte(prompt), &steps); err != nil {
		return nil, fmt.Errorf("read the steps: %w", err)
	}
	for i, st := range steps {
		switch {
		case !slices.Contains(kinds, st.Step):
			return nil, fmt.Errorf("step %d has the unknown kind %q", i+1, st.Step)
		case st.Size < 0:
			return nil, fmt.Errorf("step %d has the size %d, below 0", i+1, st.Size)
		case !slices.Contains(outcomes, st.Outcome):
			return nil, fmt.Errorf("step %d has the unknown outcome %q", i+1, st.Outcome)
		}
	}
	return steps, nil
}

// script runs the steps of the session sid. Each step goes to the harness log
// as one line of JSON, and then gives its events. A question waits for its
// reply, and a turn for a send. The script ends after an end or its last
// step, at a stop, at an event that does not fit, and when the Servo stops.
func (s *servo) script(ctx context.Context, sid uuid.UUID, ses *session, steps []Step) {
	logFile, err := os.OpenFile(s.logPath(sid), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		s.emit(sid, failed(err.Error()))
		return
	}
	defer logFile.Close()
	if !s.emit(sid, protocol.Started{Harness: "script", Model: "script"}) {
		return
	}
	var last []protocol.Attachment
	for i, st := range steps {
		if s.stopped(ctx, sid) {
			return
		}
		line, err := protocol.Marshal(st)
		if err == nil {
			_, err = logFile.Write(append(line, '\n'))
		}
		var events []protocol.EventBody
		if err == nil {
			events, err = s.events(ctx, st, i+1, last)
		}
		if err != nil {
			// A stop during a file step ends the step with the error of ctx.
			if !s.stopped(ctx, sid) {
				s.emit(sid, failed(err.Error()))
			}
			return
		}
		for _, b := range events {
			if !s.emit(sid, b) {
				return
			}
			if f, ok := b.(protocol.FileRef); ok {
				last = []protocol.Attachment{f}
			}
		}
		switch st.Step {
		case "end":
			return
		case "question", "turn":
			select {
			case <-ses.got:
				// The script takes only the signal: awaits let in only the
				// forward that it waits for.
				s.take(ses)
			case <-ctx.Done():
				s.stopped(ctx, sid)
				return
			}
		}
	}
	// A stop during the last step comes after the check at the top of the loop.
	if !s.stopped(ctx, sid) {
		s.emit(sid, protocol.Ended{Outcome: protocol.EndingDone})
	}
}

// events makes the events of st, the step n of its script, from 1. A file
// step writes its file first, and stops when ctx ends. last is the last file
// of the session, as an attachment.
func (s *servo) events(ctx context.Context, st Step, n int, last []protocol.Attachment) ([]protocol.EventBody, error) {
	call := fmt.Sprintf("call-%d", n)
	switch st.Step {
	case "text":
		return []protocol.EventBody{protocol.AgentText{Text: st.Text}}, nil
	case "tool":
		return []protocol.EventBody{
			protocol.ToolCall{CallID: call, Name: st.Name, Arg: st.Arg, Input: "{}"},
			protocol.ToolResult{CallID: call, Output: st.Output},
		}, nil
	case "file":
		ref, err := s.writeFile(ctx, fmt.Sprintf("file-%d.bin", n), st.Size)
		return []protocol.EventBody{ref}, err
	case "link":
		return []protocol.EventBody{protocol.LinkRef{ID: uuid.NewV7(), URL: st.URL, Title: st.Title}}, nil
	case "question":
		q := protocol.Question{ID: uuid.NewV7(), Header: st.Header, Text: st.Text, Form: protocol.FreeText{}, CallID: &call}
		if st.Choice != nil {
			q.Form = *st.Choice
		}
		if st.Attach {
			q.Attachments = last
		}
		return []protocol.EventBody{q}, nil
	case "turn":
		return []protocol.EventBody{protocol.TurnEnded{}}, nil
	}
	return []protocol.EventBody{protocol.Ended{Outcome: cmp.Or(st.Outcome, protocol.EndingDone), Text: st.Text}}, nil
}
