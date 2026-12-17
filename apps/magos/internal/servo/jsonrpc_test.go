package servo

import (
	"encoding/json/jsontext"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The requests of the Servo get the ids 1, 2 and on, and a response gives
// the method of its request once.
func TestRPCClient(t *testing.T) {
	var c rpcClient
	b, err := c.request("initialize", map[string]any{"a": 1})
	require.NoError(t, err)
	assert.JSONEq(t, `{"id":1,"method":"initialize","params":{"a":1}}`, string(b))
	b, err = c.request("thread/start", map[string]any{})
	require.NoError(t, err)
	assert.JSONEq(t, `{"id":2,"method":"thread/start","params":{}}`, string(b))

	resp, err := parseRPC([]byte(`{"id":2,"result":{}}`))
	require.NoError(t, err)
	method, ok := c.response(resp)
	assert.True(t, ok)
	assert.Equal(t, "thread/start", method)
	_, ok = c.response(resp)
	assert.False(t, ok, "a response for the second time")

	req, err := parseRPC([]byte(`{"id":"x","method":"m","params":{}}`))
	require.NoError(t, err)
	_, ok = c.response(req)
	assert.False(t, ok, "a request of the harness")
}

func TestRPCLines(t *testing.T) {
	b, err := rpcErrorReply(jsontext.Value("7"), "no")
	require.NoError(t, err)
	assert.JSONEq(t, `{"id":7,"error":{"code":-32601,"message":"no"}}`, string(b))
	b, err = rpcNotification("initialized", nil)
	require.NoError(t, err)
	assert.JSONEq(t, `{"method":"initialized"}`, string(b))
}
