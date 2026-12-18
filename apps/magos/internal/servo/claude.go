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
	// calls holds the open AskUserQuestion calls by their request ids.
	calls map[string]*askCall
	// plugins holds the names of the plugins that command gave: each init
	// line must list them.
	plugins []string
}

// command gives claude with claudeArgs, the settings that turn off the
// plugins that the checkout in dir turns on, a --plugin-dir for each plugin
// of items, and one --add-dir for a folder with a link to each skill of
// items, as .claude/skills/<name>.
func (c *claudeHarness) command(m protocol.Start, dir string, items sessionItems) ([]string, error) {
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
	return append(argv, "--session-id", m.Session.String()), nil
}

func (*claudeHarness) begin(r *harnessRun, m protocol.Start) {
	r.write(userLine(m.Prompt))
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
		// question back.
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

// inbox writes each send of msgs as a user message, and keeps each reply in
// the call of its question; a call with each reply gets its answer.
func (c *claudeHarness) inbox(r *harnessRun, msgs []protocol.Message) {
	for _, m := range msgs {
		switch m := m.(type) {
		case protocol.Send:
			r.write(userLine(m.Text))
		case protocol.Reply:
			call := c.callOf(m.Question)
			if call == nil {
				log.Printf("[INFO] reply %v changes nothing: Claude Code took its question back", m.ID)
				continue
			}
			if call.answer(m) {
				r.write(call.response())
				delete(c.calls, call.requestID)
			}
		}
	}
}

// callOf gives the open call that holds the question q, or nil.
func (c *claudeHarness) callOf(q uuid.UUID) *askCall {
	for _, call := range c.calls {
		if slices.Contains(call.ids, q) {
			return call
		}
	}
	return nil
}

func (*claudeHarness) interrupt(r *harnessRun) {
	r.write(interruptLine())
}

// claudeSettings gives the --settings of a session: no auto-memory, no
// connector of the claude.ai account, and each plugin of off turned off.
func claudeSettings(off []string) string {
	settings := struct {
		AutoMemoryEnabled         bool            `json:"autoMemoryEnabled"`
		DisableClaudeAiConnectors bool            `json:"disableClaudeAiConnectors"`
		EnabledPlugins            map[string]bool `json:"enabledPlugins,omitempty"`
	}{DisableClaudeAiConnectors: true}
	for _, p := range off {
		if settings.EnabledPlugins == nil {
			settings.EnabledPlugins = map[string]bool{}
		}
		settings.EnabledPlugins[p] = false
	}
	// Deterministic sorts the keys of the map. A struct of bools and a map of
	// valid strings always marshals.
	b, _ := json.Marshal(settings, json.Deterministic(true))
	return string(b)
}

// checkoutPlugins gives the sorted plugins that .claude/settings.json of the
// checkout in dir turns on. With no file, or a file that is not such JSON, it
// gives none: Claude Code turns on nothing from it either.
func checkoutPlugins(dir string) []string {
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
	var on []string
	for name, enabled := range settings.EnabledPlugins {
		if enabled {
			on = append(on, name)
		}
	}
	slices.Sort(on)
	return on
}
