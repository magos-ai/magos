package protocol

import (
	"bytes"
	"errors"
	"io"
	"math"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sendOfSize gives a Send whose line, without its \n, is n bytes long.
func sendOfSize(t *testing.T, n int) Send {
	t.Helper()
	m := Send{ID: uuid.New(), Session: uuid.New()}
	empty, err := Marshal(m)
	require.NoError(t, err)
	m.Text = strings.Repeat("a", n-len(empty))
	return m
}

func TestReadsALineAtTheLimit(t *testing.T) {
	m := sendOfSize(t, MaxMessageBytes)
	var buf bytes.Buffer
	require.NoError(t, NewWriter(&buf).Write(m))
	require.Equal(t, MaxMessageBytes+1, buf.Len(), "line length")
	got, err := NewReader(&buf).Read()
	require.NoError(t, err)
	require.Equal(t, m, got, "the message read differs from the message written")
}

func TestRefusesALinePastTheLimit(t *testing.T) {
	m := sendOfSize(t, MaxMessageBytes+1)
	line, err := Marshal(m)
	require.NoError(t, err)
	_, err = NewReader(bytes.NewReader(append(line, '\n'))).Read()
	require.ErrorIs(t, err, ErrTooLong)
	// A long line with no \n before EOF is refused too.
	_, err = NewReader(bytes.NewReader(line)).Read()
	require.ErrorIs(t, err, ErrTooLong, "no \\n")
}

func TestWriterRefusesALinePastTheLimit(t *testing.T) {
	var buf bytes.Buffer
	err := NewWriter(&buf).Write(sendOfSize(t, MaxMessageBytes+1))
	require.ErrorIs(t, err, ErrTooLong)
	require.Zero(t, buf.Len(), "bytes the writer wrote")
}

func TestReadsUnknownAndMalformed(t *testing.T) {
	r := NewReader(strings.NewReader("{\"t\":\"later\"}\n{\"t\":\n{\"t\":\"later\"}"))
	m, err := r.Read()
	require.NoError(t, err)
	require.Equal(t, UnknownMessage{Tag: "later"}, m)
	_, err = r.Read()
	require.Error(t, err, "want a decode error")
	require.NotErrorIs(t, err, ErrTooLong)
	require.NotErrorIs(t, err, io.EOF)
	// The last line has no \n, and it is still a line.
	m, err = r.Read()
	require.NoError(t, err)
	require.Equal(t, UnknownMessage{Tag: "later"}, m)
	// io.EOF comes as it is, not wrapped, as io.Reader gives it.
	_, err = r.Read()
	require.ErrorIs(t, err, io.EOF)
	require.NoError(t, errors.Unwrap(err), "io.EOF is not wrapped")
}

func TestConcurrentWritesStayWhole(t *testing.T) {
	var buf bytes.Buffer
	w := NewWriter(&buf)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 100 {
				assert.NoError(t, w.Write(Send{ID: uuid.New(), Session: uuid.New(), Text: "hello"}))
			}
		})
	}
	wg.Wait()
	r := NewReader(&buf)
	for i := range 800 {
		_, err := r.Read()
		require.NoError(t, err, "message %d", i)
	}
	_, err := r.Read()
	require.ErrorIs(t, err, io.EOF)
}

func TestEntryOfTheLargestBodyFits(t *testing.T) {
	servo, session := uuid.New(), uuid.New()
	body := AgentText{}
	empty, err := Marshal(body)
	require.NoError(t, err)
	body.Text = strings.Repeat("a", MaxBodyBytes-len(empty))
	line, err := Marshal(body)
	require.NoError(t, err)
	require.Len(t, line, MaxBodyBytes, "body bytes")
	m := LogEntry{Seq: math.MaxInt64, At: math.MaxInt64, Servo: &servo, Session: &session, Body: body}
	require.NoError(t, NewWriter(io.Discard).Write(m))
}
