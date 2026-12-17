package servo

import (
	"bufio"
	json "encoding/json/v2"
	"fmt"
	"os"
	"testing"
	"time"
)

// fakeCodexMain runs the fake codex app-server in mode, and gives its exit
// code.
//   - chat answers the requests of the start, and each turn/start with a
//     turn of the thread "t": turn/started, the message "echo: <text>" and
//     turn/completed.
//   - deaf reads nothing and sleeps for an hour.
func fakeCodexMain(mode string) int {
	if !writeFakeInfo() {
		return 9
	}
	if mode == "deaf" {
		time.Sleep(time.Hour)
		return 0
	}
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(nil, 16<<20)
	for in.Scan() {
		var m struct {
			ID     *int64 `json:"id"`
			Method string `json:"method"`
			Params struct {
				Input []struct {
					Text string `json:"text"`
				} `json:"input"`
			} `json:"params"`
		}
		if json.Unmarshal(in.Bytes(), &m) != nil || m.ID == nil {
			continue
		}
		switch m.Method {
		case "thread/start":
			fmt.Printf(`{"id":%d,"result":{"thread":{"id":"t"},"model":"fake"}}`+"\n", *m.ID)
		case "hooks/list":
			fmt.Printf(`{"id":%d,"result":{"data":[]}}`+"\n", *m.ID)
		case "turn/start":
			text, _ := json.Marshal("echo: " + m.Params.Input[0].Text)
			fmt.Printf(`{"id":%d,"result":{"turn":{"id":"u"}}}`+"\n", *m.ID)
			fmt.Println(`{"method":"turn/started","params":{"threadId":"t","turn":{"id":"u"}}}`)
			fmt.Printf(`{"method":"item/completed","params":{"threadId":"t","item":{"type":"agentMessage","id":"m","text":%s}}}`+"\n", text)
			fmt.Println(`{"method":"turn/completed","params":{"threadId":"t","turn":{"id":"u","status":"completed"}}}`)
		default:
			fmt.Printf(`{"id":%d,"result":{}}`+"\n", *m.ID)
		}
	}
	return 0
}

// fakeCodex makes this test binary the codex of a Servo in mode.
func fakeCodex(t *testing.T, mode string) func(*servo) {
	t.Helper()
	return fakeHarness(t, "codex", mode)
}
