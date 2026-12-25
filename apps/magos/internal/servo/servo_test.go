package servo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"runtime/pprof"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// waitLimit is how long a test waits for a thing to happen. Under the race
// detector, a runner of CI can take more than 5 s for a step that takes a
// second on a fast Mac. A test waits this long only when it fails.
const waitLimit = 60 * time.Second

// shortDir makes a folder with a short path, as a socket in it needs: a
// socket in t.TempDir() on macOS can pass 103 bytes. It is a copy of the
// helper of internal/core: a test package of its own for five lines is not
// worth it.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "mg")
	require.NoError(t, err)
	// A role that the test stops can still hold a file here for a moment, and
	// a folder left in /tmp fails no test.
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// newTestServo makes a Servo of cfg, and closes its servo.db when the test
// ends: only run closes it, and many tests never run the Servo.
func newTestServo(t *testing.T, cfg Config) *servo {
	t.Helper()
	s, err := newServo(cfg)
	require.NoError(t, err)
	t.Cleanup(func() { s.store.Close() })
	return s
}

// startServo runs a Servo of cfg, in a new data folder when cfg has no Dir.
// Each of sets changes the Servo before it runs. Its log goes to the output
// of the test, unless the test captured the log first. stop ends its ctx: run must then return nil within waitLimit, with no
// goroutine of the Servo left. The cleanup of the test calls stop.
func startServo(t *testing.T, cfg Config, sets ...func(*servo)) (*servo, func()) {
	t.Helper()
	if cfg.Dir == "" {
		cfg.Dir = t.TempDir()
	}
	if log.Writer() == os.Stderr {
		captureLog(t)
	}
	s := newTestServo(t, cfg)
	// Each end of a harness waits termWait: a short one keeps the tests fast.
	s.termWait = 200 * time.Millisecond
	for _, set := range sets {
		set(s)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- s.run(ctx) }()
	// stop asserts and returns: a require ends the test inside OnceFunc,
	// and OnceFunc then panics.
	stop := sync.OnceFunc(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				assert.Fail(t, "run must return nil when ctx ends", "%v", err)
				return
			}
		case <-time.After(waitLimit):
			assert.Fail(t, "run still runs after its ctx ended", "limit %v", waitLimit)
			return
		}
		var stacks strings.Builder
		if err := pprof.Lookup("goroutine").WriteTo(&stacks, 1); err != nil {
			assert.Fail(t, "write the goroutines", "%v", err)
			return
		}
		assert.NotContains(t, stacks.String(), "servo.(*servo).", "a goroutine of the Servo runs after run returned")
	})
	t.Cleanup(stop)
	return s, stop
}

// fakeCore takes the place of the core: a listener on a socket. core is the
// id that its welcomes give: a Servo takes a welcome of another id as the
// welcome of another core.
type fakeCore struct {
	t    *testing.T
	ln   *net.UnixListener
	sock string
	core uuid.UUID
}

// listen starts a fake core on a new socket in a shortDir.
func listen(t *testing.T) *fakeCore {
	t.Helper()
	return listenAt(t, filepath.Join(shortDir(t), "magos.sock"))
}

// listenAt starts a fake core on sock.
func listenAt(t *testing.T, sock string) *fakeCore {
	t.Helper()
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: sock, Net: "unix"})
	require.NoError(t, err)
	t.Cleanup(func() { ln.Close() })
	return &fakeCore{t: t, ln: ln, sock: sock, core: uuid.NewV7()}
}

// accept takes the next connection of the Servo, and reads its hello. It
// fails the test after waitLimit.
func (f *fakeCore) accept() (*peer, protocol.Hello) {
	f.t.Helper()
	require.NoError(f.t, f.ln.SetDeadline(time.Now().Add(waitLimit)))
	nc, err := f.ln.Accept()
	require.NoError(f.t, err, "no connection of the Servo")
	f.t.Cleanup(func() { nc.Close() })
	p := &peer{t: f.t, conn: nc, r: protocol.NewReader(nc), w: protocol.NewWriter(nc), core: f.core}
	m := p.next()
	h, ok := m.(protocol.Hello)
	require.True(f.t, ok, "want a hello, got %#v", m)
	require.Equal(f.t, protocol.RoleServo, h.Role, "role of the hello")
	require.EqualValues(f.t, protocol.Version, h.Version, "version of the hello")
	require.NotNil(f.t, h.Servo, "the hello of a Servo has an id")
	return p, h
}

// peer is one connection of the Servo, on the side of the fake core.
type peer struct {
	t    *testing.T
	conn net.Conn
	r    *protocol.Reader
	w    *protocol.Writer
	core uuid.UUID // the id of the fake core
}

func (p *peer) send(m protocol.Message) {
	p.t.Helper()
	require.NoError(p.t, p.w.Write(m))
}

// sendLine writes line and its \n as they are.
func (p *peer) sendLine(line string) {
	p.t.Helper()
	_, err := io.WriteString(p.conn, line+"\n")
	require.NoError(p.t, err)
}

// next reads the next message, and fails the test after waitLimit.
func (p *peer) next() protocol.Message {
	p.t.Helper()
	require.NoError(p.t, p.conn.SetReadDeadline(time.Now().Add(waitLimit)))
	m, err := p.r.Read()
	require.NoError(p.t, err, "no message")
	return m
}

// closed reports whether the Servo closes the connection within waitLimit. It
// drops the messages that come before the close.
func (p *peer) closed() bool {
	p.t.Helper()
	require.NoError(p.t, p.conn.SetReadDeadline(time.Now().Add(waitLimit)))
	for {
		if _, err := p.r.Read(); err != nil {
			return !errors.Is(err, os.ErrDeadlineExceeded)
		}
	}
}

// welcome answers the hello with stored, and waits until the Servo takes
// it. A test emits only after it, as a session starts only after a welcome.
func (p *peer) welcome(s *servo, stored int64) {
	p.t.Helper()
	p.send(protocol.Welcome{Version: protocol.Version, Core: p.core, Stored: stored})
	require.Eventually(p.t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.conn != nil
	}, waitLimit, time.Millisecond, "the Servo takes no welcome")
}

// event reads the next message, which must be the event seq.
func (p *peer) event(seq int64) protocol.Event {
	p.t.Helper()
	m := p.next()
	ev, ok := m.(protocol.Event)
	require.True(p.t, ok, "want event %d, got %#v", seq, m)
	require.Equal(p.t, seq, ev.Seq, "seq of the event")
	return ev
}

// logBuf takes the log of a Servo. The Servo writes it while the test reads
// it, so a mutex guards it.
type logBuf struct {
	mu sync.Mutex
	b  strings.Builder
}

// captureLog sends the standard log, with no time, to the output of the test
// and to the buffer that it gives, until the test ends. A test calls it before
// it starts a Servo, so the Servo stops before the log goes back.
func captureLog(t *testing.T) *logBuf {
	t.Helper()
	logs := &logBuf{}
	out, flags := log.Writer(), log.Flags()
	log.SetOutput(io.MultiWriter(t.Output(), logs))
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(out)
		log.SetFlags(flags)
	})
	return logs
}

func (l *logBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n, err := l.b.Write(p)
	if err != nil {
		return n, fmt.Errorf("write the log: %w", err)
	}
	return n, nil
}

// count gives the number of lines that start with prefix.
func (l *logBuf) count(prefix string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for line := range strings.Lines(l.b.String()) {
		if strings.HasPrefix(line, prefix) {
			n++
		}
	}
	return n
}

// A line that is not a message closes the connection, with a line in the
// log, and the Servo dials again.
func TestBadLineFromTheCore(t *testing.T) {
	f := listen(t)
	logs := captureLog(t)
	startServo(t, Config{Core: f.sock})
	first, _ := f.accept()
	first.sendLine(`{"t":`)
	require.True(t, first.closed(), "the connection stays open after a bad line")
	f.accept()
	assert.Equal(t, 1, logs.count("[WARN] closed: the core: "), "closed lines in the log")
}

// The id stays in <Dir>/id: a new Servo on the same folder sends the same
// id.
func TestIDStays(t *testing.T) {
	f := listen(t)
	dir := t.TempDir()
	_, stop := startServo(t, Config{Dir: dir, Core: f.sock})
	_, first := f.accept()
	stop()
	startServo(t, Config{Dir: dir, Core: f.sock})
	_, second := f.accept()
	id := *first.Servo
	require.NotEqual(t, uuid.Nil(), id, "the id is not nil")
	require.Equal(t, id, *second.Servo, "the id stays")
	b, err := os.ReadFile(filepath.Join(dir, "id"))
	require.NoError(t, err)
	require.Contains(t, string(b), first.Servo.String(), "the file id")
}

// A file id that holds no id stops the Servo, and stays as it is: the core
// knows the old id, and a new id would make each session of it lost.
func TestIDFileWithNoID(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "id")
	require.NoError(t, os.WriteFile(path, []byte("not an id\n"), 0o600))
	_, err := newServo(Config{Dir: dir})
	require.ErrorContains(t, err, path, "newServo must name the file")
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "not an id\n", string(b), "the file holds what it held")
}

// The first welcome sets the next number to stored + 1. The hello before it
// has no last, as the Servo has given no number.
func TestNumbersStartAfterStored(t *testing.T) {
	f := listen(t)
	s, _ := startServo(t, Config{Core: f.sock})
	p, h := f.accept()
	require.Nil(t, h.Last, "the hello has no last before the first number")
	p.welcome(s, 41)
	sid := uuid.NewV7()
	texts := []string{"a", "b", "c"}
	before := time.Now().UnixMilli()
	for _, text := range texts {
		require.True(t, s.emit(sid, protocol.AgentText{Text: text}), "emit")
	}
	after := time.Now().UnixMilli()
	for i, text := range texts {
		ev := p.event(int64(42 + i))
		require.Equal(t, sid, ev.Session, "session of event %d", ev.Seq)
		require.Equal(t, protocol.EventBody(protocol.AgentText{Text: text}), ev.Body, "body of event %d", ev.Seq)
		require.GreaterOrEqual(t, ev.At, before, "time of event %d", ev.Seq)
		require.LessOrEqual(t, ev.At, after, "time of event %d", ev.Seq)
	}
}

// After each welcome the Servo drops the events up to stored, and sends the
// rest in order. The hello gives last, the highest number given.
func TestResendAfterWelcome(t *testing.T) {
	f := listen(t)
	s, _ := startServo(t, Config{Core: f.sock})
	first, _ := f.accept()
	first.welcome(s, 0)
	sid := uuid.NewV7()
	for range 3 {
		s.emit(sid, protocol.AgentText{Text: "a"})
	}
	for seq := range int64(3) {
		first.event(seq + 1)
	}
	first.conn.Close()

	second, h := f.accept()
	require.NotNil(t, h.Last, "the hello has last")
	require.EqualValues(t, 3, *h.Last, "last of the hello")
	second.welcome(s, 2)
	second.event(3)
	// Event 3 comes once: the next event is the one emitted now.
	s.emit(sid, protocol.AgentText{Text: "b"})
	second.event(4)
}

// An ack drops each event up to its number, and only those.
func TestAckDropsUpToIt(t *testing.T) {
	f := listen(t)
	s, _ := startServo(t, Config{Core: f.sock})
	first, _ := f.accept()
	first.welcome(s, 0)
	sid := uuid.NewV7()
	for range 3 {
		s.emit(sid, protocol.AgentText{Text: "a"})
	}
	for seq := range int64(3) {
		first.event(seq + 1)
	}
	first.send(protocol.Ack{Seq: 2})
	first.conn.Close()

	second, _ := f.accept()
	second.welcome(s, 0)
	second.event(3)
	// Event 3 comes once: the next event is the one emitted now.
	s.emit(sid, protocol.AgentText{Text: "b"})
	second.event(4)
}

// The Servo dials until the core listens: its hello comes at most 2.5 s after
// the core listens. TestWaitDoublesWithNoWelcome checks the waits between.
func TestConnectsWhenTheCoreComes(t *testing.T) {
	sock := filepath.Join(shortDir(t), "magos.sock")
	startServo(t, Config{Core: sock})
	// Not a wait for an event: in this case the core comes 300 ms after the
	// Servo, so that its first dials fail.
	time.Sleep(300 * time.Millisecond)
	f := listenAt(t, sock)
	begin := time.Now()
	f.accept()
	require.LessOrEqual(t, time.Since(begin), 2500*time.Millisecond, "the hello comes at most 2.5 s after the core listens")
}

// Each outage logs one line at its first failed dial, with the path and the
// error, and one when a dial works again.
func TestLogsEachOutageOnce(t *testing.T) {
	sock := filepath.Join(shortDir(t), "magos.sock")
	logs := captureLog(t)
	down := "[WARN] cannot reach the core: dial unix " + sock + ": connect: no such file or directory"
	up := "[INFO] connected to the core again: " + sock
	// failDials waits for the line of the outage n, and then for more dials.
	failDials := func(n int) {
		require.Eventually(t, func() bool { return logs.count(down) == n }, waitLimit, time.Millisecond, "the line of outage %d", n)
		// Not a wait for an event: a later failed dial shows no sign. This
		// is the time of two more dials, after 100 and 200 ms.
		time.Sleep(4 * firstWait)
	}
	s, _ := startServo(t, Config{Core: sock})
	failDials(1)
	f := listenAt(t, sock)
	p, _ := f.accept()
	assert.Equal(t, 1, logs.count(up), "connected lines after the first outage")
	// The welcome sets the wait back to firstWait.
	p.welcome(s, 0)
	// The close of the listener removes the socket.
	require.NoError(t, f.ln.Close())
	require.NoError(t, p.conn.Close())
	failDials(2)
	listenAt(t, sock).accept()
	assert.Equal(t, 2, logs.count("[WARN] cannot reach the core: "), "failed dial lines")
	assert.Equal(t, 2, logs.count(up), "connected lines")
}

// A stop of the Servo cuts its dial: that is no outage, so it logs no line.
func TestStopIsNoOutage(t *testing.T) {
	logs := captureLog(t)
	sock := filepath.Join(shortDir(t), "magos.sock")
	s := newTestServo(t, Config{Dir: t.TempDir(), Core: sock})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.NoError(t, s.run(ctx))
	assert.Zero(t, logs.count("[WARN] cannot reach the core"), "failed dial lines")
}

// A core that closes each connection before its welcome gets dials less and
// less often, as when dials fail: the pauses are at least 100, 200 and
// 400 ms, where a pause that stays at firstWait gives about 100 ms each.
func TestWaitDoublesWithNoWelcome(t *testing.T) {
	f := listen(t)
	logs := captureLog(t)
	startServo(t, Config{Core: f.sock})
	at := make([]time.Time, 0, 4)
	for range 4 {
		p, _ := f.accept()
		at = append(at, time.Now())
		p.conn.Close()
	}
	assert.GreaterOrEqual(t, at[3].Sub(at[2]), 4*firstWait, "the third pause")
	assert.Zero(t, logs.count("[INFO] connected to the core again"), "connected lines with no failed dial")
}

// A socket path of the core that macOS cannot take stops the Servo at its
// start, not in dials that fail with no end.
func TestSocketPathTooLong(t *testing.T) {
	dir := shortDir(t)
	sock := filepath.Join(dir, strings.Repeat("d", 104-len(dir)-1))
	require.Len(t, sock, 104, "the path of the test")
	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()
	err := Run(ctx, Config{Dir: t.TempDir(), Core: sock})
	require.EqualError(t, err, "the socket path "+sock+" of the core is 104 bytes, and macOS allows 103: give a shorter --core")
}

// A versionMismatch stops the Servo: run returns its error.
func TestVersionMismatchStops(t *testing.T) {
	f := listen(t)
	captureLog(t)
	s := newTestServo(t, Config{Dir: t.TempDir(), Core: f.sock})
	ctx := t.Context()
	done := make(chan error, 1)
	go func() { done <- s.run(ctx) }()
	p, _ := f.accept()
	p.send(protocol.VersionMismatch{Version: 2, Theirs: protocol.Version})
	select {
	case err := <-done:
		require.EqualError(t, err, "the core speaks version 2, and this Servo 1")
	case <-time.After(waitLimit):
		require.FailNow(t, "run still runs after the versionMismatch", "limit %v", waitLimit)
	}
}

// The Servo talks only to a core of its own user. A socket that a process of
// another user holds stops it before its hello: that process would start
// sessions as this user.
func TestCoreOfAnotherUserStops(t *testing.T) {
	f := listen(t)
	captureLog(t)
	s := newTestServo(t, Config{Dir: t.TempDir(), Core: f.sock})
	// The fake core runs as this user, so the Servo waits for another one.
	s.uid = os.Getuid() + 1
	done := make(chan error, 1)
	go func() { done <- s.run(t.Context()) }()
	require.NoError(t, f.ln.SetDeadline(time.Now().Add(waitLimit)))
	nc, err := f.ln.Accept()
	require.NoError(t, err, "no connection of the Servo")
	defer nc.Close()
	select {
	case runErr := <-done:
		u, userErr := user.Current()
		require.NoError(t, userErr)
		require.ErrorContains(t, runErr, "a process of the user "+u.Username)
	case <-time.After(waitLimit):
		require.FailNow(t, "run still runs after it reached a core of another user", "limit %v", waitLimit)
	}
	require.NoError(t, nc.SetReadDeadline(time.Now().Add(waitLimit)))
	got, err := io.ReadAll(nc)
	require.NoError(t, err)
	assert.Empty(t, got, "what the Servo sent to the core of another user")
}

// The goroutine that reads the connection never waits for a write. The core
// acks each event at once, and closes a connection whose queue to it is
// full: so while the Servo sends its queue again, it reads the acks, and no
// ack waits for the Servo.
func TestKeepsReadingWhileItSendsAgain(t *testing.T) {
	f := listen(t)
	s, _ := startServo(t, Config{Core: f.sock})
	sid := uuid.NewV7()
	text := protocol.AgentText{Text: "a"}
	first, _ := f.accept()
	first.welcome(s, 0)
	s.emit(sid, text)
	first.event(1)
	first.conn.Close()
	for range 1999 {
		s.emit(sid, text)
	}

	second, _ := f.accept()
	// With a small send buffer, acks that the Servo does not read stop this
	// side: on macOS after about 200 of them, and on Linux sooner. The
	// buffers of macOS can be 64 KiB, and then they hold about 2900 acks:
	// more than this test sends.
	require.NoError(t, second.conn.(*net.UnixConn).SetWriteBuffer(4096))
	second.welcome(s, 0)
	for seq := range int64(2000) {
		second.event(seq + 1)
		require.NoError(t, second.conn.SetWriteDeadline(time.Now().Add(waitLimit)))
		require.NoError(t, second.w.Write(protocol.Ack{Seq: seq + 1}), "the ack of event %d", seq+1)
	}
}

// The goroutine that reads the connection never waits for a fetch either: the
// parts go in a goroutine of their own. So while the core does not read the
// parts, the Servo reads the acks.
func TestKeepsReadingWhileAFetchWrites(t *testing.T) {
	s, _, p := connected(t, Config{})
	id := uuid.NewV7()
	data := make([]byte, 3*partBytes)
	require.NoError(t, os.WriteFile(s.filePath(id), data, 0o600))
	// With the small send buffer of TestKeepsReadingWhileItSendsAgain, acks
	// that the Servo does not read stop this side. The 3 MiB of the parts do
	// not fit in the buffers of the socket, so the fetch waits until this
	// side reads them.
	require.NoError(t, p.conn.(*net.UnixConn).SetWriteBuffer(4096))
	fetch := protocol.Fetch{ID: uuid.NewV7(), File: &id}
	p.send(fetch)
	for seq := range int64(2000) {
		require.NoError(t, p.conn.SetWriteDeadline(time.Now().Add(waitLimit)))
		require.NoError(t, p.w.Write(protocol.Ack{Seq: seq + 1}), "the ack %d", seq+1)
	}
	got := p.fetched(fetch.ID)
	require.Equal(t, sum(data), sum(got), "SHA-256 of the parts, want the %d bytes of the file", len(data))
}

// A message that the Servo does not take is skipped, with a line in the
// log, and the connection stays.
func TestUnknownMessageIsSkipped(t *testing.T) {
	f := listen(t)
	logs := captureLog(t)
	s, _ := startServo(t, Config{Core: f.sock})
	p, _ := f.accept()
	p.sendLine(`{"t":"later"}`)
	// The Servo reads in order, so it has read the message when it takes the
	// welcome.
	p.welcome(s, 0)
	assert.Equal(t, 1, logs.count(`[WARN] skipped: the core sent the message "later"`+"\n"), "skipped lines")
	s.emit(uuid.NewV7(), protocol.AgentText{Text: "on the same connection"})
	p.event(1)
}

// The events with no ack stay in servo.db: a new Servo on the same folder
// sends them after its welcome. The welcome gives stored 0, so only the ack
// that reached the disk keeps event 1 back.
func TestQueueSurvivesARestart(t *testing.T) {
	f := listen(t)
	dir := t.TempDir()
	s, stop := startServo(t, Config{Dir: dir, Core: f.sock})
	first, _ := f.accept()
	first.welcome(s, 0)
	sid := uuid.NewV7()
	for _, text := range []string{"a", "b", "c"} {
		s.emit(sid, protocol.AgentText{Text: text})
	}
	for seq := range int64(3) {
		first.event(seq + 1)
	}
	first.send(protocol.Ack{Seq: 1})
	require.Eventually(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.queue) == 2
	}, waitLimit, time.Millisecond, "the Servo takes no ack")
	stop()

	s, _ = startServo(t, Config{Dir: dir, Core: f.sock})
	second, h := f.accept()
	require.NotNil(t, h.Last, "the hello has last")
	require.EqualValues(t, 3, *h.Last, "last of the hello")
	second.welcome(s, 0)
	for i, text := range []string{"b", "c"} {
		same(t, second.event(int64(i+2)).Body, protocol.AgentText{Text: text})
	}
	s.emit(sid, protocol.AgentText{Text: "d"})
	same(t, second.event(4).Body, protocol.AgentText{Text: "d"})
}

// After a restart, a new event gets a number past each number on disk and
// past stored of the welcome.
func TestNumbersRunOnAfterARestart(t *testing.T) {
	cases := []struct {
		name   string
		stored int64
		replay []int64 // the events of the queue that go again
		next   int64
	}{
		{"stored below last sends the rest of the queue", 3, []int64{4, 5}, 6},
		{"stored past last runs on from stored", 8, nil, 9},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			st := openTestStore(t, dir)
			sid := uuid.NewV7()
			for seq := range int64(5) {
				require.NoError(t, st.numbered(protocol.Event{Seq: seq + 1, Session: sid, Body: protocol.AgentText{Text: "a"}}, nil))
			}
			require.NoError(t, st.Close())

			f := listen(t)
			s, _ := startServo(t, Config{Dir: dir, Core: f.sock})
			p, h := f.accept()
			require.NotNil(t, h.Last, "the hello has last")
			require.EqualValues(t, 5, *h.Last, "last of the hello")
			p.welcome(s, tc.stored)
			for _, seq := range tc.replay {
				p.event(seq)
			}
			s.emit(sid, protocol.AgentText{Text: "b"})
			same(t, p.event(tc.next).Body, protocol.AgentText{Text: "b"})
		})
	}
}

// A data folder of an older magos, with its id and no servo.db, starts: the
// first start makes servo.db, and the Servo runs as before.
func TestFirstStartMakesTheStore(t *testing.T) {
	dir := t.TempDir()
	id := uuid.NewV7()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "id"), []byte(id.String()+"\n"), 0o600))
	f := listen(t)
	s, _ := startServo(t, Config{Dir: dir, Core: f.sock})
	p, h := f.accept()
	require.Equal(t, id, *h.Servo, "the id stays")
	require.Nil(t, h.Last, "the hello has no last")
	p.welcome(s, 0)
	s.emit(uuid.NewV7(), protocol.AgentText{Text: "a"})
	p.event(1)
	fi, err := os.Stat(filepath.Join(dir, "servo.db"))
	require.NoError(t, err, "the folder holds servo.db")
	assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm(), "the mode of servo.db")
}

// The taken of a reply and the fact of the reply go in one transaction: once
// the core has the taken, servo.db has both. The session runs no harness, so
// no event after the taken changes the state of the run: a next question or
// turnEnded drops a reply that went to the harness.
func TestTakenAndItsReplyGoTogether(t *testing.T) {
	dir := t.TempDir()
	s, _, p := connected(t, Config{Dir: dir})
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Hello."}
	testRun(t, s, m)
	q := *entryOf("call-1", "Which?", "a", "b").Question
	require.True(t, s.emit(m.Session, q))
	reply := protocol.Reply{ID: uuid.NewV7(), Session: m.Session, Question: q.ID, Options: []int64{}, Text: new("This one.")}
	p.send(reply)
	p.bodies(1, m.Session, q, protocol.Taken{Command: reply.ID})

	sv := loaded(t, openTestStore(t, dir))
	taken := protocol.EventBody(protocol.Taken{Command: reply.ID})
	isTaken := func(e protocol.Event) bool { return e.Body == taken }
	assert.True(t, slices.ContainsFunc(sv.queue, isTaken), "the queue holds the taken of the reply")
	require.Len(t, sv.runs, 1, "the runs")
	r := sv.runs[0]
	assert.Equal(t, m, r.start, "the start of the run")
	assert.Equal(t, []textItem{{seq: 1, id: m.ID, text: m.Prompt}}, r.state.texts, "the prompt, which no harness read, is a text of the run")
	require.Len(t, r.state.asked, 1, "the questions of the run")
	same(t, r.state.asked[0].question, q)
	same(t, r.state.asked[0].reply, reply)
}

// A write to servo.db that fails stops the Servo with its error, and the
// event that it did not store never reaches the core.
func TestFailedWriteStopsTheServo(t *testing.T) {
	logs := captureLog(t)
	s, p, done := failingServo(t, Config{})
	s.mu.Lock()
	err := s.store.Close()
	s.mu.Unlock()
	require.NoError(t, err)
	s.emit(uuid.NewV7(), protocol.AgentText{Text: "a"})
	require.ErrorContains(t, runError(t, done), "store event 1 in servo.db: ")
	assert.Equal(t, 1, logs.count("[ERROR] store event 1 in servo.db: "), "error lines in the log")
	require.NoError(t, p.conn.SetReadDeadline(time.Now().Add(waitLimit)))
	m, err := p.r.Read()
	require.ErrorIs(t, err, io.EOF, "the connection closes with no event, got %#v", m)
}

// After a write fails, servo.db stays at its last commit: a later event of
// the session stores neither itself nor the state that the failed event left
// in memory, and a forward whose taken failed does not reach its session.
func TestNoWriteAfterAFailedWrite(t *testing.T) {
	dir := t.TempDir()
	s, _, done := failingServo(t, Config{Dir: dir})
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Go."}
	sid := m.Session
	// A session with no harness, so nothing but the test takes its inbox.
	ses := &session{anytime: true, run: newRun(m), dirty: true, got: make(chan struct{}, 1), stop: func(error) {}}
	s.mu.Lock()
	// A trigger refuses the write of the question only, as a disk that is
	// full for one write would. The session took the question as open
	// before the write.
	_, err := s.store.db.Exec(`CREATE TRIGGER refuse BEFORE INSERT ON queue
		WHEN instr(NEW.event, 'Which branch?') > 0 BEGIN SELECT RAISE(ABORT, 'refused'); END`)
	s.sessions[sid] = ses
	first := s.number(sid, protocol.AgentText{Text: "first"}, fact{Kind: kindText, ID: m.ID, Text: m.Prompt})
	asked := s.number(sid, protocol.Question{
		ID: uuid.NewV7(), Header: "Pick", Text: "Which branch?", Form: protocol.FreeText{}, Attachments: []protocol.Attachment{},
	})
	later := s.number(sid, protocol.AgentText{Text: "later"})
	s.mu.Unlock()
	require.NoError(t, err)
	assert.True(t, first, "the first event gets its number")
	assert.False(t, asked, "the question gets no number")
	assert.False(t, later, "the later event gets no number")
	s.forward(t.Context(), protocol.Send{ID: uuid.NewV7(), Session: sid, Text: "Go on."})
	s.mu.Lock()
	inbox := len(ses.inbox)
	s.mu.Unlock()
	assert.Zero(t, inbox, "the inbox after a forward whose taken failed")
	assert.Empty(t, ses.got, "the signal of the inbox after a forward whose taken failed")
	require.ErrorContains(t, runError(t, done), "store event 2 in servo.db: ")

	sv := loaded(t, openTestStore(t, dir))
	assert.EqualValues(t, 1, sv.last, "last")
	require.Len(t, sv.queue, 1, "the queue")
	same(t, sv.queue[0].Body, protocol.AgentText{Text: "first"})
	require.Len(t, sv.runs, 1, "the runs")
	assert.Empty(t, sv.runs[0].state.asked, "the questions of the run")
	assert.Len(t, sv.runs[0].state.texts, 1, "the texts of the run: the prompt only")
}

// failingServo runs a Servo of cfg, in a new data folder when cfg has no Dir,
// on a new fake core, for a test in which run must return an error: done
// gets it. It gives the connection after its welcome with stored 0.
func failingServo(t *testing.T, cfg Config) (*servo, *peer, <-chan error) {
	t.Helper()
	f := listen(t)
	cfg.Core = f.sock
	if cfg.Dir == "" {
		cfg.Dir = t.TempDir()
	}
	if log.Writer() == os.Stderr {
		captureLog(t)
	}
	s := newTestServo(t, cfg)
	done := make(chan error, 1)
	go func() { done <- s.run(t.Context()) }()
	p, _ := f.accept()
	p.welcome(s, 0)
	return s, p, done
}

// runError waits up to waitLimit for the error of run from done.
func runError(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(waitLimit):
		require.FailNow(t, "run still runs after a write failed", "limit %v", waitLimit)
		return nil
	}
}

// A welcome of another core drops the runs and the queue, as that core knows
// none of them: the harness of a session stops with no event, and the next
// hello has no live session and no last.
func TestWelcomeOfAnotherCoreDropsTheRuns(t *testing.T) {
	logs := captureLog(t)
	s, f, p := connected(t, Config{Script: true})
	m := p.start(Step{Step: "turn"}, Step{Step: "end"})
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, scriptStarted, protocol.TurnEnded{})
	p.conn.Close()

	second, h := f.accept()
	require.Equal(t, []uuid.UUID{m.Session}, h.Live, "live sessions before the welcome of another core")
	other := uuid.NewV7()
	second.send(protocol.Welcome{Version: protocol.Version, Core: other})
	require.NoError(t, second.conn.SetReadDeadline(time.Now().Add(waitLimit)))
	got, err := second.r.Read()
	require.ErrorIs(t, err, io.EOF, "the Servo closes the connection with no message, got %#v", got)
	require.Eventually(t, func() bool {
		var stacks strings.Builder
		if werr := pprof.Lookup("goroutine").WriteTo(&stacks, 1); werr != nil {
			return false
		}
		return !strings.Contains(stacks.String(), "servo.(*servo).script+")
	}, waitLimit, 10*time.Millisecond, "the script of the session still runs")
	assert.Equal(t, 1, logs.count("[WARN] dropped 1 runs and 3 events with no ack: "), "warning lines in the log")
	s.mu.Lock()
	sv, err := s.store.load()
	s.mu.Unlock()
	require.NoError(t, err)
	assert.Empty(t, sv.runs, "the runs")
	assert.Empty(t, sv.queue, "the queue")
	assert.Zero(t, sv.last, "last")
	assert.Equal(t, other, sv.core, "the core")

	third, h := f.accept()
	assert.Empty(t, h.Live, "live sessions in the next hello")
	assert.Nil(t, h.Last, "last of the next hello")
	third.core = other
	third.welcome(s, 0)
	s.emit(uuid.NewV7(), protocol.AgentText{Text: "a"})
	same(t, third.event(1).Body, protocol.AgentText{Text: "a"})
}
