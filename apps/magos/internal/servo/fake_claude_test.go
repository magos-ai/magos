package servo

import (
	"bufio"
	"cmp"
	json "encoding/json/v2"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The scripts of the children of the fake: each prints a line once its trap
// is set.
const (
	// trapping holds no stderr, and takes 50 ms to clean up. It sleeps in
	// the background: sh runs a trap only after a command in the foreground
	// ends, but at once in a wait.
	trapping = `exec 2>/dev/null; trap 'sleep 0.05; echo > termed; exit 0' TERM; echo; while :; do sleep 1 & wait $!; done`
	ignoring = `trap '' TERM; echo; exec /bin/sleep 3600`
)

// childScripts gives the scripts of the children that each mode starts.
var childScripts = map[string][]string{"deaf": {trapping, ignoring}, "leaves": {ignoring}, "tidy": {trapping}}

// strayModes gives the modes of the strays that each mode starts.
var strayModes = map[string][]string{"deaf": {"tidy", "stubborn"}, "strays": {"tidy", "stubborn"}}

// fakeClaudeMain runs the fake claude in mode, and gives its exit code.
//   - chat answers each user message with init, "echo: <content>" and a
//     result; "flood" gets 16 texts of 256 KiB first. An interrupt gets a
//     result of error_during_execution. Its init line is initLine. With
//     MAGOS_FAKE_TERM_CODE, it handles SIGTERM and exits with that code, as
//     Claude Code exits with 143 and Codex with 0.
//   - deaf starts two children, as the tools of a harness: one writes the
//     file termed at SIGTERM and then ends, and one ignores SIGTERM and
//     holds stderr. It starts two strays too, tidy and stubborn (strayMain).
//     It reads nothing and sleeps for an hour.
//   - numb ignores SIGTERM, reads nothing and sleeps for an hour.
//   - leaves starts a child that ignores SIGTERM and holds stderr, and exits
//     with 1 at its first line of stdin: an exit with 0 would wait for the
//     stop of the Servo, as at a SIGTERM to Codex.
//   - tidy starts a child that writes the file termed 50 ms after SIGTERM,
//     and exits with 1 at its first line of stdin.
//   - strays starts the two strays of deaf, and exits with 1 at its first
//     line of stdin.
//   - exit3 writes two lines to stderr and exits with 3.
//   - lost writes that it finds no session of its --resume to stderr, as
//     Claude Code does, and exits with 1.
//   - scribble writes the file of its last argument, with its folders,
//     again and again until a signal ends it, as a harness writes into its
//     tree. It writes no fake.json.
func fakeClaudeMain(mode string) int {
	if mode == "scribble" {
		path := os.Args[len(os.Args)-1]
		for {
			// A write that fails, as while a start removes the tree, comes again.
			_ = os.MkdirAll(filepath.Dir(path), 0o700)
			_ = os.WriteFile(path, nil, 0o600)
		}
	}
	scripts := childScripts[mode]
	strays := strayModes[mode]
	children := append(startChildren(scripts...), startStrays(strays...)...)
	if mode == "numb" {
		// Before fake.json: a stop that comes after it finds SIGTERM ignored.
		signal.Ignore(syscall.SIGTERM)
	}
	if code, err := strconv.Atoi(os.Getenv("MAGOS_FAKE_TERM_CODE")); err == nil {
		// Before fake.json: a SIGTERM that comes after it finds the handler.
		terms := make(chan os.Signal, 1)
		signal.Notify(terms, syscall.SIGTERM)
		go func() {
			<-terms
			os.Exit(code)
		}()
	}
	if len(children) != len(scripts)+len(strays) || !writeFakeInfo(children...) {
		return 9
	}
	switch mode {
	case "deaf", "numb":
		time.Sleep(time.Hour)
		return 0
	case "leaves", "tidy", "strays":
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n') // Its end is the end of the fake, as is an error.
		return 1
	case "exit3":
		fmt.Fprint(os.Stderr, "first\nboom\n")
		return 3
	case "lost":
		fmt.Fprintf(os.Stderr, "No conversation found with session ID: %s\n", os.Args[len(os.Args)-1])
		return 1
	}
	initText := initLine()
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(nil, 16<<20)
	for in.Scan() {
		var m struct {
			Type    string `json:"type"`
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			Request struct {
				Subtype string `json:"subtype"`
			} `json:"request"`
		}
		if json.Unmarshal(in.Bytes(), &m) != nil {
			continue
		}
		switch {
		case m.Type == "user":
			fmt.Println(initText)
			if m.Message.Content == "flood" {
				// More than the pipes hold, while the fake reads nothing.
				flood, _ := json.Marshal(strings.Repeat("x", 256<<10))
				for range 16 {
					fmt.Printf(`{"type":"assistant","parent_tool_use_id":null,"message":{"content":[{"type":"text","text":%s}]}}`+"\n", flood)
				}
			}
			text, _ := json.Marshal("echo: " + m.Message.Content)
			fmt.Printf(`{"type":"assistant","parent_tool_use_id":null,"message":{"content":[{"type":"text","text":%s}]}}`+"\n", text)
			fmt.Println(`{"type":"result","subtype":"success"}`)
		case m.Type == "control_request" && m.Request.Subtype == "interrupt":
			fmt.Println(`{"type":"result","subtype":"error_during_execution"}`)
		}
	}
	return 0
}

// initLine gives the init line of chat: a plugin of Claude Code itself, the
// plugin of each --plugin-dir, by the name of its plugin.json, unless
// MAGOS_FAKE_DROP_PLUGINS is 1, a plugin of the claude.ai account when
// MAGOS_FAKE_SYNCED is 1, and a connector of the account when
// MAGOS_FAKE_CONNECTOR is 1. A server of --mcp-config is there as magos, unless
// MAGOS_FAKE_DROP_MCP is 1.
func initLine() string {
	plugins := []map[string]string{{"name": "b", "path": "builtin", "source": "b@builtin"}}
	if os.Getenv("MAGOS_FAKE_SYNCED") == "1" {
		plugins = append(plugins, map[string]string{"name": "x", "source": "x@synced"})
	}
	for i, arg := range os.Args[:len(os.Args)-1] {
		if arg != "--plugin-dir" || os.Getenv("MAGOS_FAKE_DROP_PLUGINS") == "1" {
			continue
		}
		dir := os.Args[i+1]
		var manifest struct {
			Name string `json:"name"`
		}
		b, _ := os.ReadFile(filepath.Join(dir, ".claude-plugin", "plugin.json")) // A missing name fails the check of the test.
		_ = json.Unmarshal(b, &manifest)
		plugins = append(plugins, map[string]string{"name": manifest.Name, "path": dir, "source": manifest.Name + "@inline"})
	}
	line := map[string]any{"type": "system", "subtype": "init", "model": "fake", "plugins": plugins, "mcp_servers": []any{}}
	if os.Getenv("MAGOS_FAKE_CONNECTOR") == "1" {
		line["mcp_servers"] = []map[string]string{{"name": "claude.ai Mail", "status": "pending", "source": "claudeai"}}
	}
	if drop := os.Getenv("MAGOS_FAKE_DROP_MCP"); slices.Contains(os.Args, "--mcp-config") && drop != "1" {
		line["mcp_servers"] = []map[string]string{{"name": "magos", "status": cmp.Or(drop, "connected"), "source": "dynamic"}}
	}
	b, _ := json.Marshal(line) // A map of strings always marshals.
	return string(b)
}

// startChildren starts /bin/sh with each script, with the stderr of the fake,
// and gives their pids once each has set its trap. It stops at the first
// child that does not start.
func startChildren(scripts ...string) []int {
	var pids []int
	for _, script := range scripts {
		c := exec.Command("/bin/sh", "-c", script)
		c.Stderr = os.Stderr
		if startReady(c) != nil {
			return pids
		}
		pids = append(pids, c.Process.Pid)
	}
	return pids
}
