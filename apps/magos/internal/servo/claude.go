package servo

import (
	json "encoding/json/v2"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// claudeArgs are the arguments of each Claude Code session, before
// --settings: stream-json both ways, the settings of the project alone, with
// no setting, plugin, skill or MCP server of the person's own setup, and the
// questions of AskUserQuestion through stdio.
var claudeArgs = []string{
	"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
	"--setting-sources", "project",
	"--permission-mode", "bypassPermissions", "--permission-prompt-tool", "stdio", "--permission-prompts", "host",
}

// claudeHarness is the state of a Claude Code session.
type claudeHarness struct {
	events claudeEvents
	// calls holds the open AskUserQuestion calls by their request ids, and a
	// call of a process before a restart, which has no request id, by the id
	// of its first question.
	calls map[string]*askCall
	// plugins holds the names of the plugins that command gave: each init
	// line must list them.
	plugins []string
	// hid is the session of Claude Code that command gave.
	hid string
	// start is the start of the session.
	start protocol.Start
	// self is the path of this program, and core the socket of the core: the
	// agent of a task gets its tools from them.
	self, core string
	// begun is true once an init line came.
	begun bool
}

// command gives claude with claudeArgs, the settings that turn off the
// plugins that the checkout in dir turns on, a --plugin-dir for each plugin
// of items, and one --add-dir for a folder with a link to each skill of
// items, as .claude/skills/<name>. The agent of a task gets the MCP server with
// the tools of Magos too, and a step cannot ask the person: its question goes to
// the agent. The session of Claude Code is hid: a start
// makes it with --session-id, and a resume reads it again with --resume.
func (c *claudeHarness) command(dir string, items sessionItems, hid string, re *resumption) ([]string, error) {
	argv := append(append([]string{"claude"}, claudeArgs...), "--settings", claudeSettings(checkoutPlugins(dir)))
	skills := filepath.Join(items.dir, "skills")
	linked := false
	for _, t := range items.trees {
		if t.kind == "plugin" {
			argv = append(argv, "--plugin-dir", t.dir)
			c.plugins = append(c.plugins, t.name)
			continue
		}
		link := filepath.Join(skills, ".claude", "skills", t.name)
		if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
			return nil, fmt.Errorf("make the folder of the skills: %w", err)
		}
		if err := os.Symlink(t.dir, link); err != nil {
			return nil, fmt.Errorf("link the skill %s: %w", t.name, err)
		}
		linked = true
	}
	if linked {
		argv = append(argv, "--add-dir", skills)
	}
	argv = append(argv, modelArgs(c.start)...)
	switch {
	case leads(c.start):
		argv = append(argv, "--mcp-config", toolsConfig(c.self, c.core, c.start.Session))
	case isStep(c.start):
		argv = append(argv, "--disallowedTools=AskUserQuestion")
	}
	c.hid = hid
	if re != nil {
		return append(argv, "--resume", hid), nil
	}
	return append(argv, "--session-id", hid), nil
}

// begin writes the prompt of a start. A resume writes its first message, when
// it has one, and keeps its calls, which get their answers as user messages:
// Claude Code reads such an answer after a restart.
func (c *claudeHarness) begin(r *harnessRun, m protocol.Start, re *resumption) {
	if re == nil {
		r.write(userLine(m.Prompt))
		r.wrote(m.ID)
		return
	}
	for _, call := range re.calls {
		c.calls[call.ids[0].String()] = &askCall{questionCall: call}
	}
	if re.text != "" {
		r.write(userLine(c.withOpenQuestion(re.text)))
		r.wrote(re.ids...)
	}
}

// line handles a line of stdout. It reports false when an event did not fit,
// which ended the session.
func (c *claudeHarness) line(r *harnessRun, b []byte) bool {
	l, err := parseLine(b)
	if err != nil {
		log.Printf("[WARN] session %v: %v", r.sid, err)
		return true
	}
	if l.Type == "system" && l.Subtype == "init" {
		if why := c.unloaded(l); why != "" {
			r.emit(failed(why))
			return false
		}
		c.checkTools(l)
		// Claude Code has its session from its first init.
		r.own(c.hid)
	}
	switch {
	case l.Type == "control_request" && l.Request.Subtype == "can_use_tool" && l.Request.ToolName == "AskUserQuestion":
		call, qs, err := newAskCall(l)
		if err != nil {
			r.write(errorLine(l.RequestID, err.Error()))
			return true
		}
		c.calls[l.RequestID] = call
		for _, q := range qs {
			if !r.emit(q) {
				return false
			}
		}
	case l.Type == "control_request" && l.Request.Subtype == "can_use_tool":
		r.write(allowLine(l.RequestID, l.Request.Input))
	case l.Type == "control_request":
		r.write(errorLine(l.RequestID, "Magos does not handle "+l.Request.Subtype))
	case l.Type == "control_cancel_request":
		// The questions stay open in the core: v1 has no event that takes a
		// question back. A reply to one of them changes nothing.
		if call := c.calls[l.RequestID]; call != nil {
			r.withdrawn(call.ids...)
		}
		delete(c.calls, l.RequestID)
	default:
		for _, ev := range c.events.events(l) {
			if !r.emit(ev) {
				return false
			}
		}
	}
	return true
}

// unloaded gives why the init line l shows a session that the Servo did not
// set up: a plugin of c.plugins that did not load; a plugin of this
// computer, as of the claude.ai account, which is neither a --plugin-dir
// (@inline) nor a part of Claude Code (@builtin); or a connector of the
// claude.ai account, which a Claude Code that does not know
// disableClaudeAiConnectors gives. It gives "" for a session as set up.
func (c *claudeHarness) unloaded(l claudeLine) string {
	loaded := map[string]bool{}
	for _, p := range l.Plugins {
		loaded[p.Name] = true
	}
	for _, name := range c.plugins {
		if !loaded[name] {
			return "Claude Code did not load the plugin " + name
		}
	}
	for _, p := range l.Plugins {
		if !strings.HasSuffix(p.Source, "@inline") && !strings.HasSuffix(p.Source, "@builtin") {
			return "Claude Code gave the session the plugin " + p.Name + " of this computer: update Claude Code"
		}
	}
	for _, srv := range l.MCPServers {
		if srv.Source == "claudeai" {
			return "Claude Code gave the session the connector " + srv.Name + " of the claude.ai account: update Claude Code"
		}
	}
	return ""
}

// withOpenQuestion gives the text of a user message, with stillOpenText at its
// end while a call of the process before a restart waits for the person. Claude
// Code lost that call: the message starts a turn, which would ask again or
// choose the answer itself.
func (c *claudeHarness) withOpenQuestion(text string) string {
	for _, call := range c.calls {
		if call.requestID == "" {
			return text + "\n\n" + stillOpenText
		}
	}
	return text
}

// inbox writes each send of msgs as a user message, and keeps each reply in
// the call of its question; a call with each reply gets its answer.
func (c *claudeHarness) inbox(r *harnessRun, msgs []protocol.Message) {
	for _, m := range msgs {
		switch m := m.(type) {
		case protocol.Send:
			r.write(userLine(c.withOpenQuestion(m.Text)))
			r.wrote(m.ID)
		case protocol.Reply:
			key, call := c.callOf(m.Question)
			if call == nil {
				log.Printf("[INFO] reply %v changes nothing: Claude Code took its question back", m.ID)
				continue
			}
			if call.answer(m) {
				delete(c.calls, key)
				if call.requestID == "" {
					r.write(userLine(c.withOpenQuestion(answerText(call.questionCall))))
				} else {
					r.write(call.response())
				}
				r.wrote(call.ids...)
			}
		}
	}
}

// callOf gives the open call that holds the question q, with its key in
// c.calls, or nil.
func (c *claudeHarness) callOf(q uuid.UUID) (string, *askCall) {
	for key, call := range c.calls {
		if slices.Contains(call.ids, q) {
			return key, call
		}
	}
	return "", nil
}

func (*claudeHarness) interrupt(r *harnessRun) {
	r.write(interruptLine())
}

// claudeSettings gives the --settings of a session: no auto-memory, no
// connector of the claude.ai account, and the plugins of off, each false.
func claudeSettings(off map[string]bool) string {
	settings := struct {
		AutoMemoryEnabled         bool            `json:"autoMemoryEnabled"`
		DisableClaudeAiConnectors bool            `json:"disableClaudeAiConnectors"`
		EnabledPlugins            map[string]bool `json:"enabledPlugins,omitempty"`
	}{DisableClaudeAiConnectors: true, EnabledPlugins: off}
	// Deterministic sorts the keys of the map. A struct of bools and a map of
	// valid strings always marshals.
	b, _ := json.Marshal(settings, json.Deterministic(true))
	return string(b)
}

// modelArgs gives the model and the effort that the start m names. The = keeps
// each one a value: a name that starts with a dash is no flag.
func modelArgs(m protocol.Start) []string {
	var args []string
	if m.Model != nil && *m.Model != "" {
		args = append(args, "--model="+*m.Model)
	}
	if m.Effort != nil && *m.Effort != "" {
		args = append(args, "--effort="+*m.Effort)
	}
	return args
}

// toolsConfig gives the --mcp-config of the agent sid: the server with the
// tools of Magos, which this program, self, runs. alwaysLoad gives the agent
// its tools at the start, and not only after a search for them.
func toolsConfig(self, core string, sid uuid.UUID) string {
	type server struct {
		Type       string   `json:"type"`
		Command    string   `json:"command"`
		Args       []string `json:"args"`
		AlwaysLoad bool     `json:"alwaysLoad"`
	}
	config := struct {
		Servers map[string]server `json:"mcpServers"`
	}{map[string]server{toolsServer: {
		Type: "stdio", Command: self, Args: []string{"mcp", "--core", core, "--session", sid.String()}, AlwaysLoad: true,
	}}}
	b, _ := json.Marshal(config) // Paths and ids always marshal.
	return string(b)
}

// toolsServer is the name of the MCP server with the tools of Magos.
const toolsServer = "magos"

// checkTools logs when the first init line l of the agent of a task shows no
// tools of Magos. The agent works on without them.
func (c *claudeHarness) checkTools(l claudeLine) {
	first := !c.begun
	c.begun = true
	if !first || !leads(c.start) {
		return
	}
	for _, srv := range l.MCPServers {
		if srv.Name == toolsServer && srv.Status == "connected" {
			return
		}
	}
	log.Printf("[WARN] session %v: Claude Code did not start the tools of Magos: the agent works with none", c.start.Session)
}

// checkoutPlugins gives each plugin that .claude/settings.json of the
// checkout in dir turns on, as false: the setting that turns it off.
// With no file, or a file that is not such JSON, it gives none: Claude Code turns on nothing from it either.
func checkoutPlugins(dir string) map[string]bool {
	b, err := os.ReadFile(filepath.Join(dir, ".claude", "settings.json"))
	if err != nil {
		return nil
	}
	var settings struct {
		EnabledPlugins map[string]bool `json:"enabledPlugins"`
	}
	if json.Unmarshal(b, &settings) != nil {
		return nil
	}
	off := map[string]bool{}
	for name, enabled := range settings.EnabledPlugins {
		if enabled {
			off[name] = false
		}
	}
	return off
}

// asksInTurn reports whether the harness of m waits inside its turn for the
// answer to its question. Claude Code does, and so does the script: at a
// question step it waits for the reply, and then runs the next steps with
// no turnEnded. Codex does not: its question ends its turn, and its model
// can work on after it.
func asksInTurn(m protocol.Start) bool {
	return m.Harness == "claude" || m.Harness == "script"
}

// startHid gives the harness id of a start of the run of m, with id as the
// session id of Claude Code, which command gives as --session-id. Another
// harness gets "": Codex gives its thread id later.
func startHid(m protocol.Start, id uuid.UUID) string {
	if m.Harness != "claude" {
		return ""
	}
	return id.String()
}
