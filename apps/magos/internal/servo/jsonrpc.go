package servo

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
)

// rpcNoMethod is the JSON-RPC code of a method that the other side does not
// handle.
const rpcNoMethod = -32601

// rpcLine is a line of JSON-RPC 2.0 with no jsonrpc field, as codex
// app-server writes it: a request has an id and a method, a notification a
// method, and a response an id.
type rpcLine struct {
	ID     jsontext.Value `json:"id,omitzero"`
	Method string         `json:"method,omitzero"`
	Params jsontext.Value `json:"params,omitzero"`
	Result jsontext.Value `json:"result,omitzero"`
	Error  *rpcError      `json:"error,omitzero"`
}

// rpcError is the error of a response.
type rpcError struct {
	Code    int64  `json:"code"`
	Message string `json:"message"`
}

// rpcClient gives the requests of the Servo the ids 1, 2, 3 and on, and
// keeps the method of each one that waits for its response.
type rpcClient struct {
	next    int64
	pending map[int64]string
}

// parseRPC reads a line of JSON-RPC.
func parseRPC(b []byte) (rpcLine, error) {
	var l rpcLine
	if err := json.Unmarshal(b, &l, lenient); err != nil {
		return l, fmt.Errorf("read a line of JSON-RPC: %w", err)
	}
	return l, nil
}

// request gives the line of a request of method with params, and keeps it
// until its response.
func (c *rpcClient) request(method string, params any) ([]byte, error) {
	c.next++
	if c.pending == nil {
		c.pending = map[int64]string{}
	}
	c.pending[c.next] = method
	return marshalLine(struct {
		ID     int64  `json:"id"`
		Method string `json:"method"`
		Params any    `json:"params,omitzero"`
	}{c.next, method, params})
}

// response gives the method of the request that l answers, and forgets it.
// It reports false when l answers no request of c.
func (c *rpcClient) response(l rpcLine) (string, bool) {
	if l.Method != "" || len(l.ID) == 0 {
		return "", false
	}
	var id int64
	if json.Unmarshal(l.ID, &id) != nil {
		return "", false
	}
	method, ok := c.pending[id]
	delete(c.pending, id)
	return method, ok
}

// rpcNotification gives the line of a notification of method with params.
func rpcNotification(method string, params any) ([]byte, error) {
	return marshalLine(struct {
		Method string `json:"method"`
		Params any    `json:"params,omitzero"`
	}{method, params})
}

// rpcErrorReply gives the line that answers the request id of the other side
// with an error: the Servo does not handle its method.
func rpcErrorReply(id jsontext.Value, message string) ([]byte, error) {
	return marshalLine(struct {
		ID    jsontext.Value `json:"id"`
		Error rpcError       `json:"error"`
	}{id, rpcError{Code: rpcNoMethod, Message: message}})
}
