package core

import (
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// wantInspect reads the inspection that the core forwards to the Servo.
func (p *peer) wantInspect() protocol.Inspect {
	p.t.Helper()
	m, ok := p.next().(protocol.Inspect)
	require.True(p.t, ok, "got %#v, want an inspect", m)
	return m
}

// wantResult reads the next result and checks its outcome and reason.
func (p *peer) wantResult(id uuid.UUID, outcome protocol.Outcome, reason string) {
	p.t.Helper()
	r, ok := p.answer().(protocol.CommandResult)
	require.True(p.t, ok, "the answer is not a result")
	require.Equal(p.t, id, r.ID, "the id of the result")
	require.Equal(p.t, outcome, r.Outcome, "the outcome")
	if reason != "" {
		require.NotNil(p.t, r.Reason, "the reason")
		require.Equal(p.t, reason, *r.Reason, "the reason")
	}
}

const inspectSource = "https://example.com/a/b.git"

func TestInspectIsForwarded(t *testing.T) {
	fx := fetched(t)
	sv, _ := servo(t, fx.sock, fx.v, resume{harnesses: &[]string{"claude"}})
	id := uuid.NewV7()
	path, ref, from := "plugins/x", "main", strings.Repeat("a", 40)
	fx.c.send(protocol.Inspect{ID: id, Source: inspectSource, Path: &path, Ref: &ref, From: &from})
	got := sv.wantInspect()
	require.NotEqual(t, id, got.ID, "the id of the client is forwarded")
	require.Nil(t, got.Servo, "the Servo is not named")
	require.Equal(t, inspectSource, got.Source)
	require.Equal(t, &path, got.Path)
	require.Equal(t, &ref, got.Ref)
	require.Equal(t, &from, got.From)
	commit, kind := strings.Repeat("b", 40), "plugin"
	sv.send(protocol.Inspected{ID: got.ID, Commit: &commit, Kind: &kind})
	same(t, fx.c.answer(), protocol.Inspected{ID: id, Commit: &commit, Kind: &kind})
	fx.c.wantResult(id, protocol.OutcomeDone, "")
}

// An inspection that names no Servo goes to the Servo of the first id, as a
// list of a connector goes.
func TestInspectGoesToTheLowestServo(t *testing.T) {
	fx := fetched(t)
	servo(t, fx.sock, uuid.NewV7(), resume{harnesses: &[]string{"claude"}})
	// fx.v is older.
	sv, _ := servo(t, fx.sock, fx.v, resume{harnesses: &[]string{"claude"}})
	id := uuid.NewV7()
	fx.c.send(protocol.Inspect{ID: id, Source: inspectSource})
	got := sv.wantInspect()
	sv.send(protocol.Inspected{ID: got.ID})
	same(t, fx.c.answer(), protocol.Inspected{ID: id})
	fx.c.wantResult(id, protocol.OutcomeDone, "")
}

// A Servo of a build from before inspections takes none: the next one
// that can does.
func TestInspectSkipsAServoThatCannotInspect(t *testing.T) {
	fx := fetched(t)
	// fx.v is older, and its Servo names no harnesses.
	servo(t, fx.sock, fx.v, resume{})
	sv, _ := servo(t, fx.sock, uuid.NewV7(), resume{harnesses: &[]string{"claude"}})
	id := uuid.NewV7()
	fx.c.send(protocol.Inspect{ID: id, Source: inspectSource})
	got := sv.wantInspect()
	sv.send(protocol.Inspected{ID: got.ID})
	same(t, fx.c.answer(), protocol.Inspected{ID: id})
	fx.c.wantResult(id, protocol.OutcomeDone, "")
}

func TestInspectError(t *testing.T) {
	fx := fetched(t)
	sv, _ := servo(t, fx.sock, fx.v, resume{harnesses: &[]string{"claude"}})
	id := uuid.NewV7()
	fx.c.send(protocol.Inspect{ID: id, Source: inspectSource})
	got := sv.wantInspect()
	why := "no such ref"
	sv.send(protocol.Inspected{ID: got.ID, Error: &why})
	same(t, fx.c.answer(), protocol.Inspected{ID: id, Error: &why})
	fx.c.wantResult(id, protocol.OutcomeUnavailable, why)
}

func TestInspectEnds(t *testing.T) {
	t.Run("the Servo closes", func(t *testing.T) {
		fx := fetched(t)
		sv, _ := servo(t, fx.sock, fx.v, resume{harnesses: &[]string{"claude"}})
		id := uuid.NewV7()
		fx.c.send(protocol.Inspect{ID: id, Source: inspectSource})
		sv.wantInspect()
		sv.conn.Close()
		fx.c.wantResult(id, protocol.OutcomeUnavailable, "the Servo went away")
	})
	t.Run("the client closes", func(t *testing.T) {
		logs := captureLog(t)
		fx := fetched(t)
		sv, _ := servo(t, fx.sock, fx.v, resume{harnesses: &[]string{"claude"}})
		fx.c.send(protocol.Inspect{ID: uuid.NewV7(), Source: inspectSource})
		got := sv.wantInspect()
		fx.c.conn.Close()
		// The core drops the fetch when it sees the close of the client.
		time.Sleep(200 * time.Millisecond)
		sv.send(protocol.Inspected{ID: got.ID})
		require.Eventually(t, func() bool { return logs.count("[WARN]") == 1 }, 5*time.Second, 10*time.Millisecond)
	})
	t.Run("a part names an inspection", func(t *testing.T) {
		logs := captureLog(t)
		fx := fetched(t)
		sv, _ := servo(t, fx.sock, fx.v, resume{harnesses: &[]string{"claude"}})
		id := uuid.NewV7()
		fx.c.send(protocol.Inspect{ID: id, Source: inspectSource})
		got := sv.wantInspect()
		sv.send(protocol.Part{ID: got.ID, Data: []byte("x"), Last: true})
		sv.send(protocol.Inspected{ID: got.ID})
		same(t, fx.c.answer(), protocol.Inspected{ID: id})
		require.Equal(t, 1, logs.count("[WARN]"), "the part is dropped with one warning")
	})
}

func TestInspectRefusedAndUnavailable(t *testing.T) {
	fx := fetched(t)
	bad := func(s string) *string { return &s }
	const badRef = "the ref is not a branch, a tag or a commit"
	for _, tc := range map[string]struct {
		m   protocol.Inspect
		why string
	}{
		"bad source": {protocol.Inspect{Source: "https://token@example.com/a.git"}, "the source holds a login"},
		"ref dash":   {protocol.Inspect{Source: inspectSource, Ref: bad("-x")}, badRef},
		"ref space":  {protocol.Inspect{Source: inspectSource, Ref: bad("a b")}, badRef},
		"ref long":   {protocol.Inspect{Source: inspectSource, Ref: bad(strings.Repeat("a", 257))}, badRef},
		"short from": {protocol.Inspect{Source: inspectSource, From: bad("abc")}, "from is not a full commit id"},
		"bad path":   {protocol.Inspect{Source: inspectSource, Path: bad("../x")}, "the path is not a folder inside the repository"},
	} {
		tc.m.ID = uuid.NewV7()
		fx.c.send(tc.m)
		fx.c.wantResult(tc.m.ID, protocol.OutcomeRefused, tc.why)
	}
	id := uuid.NewV7()
	fx.c.send(protocol.Inspect{ID: id, Source: inspectSource})
	fx.c.wantResult(id, protocol.OutcomeUnavailable, "no Servo is connected")

	servo(t, fx.sock, fx.v, resume{})
	fx.c.send(protocol.Inspect{ID: id, Source: inspectSource})
	fx.c.wantResult(id, protocol.OutcomeUnavailable, "the Servo cannot inspect a link: update it")
}
