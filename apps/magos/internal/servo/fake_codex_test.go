package servo

import (
	"bufio"
	json "encoding/json/v2"
	"fmt"
	"os"
	"time"
)

// fakeCodexMain runs the fake codex app-server in mode, and gives its exit
// code.
//   - chat answers the requests of the start, and of a resume of the thread
//     "t", and each turn/start with a turn of "t": turn/started, the message
//     "echo: <text>" and turn/completed. A resume of another thread gets an
//     error. It keeps each line that it reads in requests.jsonl.
//   - deaf reads nothing and sleeps for an hour.
func fakeCodexMain(mode string) int {
	if !writeFakeInfo() {
		return 9
	}
	if mode == "deaf" {
		time.Sleep(time.Hour)
		return 0
	}
	requests, err := os.OpenFile("requests.jsonl", os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return 9
	}
	defer requests.Close()
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(nil, 16<<20)
	for in.Scan() {
		_, _ = fmt.Fprintf(requests, "%s\n", in.Bytes()) // A line that is not kept fails the test that reads it.
		var m struct {
			ID     *int64 `json:"id"`
			Method string `json:"method"`
			Params struct {
				ThreadID string `json:"threadId"`
				Input    []struct {
					Text string `json:"text"`
				} `json:"input"`
			} `json:"params"`
		}
		if json.Unmarshal(in.Bytes(), &m) != nil || m.ID == nil {
			continue
		}
		switch {
		case m.Method == "thread/resume" && m.Params.ThreadID != "t":
			fmt.Printf(`{"id":%d,"error":{"code":-32600,"message":"no rollout found for thread id %s"}}`+"\n", *m.ID, m.Params.ThreadID)
		case m.Method == "thread/start" || m.Method == "thread/resume":
			fmt.Printf(`{"id":%d,"result":{"thread":{"id":"t"},"model":"fake"}}`+"\n", *m.ID)
		case m.Method == "hooks/list":
			fmt.Printf(`{"id":%d,"result":{"data":[]}}`+"\n", *m.ID)
		case m.Method == "turn/start":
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
