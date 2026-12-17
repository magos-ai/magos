package servo

import (
	"bufio"
	json "encoding/json/v2"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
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

// fakeClaudeMain runs the fake claude in mode, and gives its exit code.
//   - chat answers each user message with init, "echo: <content>" and a
//     result; "flood" gets 16 texts of 256 KiB first. An interrupt gets a
//     result of error_during_execution.
//   - deaf starts two children, as the tools of a harness: one writes the
//     file termed at SIGTERM and then ends, and one ignores SIGTERM and
//     holds stderr. It reads nothing and sleeps for an hour.
//   - numb ignores SIGTERM, reads nothing and sleeps for an hour.
//   - leaves starts a child that ignores SIGTERM and holds stderr, and ends
//     at its first line of stdin.
//   - tidy starts a child that writes the file termed 50 ms after SIGTERM,
//     and ends at its first line of stdin.
//   - exit3 writes two lines to stderr and exits with 3.
func fakeClaudeMain(mode string) int {
	scripts := childScripts[mode]
	children := startChildren(scripts...)
	if mode == "numb" {
		// Before fake.json: a stop that comes after it finds SIGTERM ignored.
		signal.Ignore(syscall.SIGTERM)
	}
	if len(children) != len(scripts) || !writeFakeInfo(children...) {
		return 9
	}
	switch mode {
	case "deaf", "numb":
		time.Sleep(time.Hour)
		return 0
	case "leaves", "tidy":
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n') // Its end is the end of the fake, as is an error.
		return 0
	case "exit3":
		fmt.Fprint(os.Stderr, "first\nboom\n")
		return 3
	}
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
			fmt.Println(`{"type":"system","subtype":"init","model":"fake"}`)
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

// startChildren starts /bin/sh with each script, with the stderr of the fake,
// and gives their pids once each has set its trap. It stops at the first
// child that does not start.
func startChildren(scripts ...string) []int {
	var pids []int
	for _, script := range scripts {
		c := exec.Command("/bin/sh", "-c", script)
		c.Stderr = os.Stderr
		out, err := c.StdoutPipe()
		if err != nil || c.Start() != nil {
			return pids
		}
		if _, err := bufio.NewReader(out).ReadString('\n'); err != nil {
			return pids
		}
		pids = append(pids, c.Process.Pid)
	}
	return pids
}
