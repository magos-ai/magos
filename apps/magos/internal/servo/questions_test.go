package servo

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// A call gives the events of its questions, waits for a reply to each, and
// gives each answer with the labels as the harness offered them.
func TestQuestionCall(t *testing.T) {
	call, qs := newQuestionCall("c1", []askedQuestion{
		{Text: "Which greeting?", Options: []askedOption{{Label: "hello (Recommended)"}, {Label: "hi"}}},
		{Text: "Name?"},
	})
	require.Len(t, qs, 2)
	assert.Equal(t, "Which greeting?", qs[0].Text)
	options := []protocol.Option{{Label: "hello", Recommended: true}, {Label: "hi"}}
	assert.Equal(t, protocol.Choice{Options: options, FreeText: true}, qs[0].Form)
	assert.Equal(t, protocol.FreeText{}, qs[1].Form)
	assert.Equal(t, "c1", *qs[0].CallID)
	assert.Equal(t, "c1", *qs[1].CallID)

	assert.False(t, call.answer(protocol.Reply{Question: qs[0].ID, Options: []int64{0, 7}, Text: new("twice")}), "one reply of two")
	assert.True(t, call.answer(protocol.Reply{Question: qs[1].ID, Text: new("Ivy")}), "each reply")
	answer, note := call.answerOf(0)
	assert.Equal(t, "hello (Recommended)", answer)
	assert.Equal(t, "twice", note)
	answer, note = call.answerOf(1)
	assert.Equal(t, "Ivy", answer)
	assert.Empty(t, note)
}
