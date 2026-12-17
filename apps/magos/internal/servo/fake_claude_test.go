package servo

import (
	"bufio"
	json "encoding/json/v2"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// fakeClaudeMain runs the fake claude in mode, and gives its exit code.
//   - chat answers each user message with init, "echo: <content>" and a
//     result; "flood" gets 16 texts of 256 KiB first. An interrupt gets a
//     result of error_during_execution.
//   - deaf reads nothing and sleeps for an hour.
//   - exit3 writes two lines to stderr and exits with 3.
func fakeClaudeMain(mode string) int {
	if !writeFakeInfo() {
		return 9
	}
	switch mode {
	case "deaf":
		time.Sleep(time.Hour)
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

// fakeClaude makes this test binary the claude of a Servo in mode.
func fakeClaude(t *testing.T, mode string) func(*servo) {
	t.Helper()
	return fakeHarness(t, "claude", mode)
}
