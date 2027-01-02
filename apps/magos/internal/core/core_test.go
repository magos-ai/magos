package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// shortDir makes a folder with a short path, as a socket in it needs: a
// socket in t.TempDir() on macOS can pass 103 bytes. Only main.go checks the
// data folder, so it can be in /tmp.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "mg")
	require.NoError(t, err)
	// A role that the test stops can still hold a file here for a moment, and
	// a folder left in /tmp fails no test.
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// startCore runs the core on cfg.Dir, a shortDir, until the test ends, and
// returns the path of its socket.
func startCore(t *testing.T, cfg Config) string {
	t.Helper()
	sock, _ := runCore(t, cfg)
	return sock
}

// runCore is startCore that also gives stop. stop stops the core and waits
// for each of its goroutines, so the log is final after it. The log of the
// core goes to the output of the test, unless the test captured the log first.
func runCore(t *testing.T, cfg Config) (string, func()) {
	t.Helper()
	if log.Writer() == os.Stderr {
		captureLog(t)
	}
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	var runErr error
	go func() {
		runErr = Run(ctx, cfg)
		close(stopped)
	}()
	stop := sync.OnceFunc(func() {
		cancel()
		<-stopped
		assert.NoError(t, runErr, "Run")
	})
	t.Cleanup(stop)
	sock := filepath.Join(cfg.Dir, "magos.sock")
	deadline := time.Now().Add(waitLimit)
	for {
		if c, err := net.Dial("unix", sock); err == nil {
			c.Close()
			return sock, stop
		}
		if time.Now().After(deadline) {
			require.Fail(t, fmt.Sprintf("the core does not listen after %v", waitLimit))
		}
		select {
		case <-stopped:
			require.Fail(t, "the core stopped at its start")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// peer is one connection to the core.
type peer struct {
	t    *testing.T
	conn net.Conn
	r    *protocol.Reader
	w    *protocol.Writer
}

func dial(t *testing.T, sock string) *peer {
	t.Helper()
	conn, err := net.Dial("unix", sock)
	require.NoError(t, err)
	t.Cleanup(func() { conn.Close() })
	return &peer{t: t, conn: conn, r: protocol.NewReader(conn), w: protocol.NewWriter(conn)}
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

// waitLimit is how long a test waits for a thing to happen. Under the race
// detector, a message of 16 MiB takes 1.3 s on a fast Mac to send and take,
// and more than 5 s on a runner of CI. A test waits this long only when it
// fails.
const waitLimit = 60 * time.Second

// next reads the next message, and fails the test after waitLimit.
func (p *peer) next() protocol.Message {
	p.t.Helper()
	require.NoError(p.t, p.conn.SetReadDeadline(time.Now().Add(waitLimit)))
	m, err := p.r.Read()
	require.NoError(p.t, err, "no message")
	return m
}

// closed reports whether the core closes the connection within waitLimit. It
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

func (p *peer) welcome() protocol.Welcome {
	p.t.Helper()
	m := p.next()
	w, ok := m.(protocol.Welcome)
	require.True(p.t, ok, "got %#v, want a welcome", m)
	return w
}

// read reads n entries.
func (p *peer) read(n int) []protocol.LogEntry {
	p.t.Helper()
	es := make([]protocol.LogEntry, n)
	for i := range es {
		m := p.next()
		e, ok := m.(protocol.LogEntry)
		require.True(p.t, ok, "got %#v, want an entry", m)
		es[i] = e
	}
	return es
}

// event sends event seq of session s, and waits for its ack.
func (p *peer) event(seq int64, s uuid.UUID, body protocol.EventBody) {
	p.t.Helper()
	p.send(protocol.Event{Seq: seq, Session: s, At: 7, Body: body})
	p.ack(seq)
}

func (p *peer) ack(seq int64) {
	p.t.Helper()
	require.Equal(p.t, protocol.Ack{Seq: seq}, p.next(), "ack %d", seq)
}

// client connects a client with cursor, nil for none, and reads its welcome.
func client(t *testing.T, sock string, cursor *protocol.Cursor) (*peer, protocol.Welcome) {
	t.Helper()
	p := dial(t, sock)
	p.send(protocol.Hello{Role: protocol.RoleApp, Version: protocol.Version, Cursor: cursor})
	w := p.welcome()
	return p, w
}

// resume is what a Servo says of its past in its hello: its live sessions, and
// the last entry it holds, with 0 for none, and the harnesses that it says it
// can give extensions to, nil for a build that says none.
type resume struct {
	live      []uuid.UUID
	last      int64
	harnesses *[]string
	// old is true for a build that makes no folders of tasks.
	old bool
}

// servo connects as Servo v with the resume r, and reads its welcome.
func servo(t *testing.T, sock string, v uuid.UUID, r resume) (*peer, protocol.Welcome) {
	t.Helper()
	h := protocol.Hello{Role: protocol.RoleServo, Version: protocol.Version, Servo: &v, Live: r.live, Extensions: r.harnesses}
	if !r.old {
		h.Tasks = new(true)
	}
	if r.last > 0 {
		h.Last = &r.last
	}
	p := dial(t, sock)
	p.send(h)
	w := p.welcome()
	return p, w
}

// dispatched is the entry of the core that starts session s on Servo v.
func dispatched(v, s uuid.UUID) protocol.LogEntry {
	return protocol.LogEntry{At: 1, Servo: &v, Session: &s, Body: protocol.Dispatched{
		Command: uuid.NewV7(), Servo: v, Harness: "script", Prompt: "[]",
	}}
}

// seed stores entries of the core in the log of dir before the core starts.
func seed(t *testing.T, dir string, entries ...protocol.LogEntry) {
	t.Helper()
	s, err := openStore(dir)
	require.NoError(t, err)
	defer s.Close()
	for _, e := range entries {
		_, ok, addErr := s.add(e, 0)
		require.NoError(t, addErr, "seed %#v", e)
		require.True(t, ok, "seed %#v: not stored", e)
	}
}

// kinds names the bodies of the entries, as "Dispatched ServoLost".
func kinds(es []protocol.LogEntry) string {
	names := make([]string, len(es))
	for i, e := range es {
		names[i] = protocol.Name(e.Body)
	}
	return strings.Join(names, " ")
}

// seqs gives the numbers of the entries, as "1 2 3".
func seqs(es []protocol.LogEntry) string {
	names := make([]string, len(es))
	for i, e := range es {
		names[i] = strconv.FormatInt(e.Seq, 10)
	}
	return strings.Join(names, " ")
}

// ids gives the Servo and the session of an entry, with Nil for none.
func ids(e protocol.LogEntry) (servo, session uuid.UUID) {
	if e.Servo != nil {
		servo = *e.Servo
	}
	if e.Session != nil {
		session = *e.Session
	}
	return servo, session
}

// logBuf takes the log of a core. The core writes it while the test reads
// it, so a mutex guards it.
type logBuf struct {
	mu sync.Mutex
	b  strings.Builder
}

// captureLog sends the standard log, with no time, to the output of the test
// and to the buffer that it gives, until the test ends. A test calls it before
// it starts a core, so the core stops before the log goes back.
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

// The entry stream holds at most half of the queue of its connection, so a
// message of send finds room. send closes the connection only when the whole
// queue is taken.
func TestFullQueueClosesTheConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		nc, other := net.Pipe()
		defer other.Close()
		logs := captureLog(t)
		// No writer runs, so no message leaves the queue.
		k := newConn(nc)
		defer k.close()
		stopped := make(chan struct{})
		go func() {
			for k.put(protocol.LogEntry{}) {
			}
			close(stopped)
		}()
		synctest.Wait()
		require.Len(t, k.queue, queueSize/2, "places the stream holds")
		for range queueSize / 2 {
			require.True(t, k.send(protocol.Ack{}), "send closed the connection with room in the queue")
		}
		require.False(t, k.send(protocol.Ack{}), "send put a message in a full queue")
		<-stopped
		require.Equal(t, 1, logs.count("[WARN] closed: a connection: it reads too slowly"), "lines of the close")
	})
}

// The core closes a connection that sends no message within helloTimeout.
// After the hello the connection has no deadline: a client that sent its
// hello stays open after helloTimeout.
func TestOnlyTheHelloHasADeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logs := captureLog(t)
		c := newCore(Config{}, newStore(t))
		silent, silentPeer := net.Pipe()
		defer silentPeer.Close()
		closed := make(chan struct{})
		go func() {
			c.serve(t.Context(), silent)
			close(closed)
		}()
		nc, other := net.Pipe()
		defer other.Close()
		go c.serve(t.Context(), nc)
		p := &peer{t: t, conn: other, r: protocol.NewReader(other), w: protocol.NewWriter(other)}
		p.send(protocol.Hello{Role: protocol.RoleApp, Version: protocol.Version})
		p.welcome()

		synctest.Sleep(helloTimeout - time.Nanosecond)
		select {
		case <-closed:
			require.Fail(t, "the connection that sends nothing closes before helloTimeout")
		default:
		}
		synctest.Sleep(time.Nanosecond)
		select {
		case <-closed:
		default:
			require.Fail(t, "the connection that sends nothing stays open after helloTimeout")
		}
		assert.Equal(t, 1, logs.count("[WARN] closed: a connection: it sent no hello within 5s\n"),
			"closed lines of the connection that sends nothing")
		require.Equal(t, "refused: the session does not exist",
			show(p.do(protocol.Send{ID: uuid.NewV7(), Session: uuid.NewV7(), Text: "t"})),
			"the send of the client after helloTimeout")
	})
}

func TestHelloOfAnotherVersion(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	p := dial(t, sock)
	p.send(protocol.Hello{Role: protocol.RoleApp, Version: 2})
	require.Equal(t, protocol.VersionMismatch{Version: 1, Theirs: 2}, p.next())
	require.True(t, p.closed(), "the connection stays open")
}

func TestSocketMode(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	// The core accepts only after it sets the mode, so a welcome comes after.
	client(t, sock, nil)
	fi, err := os.Stat(sock)
	require.NoError(t, err)
	require.Equal(t, fs.ModeSocket, fi.Mode().Type(), "the mode is a socket")
	require.Equal(t, fs.FileMode(0o600), fi.Mode().Perm(), "the permissions")
}

func TestSocketPathTooLong(t *testing.T) {
	dir := shortDir(t)
	dir = filepath.Join(dir, strings.Repeat("d", 104-len("/magos.sock")-len(dir)-1))
	require.NoError(t, os.Mkdir(dir, 0o700))
	sock := filepath.Join(dir, "magos.sock")
	require.Len(t, sock, 104, "the path of the test")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err := Run(ctx, Config{Dir: dir})
	want := "the socket path " + sock + " is 104 bytes, and macOS allows 103: give a shorter data folder"
	require.EqualError(t, err, want, "Run")
}

// A stop point of the tests that the core does not have stops its start, not
// a test after its time limit.
func TestUnknownTestStop(t *testing.T) {
	err := Run(t.Context(), Config{Dir: shortDir(t), TestStop: "afterDispach"})
	require.EqualError(t, err, `MAGOS_TEST_STOP is "afterDispach": give one of afterDispatch, afterAnswer, beforeStore, afterStore`)
}

func TestStaleSocketIsReplaced(t *testing.T) {
	dir := shortDir(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "magos.sock"), []byte("stale"), 0o600))
	sock := startCore(t, Config{Dir: dir})
	client(t, sock, nil)
}

func TestEventIsStoredOnceAndAcked(t *testing.T) {
	dir := shortDir(t)
	v, s := uuid.NewV7(), uuid.NewV7()
	seed(t, dir, dispatched(v, s))
	logs := captureLog(t)
	sock := startCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	sv, _ := servo(t, sock, v, resume{live: []uuid.UUID{s}, last: 0})

	sv.event(1, s, protocol.AgentText{Text: "one"})
	got := c.read(4)
	require.Equal(t, "Dispatched ServoLost ServoConnected AgentText", kinds(got), "entries")
	e := got[3]
	gv, gs := ids(e)
	require.Equal(t, protocol.AgentText{Text: "one"}, e.Body, "body of event 1")
	require.Equal(t, v, gv, "Servo of event 1")
	require.Equal(t, s, gs, "session of event 1")
	require.Equal(t, int64(7), e.At, "time of event 1")

	sv.event(1, s, protocol.AgentText{Text: "one"})
	sv.event(2, s, protocol.AgentText{Text: "two"})
	require.Equal(t, protocol.AgentText{Text: "two"}, c.read(1)[0].Body, "after the copy, want event 2")
	copyLine := "[INFO] copy: event 1 of Servo " + v.String() + " is stored already\n"
	require.Equal(t, 1, logs.count(copyLine), "lines %q", copyLine)
}

func TestRefusedEventsAreAckedNotStored(t *testing.T) {
	dir := shortDir(t)
	v, w, s, ofW := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	seed(t, dir, dispatched(v, s), dispatched(w, ofW))
	logs := captureLog(t)
	sock := startCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	sv, _ := servo(t, sock, v, resume{live: []uuid.UUID{s}, last: 0})

	empty, err := protocol.Marshal(protocol.AgentText{})
	require.NoError(t, err)
	long := protocol.AgentText{Text: strings.Repeat("a", protocol.MaxBodyBytes+1-len(empty))}
	b, err := protocol.Marshal(long)
	require.NoError(t, err)
	require.Len(t, b, protocol.MaxBodyBytes+1, "the long body")
	link := protocol.LinkRef{ID: uuid.NewV7(), URL: "file:///etc/passwd", Title: "passwd"}
	refused := []protocol.Event{
		{Session: s, Body: protocol.Dispatched{Command: uuid.NewV7(), Servo: v, Harness: "script", Prompt: "[]"}},
		{Session: s, Body: protocol.Sent{Command: uuid.NewV7(), Text: "t"}},
		{Session: s, Body: protocol.Answered{Command: uuid.NewV7(), Question: uuid.NewV7(), Text: new("t")}},
		{Session: s, Body: protocol.CancelRequested{Command: uuid.NewV7()}},
		{Session: s, Body: protocol.ServoConnected{}},
		{Session: s, Body: protocol.ServoLost{}},
		{Session: s, Body: protocol.SessionLost{}},
		{Session: s, Body: protocol.TaskPaused{Command: uuid.NewV7()}},
		{Session: s, Body: protocol.TaskContinued{Command: uuid.NewV7()}},
		{Session: s, Body: protocol.Paused{Command: uuid.NewV7()}},
		{Session: s, Body: protocol.Continued{Command: uuid.NewV7()}},
		{Session: s, Body: link},
		{Session: s, Body: protocol.Question{
			ID: uuid.NewV7(), Header: "h", Text: "q", Form: protocol.FreeText{},
			Attachments: []protocol.Attachment{link},
		}},
		{Session: ofW, Body: protocol.AgentText{Text: "a session of another Servo"}},
		{Session: s, Body: long},
		{Session: s, Body: protocol.Ended{Outcome: "timeout"}},
	}
	for i, ev := range refused {
		sv.event(int64(i+1), ev.Session, ev.Body)
	}
	// The store keeps a number of 0 as no number, so the core refuses it.
	sv.event(0, s, protocol.AgentText{Text: "number 0"})
	unknown := int64(len(refused)) + 1
	sv.sendLine(fmt.Sprintf(`{"t":"event","seq":%d,"session":"%v","at":7,"body":{"kind":"later"}}`, unknown, s))
	sv.ack(unknown)
	sv.event(unknown+1, s, protocol.AgentText{Text: "taken"})

	got := c.read(6)
	require.Equal(t, "Dispatched Dispatched ServoLost ServoLost ServoConnected AgentText", kinds(got),
		"entries, want only event %d after the servoConnected", unknown+1)
	require.Equal(t, protocol.AgentText{Text: "taken"}, got[5].Body, "last entry, want event %d", unknown+1)
	assert.Equal(t, len(refused)+1, logs.count("[WARN] refused: event "), "refused lines")
	assert.Equal(t, 1, logs.count(fmt.Sprintf("[WARN] skipped: event %d ", unknown)), "skipped lines of event %d", unknown)
}

// A question with a form of a kind that the core does not know decodes from
// a line, and does not encode. The log could not give it back, so the core
// refuses it, and each client and the next start read the log.
func TestBodyTheCoreCannotReadBackIsRefused(t *testing.T) {
	dir := shortDir(t)
	v, s := uuid.NewV7(), uuid.NewV7()
	seed(t, dir, dispatched(v, s))
	logs := captureLog(t)
	sock, stop := runCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	sv, _ := servo(t, sock, v, resume{live: []uuid.UUID{s}, last: 0})
	c.read(3)

	sv.event(1, s, protocol.AgentText{Text: "before it"})
	require.Equal(t, protocol.AgentText{Text: "before it"}, c.read(1)[0].Body, "entry, want the one of event 1")
	sv.sendLine(`{"t":"event","seq":2,"session":"` + s.String() + `` +
		`","at":7,"body":{"kind":"question","id":"` + uuid.NewV7().String() + `","header":"h","text":"q",` +
		`"form":{"kind":"later"},"secret":false,"attachments":[]}}`)
	sv.ack(2)
	line := fmt.Sprintf("[WARN] refused: event 2 of Servo %s: the core cannot read the body back: ", v)
	assert.Equal(t, 1, logs.count(line), "lines %q in the log", line)

	// Event 2 is the last one, so stored counts a refused event.
	_, w := servo(t, sock, v, resume{live: []uuid.UUID{s}, last: 2})
	require.Equal(t, int64(2), w.Stored, "stored of the welcome")
	require.Equal(t, "ServoConnected", kinds(c.read(1)), "entry, want the servoConnected of the new connection")

	stop()
	c, _ = client(t, startCore(t, Config{Dir: dir}), nil)
	want := "Dispatched ServoLost ServoConnected AgentText ServoConnected ServoLost"
	require.Equal(t, want, kinds(c.read(6)), "the log after a new start")
}

func TestWelcomeGivesStored(t *testing.T) {
	dir := shortDir(t)
	v, s := uuid.NewV7(), uuid.NewV7()
	seed(t, dir, dispatched(v, s))
	sock, stop := runCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	first, _ := servo(t, sock, v, resume{live: []uuid.UUID{s}, last: 0})
	for i := range int64(3) {
		first.event(i+1, s, protocol.AgentText{Text: "a"})
	}

	second, w := servo(t, sock, v, resume{live: []uuid.UUID{s}, last: 3})
	require.Equal(t, int64(3), w.Stored, "stored of the welcome")
	require.True(t, first.closed(), "the first connection stays open")
	second.event(4, s, protocol.AgentText{Text: "b"})
	want := "Dispatched ServoLost ServoConnected AgentText AgentText AgentText ServoConnected AgentText"
	require.Equal(t, want, kinds(c.read(8)), "entries")

	// The cleanup of the first connection can come later than event 4, so
	// the test reads the log after the stop. A core that stops adds no
	// servoLost, so a servoLost in the log is one of the first connection.
	stop()
	st, err := openStore(dir)
	require.NoError(t, err)
	defer st.Close()
	got, err := st.after(0, 100)
	require.NoError(t, err)
	require.Equal(t, want, kinds(got), "the log after the stop")
}

func TestServoConnectedAndLost(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	c, _ := client(t, sock, nil)
	v, s := uuid.NewV7(), uuid.NewV7()
	sv, _ := servo(t, sock, v, resume{live: []uuid.UUID{s}, last: 0})
	e := c.read(1)[0]
	b, ok := e.Body.(protocol.ServoConnected)
	require.True(t, ok, "entry %+v, want servoConnected", e)
	gv, _ := ids(e)
	require.Equal(t, v, gv, "Servo of the servoConnected")
	require.Equal(t, []uuid.UUID{s}, b.Live, "live of the servoConnected")
	sv.conn.Close()
	e = c.read(1)[0]
	gv, _ = ids(e)
	require.Equal(t, protocol.ServoLost{}, e.Body, "entry, want servoLost of the Servo")
	require.Equal(t, v, gv, "Servo of the servoLost")
}

func TestServoShownConnectedAtStartIsLost(t *testing.T) {
	dir := shortDir(t)
	v, s := uuid.NewV7(), uuid.NewV7()
	seed(t, dir, dispatched(v, s))
	sock := startCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	got := c.read(2)
	gv, _ := ids(got[1])
	require.Equal(t, protocol.ServoLost{}, got[1].Body, "entry, want servoLost of the Servo")
	require.Equal(t, v, gv, "Servo of the servoLost")
	var f protocol.Folder
	for _, e := range got {
		f.Add(e)
	}
	o := f.Copy()
	require.Len(t, o.Sessions, 1, "sessions of the overview")
	require.False(t, o.Sessions[0].Connected, "the session is not connected")
	// The core writes its entries of the start before it listens.
	st, err := openStore(dir)
	require.NoError(t, err)
	defer st.Close()
	n, err := st.last()
	require.NoError(t, err)
	require.Equal(t, int64(2), n, "last: the servoLost ends the log")
}

// The start folds each page of the log: a Servo that only the second page
// shows connected is lost too.
func TestStartFoldsALogOfMoreThanOnePage(t *testing.T) {
	dir := shortDir(t)
	v, s := uuid.NewV7(), uuid.NewV7()
	entries := make([]protocol.LogEntry, pageSize, pageSize+1)
	for i := range entries {
		entries[i] = entry(nil, protocol.AgentText{Text: "a"})
	}
	seed(t, dir, append(entries, dispatched(v, s))...)
	startCore(t, Config{Dir: dir})
	// The core writes its entries of the start before it listens.
	st, err := openStore(dir)
	require.NoError(t, err)
	defer st.Close()
	got, err := st.after(pageSize+1, pageSize)
	require.NoError(t, err)
	require.Len(t, got, 1, "after entry %d: the entries %q, numbers %q, want only the servoLost %d",
		pageSize+1, kinds(got), seqs(got), pageSize+2)
	require.Equal(t, int64(pageSize+2), got[0].Seq, "number of the servoLost")
	require.Equal(t, protocol.ServoLost{}, got[0].Body, "body of the entry after %d", pageSize+1)
	gv, _ := ids(got[0])
	require.Equal(t, v, gv, "Servo of the servoLost")
}

func TestSessionLostAfterReplay(t *testing.T) {
	dir := shortDir(t)
	v, s1, s2, s3, s4, s5 := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	// S4 ended failed and S5 ended cancelled before the core stopped.
	seed(t, dir, dispatched(v, s1), dispatched(v, s2), dispatched(v, s3),
		dispatched(v, s4), entryOf(v, s4, protocol.Ended{Outcome: protocol.EndingFailed}),
		dispatched(v, s5), entryOf(v, s5, protocol.Ended{Outcome: protocol.EndingCancelled}))
	seedEvents(t, dir, session{v, s1}, protocol.AgentText{Text: "a"}, protocol.AgentText{Text: "a"},
		protocol.AgentText{Text: "a"})
	sock := startCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)

	sv, w := servo(t, sock, v, resume{live: []uuid.UUID{s1}, last: 5})
	require.Equal(t, int64(3), w.Stored, "stored of the welcome")
	sv.event(4, s1, protocol.AgentText{Text: "b"})
	// No sessionLost while the replay runs: event 4 comes right after the
	// servoConnected.
	want := "Dispatched Dispatched Dispatched Dispatched Ended Dispatched Ended " +
		"AgentText AgentText AgentText ServoLost ServoConnected AgentText"
	require.Equal(t, want, kinds(c.read(13)), "entries")
	sv.event(5, s2, protocol.Ended{Outcome: protocol.EndingDone, Text: "it ended while the core was away"})
	got := c.read(2)
	require.Equal(t, "Ended SessionLost", kinds(got), "entries, want the ended and the sessionLost of S3")
	_, gs := ids(got[1])
	require.Equal(t, s3, gs, "session of the sessionLost")
	// S1, S2, S4 and S5 get none: the next entry is the servoLost of the
	// close.
	sv.conn.Close()
	require.Equal(t, "ServoLost", kinds(c.read(1)), "entry")
}

func TestReplayEndsAfterARefusedEvent(t *testing.T) {
	dir := shortDir(t)
	v, s1, s2 := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	seed(t, dir, dispatched(v, s1), dispatched(v, s2))
	sock := startCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)

	first, _ := servo(t, sock, v, resume{live: []uuid.UUID{s1, s2}, last: 0})
	first.event(1, s1, protocol.LinkRef{ID: uuid.NewV7(), URL: "file:///x", Title: "x"})
	first.conn.Close()
	// The servoLost of the close comes before the next hello.
	require.Equal(t, "Dispatched Dispatched ServoLost ServoConnected ServoLost", kinds(c.read(5)), "entries")

	_, w := servo(t, sock, v, resume{live: []uuid.UUID{s1}, last: 1})
	require.Equal(t, int64(1), w.Stored, "stored of the welcome")
	got := c.read(2)
	require.Equal(t, "ServoConnected SessionLost", kinds(got), "entries, want the servoConnected and the sessionLost of S2")
	_, gs := ids(got[1])
	require.Equal(t, s2, gs, "session of the sessionLost")
}

// 100 sends wait for a Servo that is away: more than the queue of its
// connection holds. They reach the Servo in the order of the log, each once,
// and its connection stays open. Each send has 8 KiB of text, so they fill
// the buffer of the socket too: a send that a client does while the Servo
// reads none waits for them, and comes last.
func TestManyWaitingForwardsReachTheServo(t *testing.T) {
	dir := shortDir(t)
	v, s := uuid.NewV7(), uuid.NewV7()
	entries := append(make([]protocol.LogEntry, 0, 101), dispatched(v, s))
	forwards := make([]protocol.Message, 0, 101)
	for i := range 100 {
		send := protocol.Send{ID: uuid.NewV7(), Session: s, Text: strconv.Itoa(i) + strings.Repeat(".", 8<<10)}
		entries = append(entries, entryOf(v, s, protocol.Sent{Command: send.ID, Text: send.Text}))
		forwards = append(forwards, send)
	}
	seed(t, dir, entries...)
	sock := startCore(t, Config{Dir: dir})
	sv, _ := servo(t, sock, v, resume{live: []uuid.UUID{s}})

	c, _ := client(t, sock, nil)
	late := protocol.Send{ID: uuid.NewV7(), Session: s, Text: "late"}
	require.Equal(t, "done", show(c.do(late)), "the send while the forwards go")
	for _, want := range append(forwards, late) {
		same(t, sv.next(), want)
	}
	sv.event(1, s, protocol.AgentText{Text: "after"})
}

func TestClientCursor(t *testing.T) {
	dir := shortDir(t)
	seed(t, dir, entry(nil, protocol.AgentText{Text: "1"}), entry(nil, protocol.AgentText{Text: "2"}),
		entry(nil, protocol.AgentText{Text: "3"}))
	sock := startCore(t, Config{Dir: dir})

	first, w := client(t, sock, nil)
	require.False(t, w.Reset, "reset of the welcome")
	require.Zero(t, w.Stored, "stored of the welcome")
	require.EqualValues(t, protocol.Version, w.Version, "version of the welcome")
	require.Equal(t, "1 2 3", seqs(first.read(3)), "entries")
	core := w.Core

	again, w := client(t, sock, &protocol.Cursor{Core: core, Seq: 2})
	require.False(t, w.Reset, "reset of the welcome")
	require.Equal(t, "3", seqs(again.read(1)), "entries")
	// New entries come once each, after those of the cursor.
	v := uuid.NewV7()
	sv, _ := servo(t, sock, v, resume{})
	sv.conn.Close()
	require.Equal(t, "4 5", seqs(again.read(2)), "entries")

	for _, cur := range []protocol.Cursor{{Core: uuid.NewV7(), Seq: 2}, {Core: core, Seq: 6}} {
		p, rw := client(t, sock, &cur)
		require.True(t, rw.Reset, "cursor %+v: reset of the welcome", cur)
		require.Equal(t, "1 2 3 4 5", seqs(p.read(5)), "cursor %+v: entries, want 1 to 5", cur)
	}

	// A cursor at the end is no reset: the next entry comes.
	end, w := client(t, sock, &protocol.Cursor{Core: core, Seq: 5})
	require.False(t, w.Reset, "reset of the welcome")
	servo(t, sock, v, resume{})
	require.Equal(t, "6", seqs(end.read(1)), "entries")
}

// overviewClient connects a client that asks for the overview, with cursor,
// nil for none, and reads its welcome.
func overviewClient(t *testing.T, sock string, cursor *protocol.Cursor) (*peer, protocol.Welcome) {
	t.Helper()
	p := dial(t, sock)
	p.send(protocol.Hello{Role: protocol.RoleApp, Version: protocol.Version, Cursor: cursor, Overview: new(true)})
	w := p.welcome()
	return p, w
}

// The welcome carries the overview of every entry up to stored, the last of
// the log, also an entry that changes no session; the stream goes on at the
// next number, and the cursor of the hello is not read.
func TestOverviewAtConnect(t *testing.T) {
	dir := shortDir(t)
	sock, stop := runCore(t, Config{Dir: dir})
	_, sv, s := dispatchOne(t, sock)
	sv.event(2, s, protocol.Started{Harness: "script", Model: "m"})
	sv.event(3, s, ask(uuid.NewV7(), protocol.FreeText{}))
	sv.event(4, s, protocol.ToolResult{CallID: "c", Output: "o"})

	p, w := overviewClient(t, sock, &protocol.Cursor{Core: uuid.NewV7(), Seq: 2})
	require.NotNil(t, w.Overview, "overview of the welcome")
	require.False(t, w.Reset, "reset of the welcome")
	sv.conn.Close()
	require.Equal(t, w.Stored+1, p.next().(protocol.LogEntry).Seq, "number of the next entry")
	_, plain := client(t, sock, nil)
	require.Nil(t, plain.Overview, "overview of a client that does not ask")
	require.Zero(t, plain.Stored, "stored of a client that does not ask")

	var f protocol.Folder
	for _, e := range finalLog(t, dir, stop) {
		if e.Seq == w.Stored {
			_, ok := e.Body.(protocol.ToolResult)
			require.True(t, ok, "stored is %d, the entry %+v, want the toolResult", w.Stored, e)
		}
		if e.Seq <= w.Stored {
			f.Add(e)
		}
	}
	same(t, *w.Overview, f.Copy())
}

// Twenty clients ask for the overview while a Servo connects and drops 50
// times. Each one gets the overview of the log up to its stored, and then the
// entries from stored+1 on, each number once, up to the last entry of the
// log.
func TestOverviewWhileEntriesCome(t *testing.T) {
	dir := shortDir(t)
	// Each connect and drop of v changes its session, so the overviews differ.
	v := uuid.NewV7()
	seed(t, dir, dispatched(v, uuid.NewV7()))
	sock, stop := runCore(t, Config{Dir: dir})
	const connects = 50
	// The seed, the servoLost of its Servo at the start of the core, the
	// sessionLost of its session at the first connect, which does not name
	// it, and a servoConnected and a servoLost for each connect.
	const last = 3 + 2*connects
	type result struct {
		welcome protocol.Welcome
		last    int64 // the number of the last entry read, or stored
		err     error
	}
	// watch reads the log, so that each connect comes after the servoLost of
	// the one before it, which a quick connect could replace.
	watch, _ := client(t, sock, nil)
	lost := func() {
		connected := false
		for {
			e, ok := watch.next().(protocol.LogEntry)
			switch e.Body.(type) {
			case protocol.ServoConnected:
				connected = ok
			case protocol.ServoLost:
				if connected {
					return
				}
			}
		}
	}
	// Client i comes before connect i, so the clients come while entries come.
	results := make([]result, 20)
	var wg sync.WaitGroup
	for i := range connects {
		if i < len(results) {
			wg.Go(func() { results[i].welcome, results[i].last, results[i].err = readOverviewStream(sock, last) })
		}
		sv, _ := servo(t, sock, v, resume{})
		sv.conn.Close()
		lost()
	}
	wg.Wait()
	entries := finalLog(t, dir, stop)
	require.Equal(t, int64(last), entries[len(entries)-1].Seq, "the number of the last entry")
	behind := 0
	for i, r := range results {
		if r.err != nil || r.last != last {
			assert.Fail(t, fmt.Sprintf("client %d: read up to %d (%v), want up to %d", i, r.last, r.err, last))
			continue
		}
		var f protocol.Folder
		for _, e := range entries {
			if e.Seq <= r.welcome.Stored {
				f.Add(e)
			}
		}
		same(t, *r.welcome.Overview, f.Copy())
		if r.welcome.Stored < last {
			behind++
		}
	}
	assert.NotZero(t, behind, "each client came after the last entry, so no overview came while entries came")
}

// readOverviewStream connects a client that asks for the overview, and reads
// entries up to the entry until, within waitLimit. It gives the welcome, the
// number of the last entry read, or stored with none, and an error for an
// entry out of order.
func readOverviewStream(sock string, until int64) (protocol.Welcome, int64, error) {
	conn, err := net.Dial("unix", sock)
	if err != nil {
		return protocol.Welcome{}, 0, fmt.Errorf("connect: %w", err)
	}
	defer conn.Close()
	r := protocol.NewReader(conn)
	h := protocol.Hello{Role: protocol.RoleApp, Version: protocol.Version, Overview: new(true)}
	if err = protocol.NewWriter(conn).Write(h); err != nil {
		return protocol.Welcome{}, 0, fmt.Errorf("send the hello: %w", err)
	}
	m, err := r.Read()
	if err != nil {
		return protocol.Welcome{}, 0, fmt.Errorf("read the welcome: %w", err)
	}
	w, ok := m.(protocol.Welcome)
	if !ok || w.Overview == nil {
		return w, 0, fmt.Errorf("got %#v, want a welcome with an overview", m)
	}
	last := w.Stored
	if err := conn.SetReadDeadline(time.Now().Add(waitLimit)); err != nil {
		return w, last, fmt.Errorf("set the deadline: %w", err)
	}
	for last < until {
		m, err := r.Read()
		if err != nil {
			return w, last, fmt.Errorf("read entry %d: %w", last+1, err)
		}
		e, ok := m.(protocol.LogEntry)
		if !ok || e.Seq != last+1 {
			return w, last, fmt.Errorf("got %#v, want entry %d", m, last+1)
		}
		last = e.Seq
	}
	return w, last, nil
}

func TestSlowClientDoesNotStopTheCore(t *testing.T) {
	dir := shortDir(t)
	v, s := uuid.NewV7(), uuid.NewV7()
	seed(t, dir, dispatched(v, s))
	sock := startCore(t, Config{Dir: dir})
	// This client sends its hello and never reads.
	slow := dial(t, sock)
	slow.send(protocol.Hello{Role: protocol.RoleApp, Version: protocol.Version})
	c, _ := client(t, sock, nil)
	sv, _ := servo(t, sock, v, resume{live: []uuid.UUID{s}, last: 0})

	// Each ack comes within the waitLimit of next: a send of the core never
	// waits for a client.
	text := protocol.AgentText{Text: strings.Repeat("x", 1024)}
	for i := range int64(2000) {
		sv.event(i+1, s, text)
	}
	got := c.read(2003)
	require.Equal(t, "Dispatched ServoLost ServoConnected", kinds(got[:3]), "first entries")
	for i, e := range got[3:] {
		require.Equal(t, int64(i+4), e.Seq, "seq of entry %d", i+4)
		require.Equal(t, text, e.Body, "body of entry %d, want event %d", i+4, i+1)
	}
}

func TestBadLineClosesOnlyThatConnection(t *testing.T) {
	dir := shortDir(t)
	v, s := uuid.NewV7(), uuid.NewV7()
	seed(t, dir, dispatched(v, s))
	logs := captureLog(t)
	sock := startCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)

	bad, _ := servo(t, sock, v, resume{live: []uuid.UUID{s}, last: 0})
	bad.sendLine(`{"t":`)
	long, _ := client(t, sock, nil)
	long.sendLine(strings.Repeat("a", protocol.MaxMessageBytes+1))
	// A command with no id would get the result of the first such command.
	noID, _ := client(t, sock, nil)
	noID.sendLine(`{"t":"cancel","session":"` + s.String() + `"}`)
	require.True(t, bad.closed(), "a connection with a bad line stays open")
	require.True(t, long.closed(), "a connection with a long line stays open")
	require.True(t, noID.closed(), "a connection with a command with no id stays open")

	sv, _ := servo(t, sock, v, resume{live: []uuid.UUID{s}, last: 0})
	sv.event(1, s, protocol.AgentText{Text: "after"})
	want := "Dispatched ServoLost ServoConnected ServoLost ServoConnected AgentText"
	require.Equal(t, want, kinds(c.read(6)), "entries")
	assert.Equal(t, 1, logs.count("[WARN] closed: Servo "+v.String()+": "), "closed lines of the Servo")
	assert.Equal(t, 2, logs.count("[WARN] closed: a client: "), "closed lines of a client")
}

func TestServoHelloWithNoServoClosesOnlyThatConnection(t *testing.T) {
	logs := captureLog(t)
	sock := startCore(t, Config{Dir: shortDir(t)})
	p := dial(t, sock)
	p.sendLine(`{"t":"hello","role":"servo","version":1,"live":[]}`)
	require.True(t, p.closed(), "the connection stays open")
	client(t, sock, nil)
	assert.Equal(t, 1, logs.count("[WARN] closed: a connection: the hello of a Servo has no servo\n"),
		"closed lines of the hello")
}

// A message of a kind that the core does not know is skipped, with a line in
// the log, and the connection stays: the next command gets its result, and
// the next event its ack.
func TestUnknownMessageIsSkipped(t *testing.T) {
	dir := shortDir(t)
	v, s := uuid.NewV7(), uuid.NewV7()
	seed(t, dir, dispatched(v, s))
	logs := captureLog(t)
	sock := startCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	c.sendLine(`{"t":"later"}`)
	require.Equal(t, "refused: the session does not exist",
		show(c.do(protocol.Send{ID: uuid.NewV7(), Session: uuid.NewV7(), Text: "t"})), "the send after the message")
	sv, _ := servo(t, sock, v, resume{live: []uuid.UUID{s}, last: 0})
	sv.sendLine(`{"t":"later"}`)
	sv.event(1, s, protocol.AgentText{Text: "after"})
	for _, line := range []string{
		`[WARN] skipped: a client sent the message "later"` + "\n",
		`[WARN] skipped: Servo ` + v.String() + ` sent the message "later"` + "\n",
	} {
		assert.Equal(t, 1, logs.count(line), "lines %q in the log", line)
	}
}

func TestServosInTheWelcome(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	c, w := overviewClient(t, sock, nil)
	require.Equal(t, &[]uuid.UUID{}, w.Servos, "on an empty core")
	u, v := uuid.MustParse("00000000-0000-7000-8000-000000000001"), uuid.MustParse("00000000-0000-7000-8000-000000000002")
	sv, _ := servo(t, sock, v, resume{})
	c.read(1) // its servoConnected
	_, w = overviewClient(t, sock, nil)
	require.Equal(t, &[]uuid.UUID{v}, w.Servos, "with a Servo")
	su, _ := servo(t, sock, u, resume{})
	c.read(1)
	_, w = overviewClient(t, sock, nil)
	require.Equal(t, &[]uuid.UUID{u, v}, w.Servos, "with two Servos, in the order of their ids")
	su.conn.Close()
	c.read(1) // its servoLost
	_, w = client(t, sock, &protocol.Cursor{Core: w.Core})
	require.Nil(t, w.Servos, "with a cursor")
	sv.conn.Close()
	require.Equal(t, protocol.ServoLost{}, c.read(1)[0].Body, "entry, want servoLost")
	_, w = overviewClient(t, sock, nil)
	require.Equal(t, &[]uuid.UUID{}, w.Servos, "after the loss")
}
