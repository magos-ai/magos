package servo

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"log"
	"slices"
	"strings"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// codexArgs are the arguments of each Codex session: the app server on
// stdio, with the memories of Codex off.
var codexArgs = []string{"app-server", "--disable", "memories"}

// codexInstructions are the developer instructions of each Codex thread: a
// question of Codex ends its turn, so its answer comes as the next message.
const codexInstructions = "When you ask the person a question with request_user_input_async, end your turn right after it: " +
	"do not sleep or wait, and do not answer for the person. Their answer comes as the next user message."

// stepInstructions come first in the developer instructions of a step. Codex
// has no switch that takes its question tool away.
const stepInstructions = "You work on a step for another agent, which reads your last message. The person does not read along: " +
	"do not ask them with request_user_input_async. When you need an answer, end your turn with the question. "

// codexNotifications are the notifications of Codex that the adapter reads.
var codexNotifications = []string{
	"thread/status/changed", "thread/closed", "turn/started", "turn/completed", "item/started", "item/completed",
}

// codexHarness is the state of a Codex session.
type codexHarness struct {
	start         protocol.Start
	rpc           rpcClient
	thread, model string          // the main thread, and its model
	resume        bool            // thread/resume of thread in place of thread/start
	ready         bool            // the hooks of the thread are checked: a turn/start can go
	queued        []turnText      // the first message and the texts that wait for ready, in order
	turn          string          // the active turn of the main thread, or ""
	held          bool            // a turnEnded waits until no sub-agent works
	threads       map[string]bool // the other threads that are active
	agents        map[string]bool // the sub-agents of subAgentActivity that work
	resulted      map[string]bool // the sub-agents whose Agent step has its result
	asks          []*questionCall // the open messages with questions, in order
}

// turnText is a message to the main thread, with the ids of the texts and of
// the questions in it.
type turnText struct {
	text string
	ids  []uuid.UUID
}

func newCodexHarness() *codexHarness {
	return &codexHarness{threads: map[string]bool{}, agents: map[string]bool{}, resulted: map[string]bool{}}
}

// command gives codex app-server, and keeps hid, the thread of a resume.
// Codex takes no skill or plugin of Magos yet, so items stay unused.
func (c *codexHarness) command(_ string, _ sessionItems, hid string, _ *resumption) ([]string, error) {
	c.thread = hid
	return append([]string{"codex"}, codexArgs...), nil
}

// begin writes initialize. The response of each request of the start writes
// the next one: initialized and thread/start, or thread/resume at a resume,
// then hooks/list, then the turn/start of the prompt, or of the first message
// of a resume when it has one. A resume keeps the calls of re open.
func (c *codexHarness) begin(r *harnessRun, m protocol.Start, re *resumption) {
	c.start = m
	if re == nil {
		c.queued = []turnText{{text: m.Prompt, ids: []uuid.UUID{m.ID}}}
	} else {
		c.resume, c.asks = true, re.calls
		if re.text != "" {
			c.queued = []turnText{{text: re.text, ids: re.ids}}
		}
	}
	r.write(c.rpc.request("initialize", map[string]any{
		"clientInfo": map[string]any{"name": "magos", "title": "Magos", "version": "dev"},
	}))
}

// line handles a line of stdout: a request of Codex gets an error, as the
// Servo handles none, and a notification or a response goes on. Then a held
// turnEnded goes out when no sub-agent works.
func (c *codexHarness) line(r *harnessRun, b []byte) bool {
	l, err := parseRPC(b)
	if err != nil {
		log.Printf("[WARN] session %v: %v", r.sid, err)
		return true
	}
	ok := true
	switch {
	case l.Method != "" && len(l.ID) > 0:
		r.write(rpcErrorReply(l.ID, "Magos does not handle "+l.Method))
	case l.Method != "":
		ok = c.notification(r, l)
	default:
		ok = c.response(r, l)
	}
	if ok && c.held && len(c.threads) == 0 && len(c.agents) == 0 {
		c.held = false
		ok = r.emit(protocol.TurnEnded{})
	}
	return ok
}

// response handles the response to a request of the Servo.
func (c *codexHarness) response(r *harnessRun, l rpcLine) bool {
	method, ok := c.rpc.response(l)
	if !ok {
		log.Printf("[WARN] session %v: codex answered no request: %s", r.sid, l.ID)
		return true
	}
	if l.Error != nil {
		return c.refused(r, method, l.Error.Message)
	}
	switch method {
	case "initialize":
		r.write([]byte(`{"method":"initialized"}`), nil)
		method := "thread/start"
		instructions := codexInstructions
		if isStep(c.start) {
			instructions = stepInstructions + codexInstructions
		}
		params := map[string]any{"approvalPolicy": "never", "sandbox": "danger-full-access", "developerInstructions": instructions}
		if m := c.start.Model; m != nil && *m != "" {
			params["model"] = *m
		}
		if c.resume {
			// The turns of the thread give no event: the core has them.
			method, params["threadId"], params["excludeTurns"] = "thread/resume", c.thread, true
		}
		r.write(c.rpc.request(method, params))
	case "thread/start", "thread/resume":
		var res codexThread
		if err := json.Unmarshal(l.Result, &res, lenient); err != nil {
			r.emit(failed("read the thread of codex: " + err.Error()))
			return false
		}
		c.thread, c.model = res.Thread.ID, res.Model
		// The thread is the session of Codex: a restart resumes it.
		r.own(c.thread)
		r.write(c.rpc.request("hooks/list", map[string]any{"threadId": c.thread}))
	case "hooks/list":
		return c.hooks(r, l.Result)
	}
	return true
}

// refused handles the error of a response to a request of method. An error
// of the start ends the session. A refused message says so, and between
// turns ends the wait for it.
func (c *codexHarness) refused(r *harnessRun, method, message string) bool {
	switch method {
	case "initialize", "thread/start", "thread/resume", "hooks/list":
		r.emit(failed(message))
		return false
	case "turn/start":
		if !r.emit(protocol.AgentText{Text: "Codex refused the message: " + message}) {
			return false
		}
		if c.turn == "" && !c.held {
			return r.emit(protocol.TurnEnded{})
		}
	default:
		log.Printf("[WARN] session %v: codex refused %s: %s", r.sid, method, message)
	}
	return true
}

// hooks checks the hooks of the thread: each enabled hook that is neither
// trusted nor managed ends the session. Else the first turn starts, and the
// texts that waited for it go after it.
func (c *codexHarness) hooks(r *harnessRun, result jsontext.Value) bool {
	var res struct {
		Data []struct {
			Hooks  []codexHook      `json:"hooks"`
			Errors []jsontext.Value `json:"errors"`
		} `json:"data"`
	}
	if err := json.Unmarshal(result, &res, lenient); err != nil {
		r.emit(failed("read the hooks of codex: " + err.Error()))
		return false
	}
	var untrusted []string
	for _, e := range res.Data {
		for _, why := range e.Errors {
			log.Printf("[WARN] session %v: a hook of codex: %s", r.sid, why)
		}
		for _, h := range e.Hooks {
			if h.untrusted() {
				untrusted = append(untrusted, h.SourcePath)
			}
		}
	}
	if len(untrusted) > 0 {
		r.emit(failed("these hooks of Codex are not trusted: " + strings.Join(untrusted, ", ") +
			": run codex, open /hooks and trust them, then start the session again"))
		return false
	}
	c.ready = true
	for _, t := range c.queued {
		c.startTurn(r, t)
	}
	c.queued = nil
	return true
}

// notification handles a notification of Codex. Only the lines of the main
// thread give events; the status of another thread keeps the set of the
// threads that work.
func (c *codexHarness) notification(r *harnessRun, l rpcLine) bool {
	if !slices.Contains(codexNotifications, l.Method) {
		return true // the adapter reads no other notification, and their params differ
	}
	var p codexParams
	if err := json.Unmarshal(l.Params, &p, lenient); err != nil {
		log.Printf("[WARN] session %v: read %s of codex: %v", r.sid, l.Method, err)
		return true
	}
	if strings.HasPrefix(l.Method, "thread/") && p.ThreadID != c.thread {
		if p.Status.Type == "active" { // a closed thread has no status, and leaves too
			c.threads[p.ThreadID] = true
		} else {
			delete(c.threads, p.ThreadID)
		}
		return true
	}
	if p.ThreadID != c.thread {
		return true
	}
	switch l.Method {
	case "turn/started":
		c.turn, c.held = p.Turn.ID, false
		return r.emit(protocol.Started{Harness: "codex", Model: c.model})
	case "turn/completed":
		c.turn, c.held = "", true // line gives the turnEnded once no sub-agent works
		if p.Turn.Status == "failed" && p.Turn.Error != nil && p.Turn.Error.Message != "" {
			return r.emit(protocol.AgentText{Text: p.Turn.Error.Message})
		}
	case "item/started", "item/completed":
		return c.item(r, l.Method, p.Item)
	}
	return true
}

// item handles an item of the main thread: a step gives its call when it
// starts, and its result when it completes.
func (c *codexHarness) item(r *harnessRun, method string, raw jsontext.Value) bool {
	it, err := parseItem(raw)
	if err != nil {
		log.Printf("[WARN] session %v: %v", r.sid, err)
		return true
	}
	if method == "item/started" {
		if call, ok := stepCall(it, raw); ok {
			return r.emit(call)
		}
		return true
	}
	switch it.Type {
	case "agentMessage":
		return c.message(r, it)
	case "subAgentActivity":
		return c.subAgent(r, it, raw)
	}
	if res, ok := stepResult(it); ok {
		return r.emit(res)
	}
	return true
}

// message gives the questions of a message, which stay open until their
// replies, or else its text.
func (c *codexHarness) message(r *harnessRun, it codexItem) bool {
	if asked := askedOf(it); len(asked) > 0 {
		call, qs := newQuestionCall(it.ID, asked)
		c.asks = append(c.asks, call)
		for _, q := range qs {
			if !r.emit(q) {
				return false
			}
		}
		return true
	}
	if it.Text == "" {
		return true
	}
	return r.emit(protocol.AgentText{Text: it.Text})
}

// subAgent keeps the set of the sub-agents that work, and gives the Agent
// step of each: its call when it starts, and its result once, when it ends.
func (c *codexHarness) subAgent(r *harnessRun, it codexItem, raw jsontext.Value) bool {
	id := it.AgentThreadID
	switch it.Kind {
	case "started":
		c.agents[id] = true
		return r.emit(protocol.ToolCall{CallID: id, Name: "Agent", Arg: it.AgentPath, Input: string(raw)})
	case "completed", "interrupted":
		delete(c.agents, id)
		if !c.resulted[id] {
			c.resulted[id] = true
			return r.emit(protocol.ToolResult{CallID: id, IsError: it.Kind == "interrupted"})
		}
	}
	return true
}

// inbox sends each send of msgs, and keeps each reply in the message of its
// question; a message with each reply gets its answer.
func (c *codexHarness) inbox(r *harnessRun, msgs []protocol.Message) {
	for _, m := range msgs {
		switch m := m.(type) {
		case protocol.Send:
			c.send(r, turnText{text: m.Text, ids: []uuid.UUID{m.ID}})
		case protocol.Reply:
			i := slices.IndexFunc(c.asks, func(a *questionCall) bool { return slices.Contains(a.ids, m.Question) })
			if i < 0 {
				log.Printf("[INFO] reply %v changes nothing: Codex asks no such question", m.ID)
				continue
			}
			if call := c.asks[i]; call.answer(m) {
				// Codex ends its turn after a question, so its answer
				// starts the next one.
				c.asks = slices.Delete(c.asks, i, i+1)
				c.send(r, turnText{text: answerText(call), ids: call.ids})
			}
		}
	}
}

// send writes t as a message to the main thread: Codex adds it to the active
// turn, or starts a turn with it. Before ready it waits.
func (c *codexHarness) send(r *harnessRun, t turnText) {
	if !c.ready {
		c.queued = append(c.queued, t)
		return
	}
	c.startTurn(r, t)
}

// startTurn writes the turn/start of t, and marks the texts of t as written:
// no line of Codex says when a turn reads a message.
func (c *codexHarness) startTurn(r *harnessRun, t turnText) {
	params := map[string]any{"threadId": c.thread, "input": []any{map[string]any{"type": "text", "text": t.text}}}
	if e := c.start.Effort; e != nil && *e != "" {
		params["effort"] = *e
	}
	r.write(c.rpc.request("turn/start", params))
	r.wrote(t.ids...)
}

// interrupt interrupts the active turn of the main thread, when there is one.
func (c *codexHarness) interrupt(r *harnessRun) {
	if c.turn != "" {
		r.write(c.rpc.request("turn/interrupt", map[string]any{"threadId": c.thread, "turnId": c.turn}))
	}
}
