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
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// shortDir makes a folder with a short path, as a socket in it needs: a
// socket in t.TempDir() on macOS can pass 103 bytes. It is a copy of the
// helper of main_test.go.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "mg")
	if err != nil {
		t.Fatal(err)
	}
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
// for each of its goroutines, so the log is final after it.
func runCore(t *testing.T, cfg Config) (sock string, stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	var runErr error
	go func() {
		runErr = Run(ctx, cfg)
		close(stopped)
	}()
	stop = sync.OnceFunc(func() {
		cancel()
		<-stopped
		if runErr != nil {
			t.Errorf("Run: %v", runErr)
		}
	})
	t.Cleanup(stop)
	sock = filepath.Join(cfg.Dir, "magos.sock")
	deadline := time.Now().Add(waitLimit)
	for {
		if c, err := net.Dial("unix", sock); err == nil {
			c.Close()
			return sock, stop
		}
		if time.Now().After(deadline) {
			t.Fatalf("the core does not listen after %v", waitLimit)
		}
		select {
		case <-stopped:
			t.Fatal("the core stopped at its start")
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
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return &peer{t: t, conn: conn, r: protocol.NewReader(conn), w: protocol.NewWriter(conn)}
}

func (p *peer) send(m protocol.Message) {
	p.t.Helper()
	if err := p.w.Write(m); err != nil {
		p.t.Fatal(err)
	}
}

// sendLine writes line and its \n as they are.
func (p *peer) sendLine(line string) {
	p.t.Helper()
	if _, err := io.WriteString(p.conn, line+"\n"); err != nil {
		p.t.Fatal(err)
	}
}

// waitLimit is how long a test waits for a thing to happen. Under the race
// detector, a message of 16 MiB takes 1.3 s on a fast Mac to send and take,
// and more than 5 s on a runner of CI. A test waits this long only when it
// fails.
const waitLimit = 60 * time.Second

// next reads the next message, and fails the test after waitLimit.
func (p *peer) next() protocol.Message {
	p.t.Helper()
	if err := p.conn.SetReadDeadline(time.Now().Add(waitLimit)); err != nil {
		p.t.Fatal(err)
	}
	m, err := p.r.Read()
	if err != nil {
		p.t.Fatalf("no message: %v", err)
	}
	return m
}

// closed reports whether the core closes the connection within waitLimit. It
// drops the messages that come before the close.
func (p *peer) closed() bool {
	p.t.Helper()
	if err := p.conn.SetReadDeadline(time.Now().Add(waitLimit)); err != nil {
		p.t.Fatal(err)
	}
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
	if !ok {
		p.t.Fatalf("got %#v, want a welcome", m)
	}
	return w
}

// read reads n entries.
func (p *peer) read(n int) []protocol.LogEntry {
	p.t.Helper()
	es := make([]protocol.LogEntry, n)
	for i := range es {
		m := p.next()
		e, ok := m.(protocol.LogEntry)
		if !ok {
			p.t.Fatalf("got %#v, want an entry", m)
		}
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
	if m := p.next(); m != (protocol.Ack{Seq: seq}) {
		p.t.Fatalf("got %#v, want ack %d", m, seq)
	}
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
// the last entry it holds, with 0 for none.
type resume struct {
	live []uuid.UUID
	last int64
}

// servo connects as Servo v with the resume r, and reads its welcome.
func servo(t *testing.T, sock string, v uuid.UUID, r resume) (*peer, protocol.Welcome) {
	t.Helper()
	h := protocol.Hello{Role: protocol.RoleServo, Version: protocol.Version, Servo: &v, Live: r.live}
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
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, e := range entries {
		if _, ok, err := s.add(e, 0); err != nil || !ok {
			t.Fatalf("seed %#v: %v %v", e, ok, err)
		}
	}
}

// kinds names the bodies of the entries, as "Dispatched ServoLost".
func kinds(es []protocol.LogEntry) string {
	names := make([]string, len(es))
	for i, e := range es {
		names[i] = strings.TrimPrefix(fmt.Sprintf("%T", e.Body), "protocol.")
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
		if n := len(k.queue); n != queueSize/2 {
			t.Fatalf("the stream holds %d places, want %d", n, queueSize/2)
		}
		for range queueSize / 2 {
			if !k.send(protocol.Ack{}) {
				t.Fatal("send closed the connection with room in the queue")
			}
		}
		if k.send(protocol.Ack{}) {
			t.Fatal("send put a message in a full queue")
		}
		<-stopped
		if n := logs.count("[WARN] closed: a connection: it reads too slowly"); n != 1 {
			t.Fatalf("%d lines of the close, want 1", n)
		}
	})
}

// The core closes a connection that sends no message within helloTimeout.
// After the hello the connection has no deadline: a client that sent its
// hello stays open after helloTimeout.
func TestOnlyTheHelloHasADeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logs := captureLog(t)
		c := &core{
			store:  newStore(t),
			servos: map[uuid.UUID]*servoConn{}, clients: map[*conn]chan struct{}{},
			pending: map[uuid.UUID]protocol.LogEntry{},
			files:   map[uuid.UUID]uuid.UUID{}, fetches: map[uuid.UUID]*fetch{},
		}
		silent, silentPeer := net.Pipe()
		defer silentPeer.Close()
		closed := make(chan struct{})
		go func() {
			c.serve(context.Background(), silent)
			close(closed)
		}()
		nc, other := net.Pipe()
		defer other.Close()
		go c.serve(context.Background(), nc)
		p := &peer{t: t, conn: other, r: protocol.NewReader(other), w: protocol.NewWriter(other)}
		p.send(protocol.Hello{Role: protocol.RoleApp, Version: protocol.Version})
		p.welcome()

		synctest.Sleep(helloTimeout - time.Nanosecond)
		select {
		case <-closed:
			t.Fatal("the connection that sends nothing closes before helloTimeout")
		default:
		}
		synctest.Sleep(time.Nanosecond)
		select {
		case <-closed:
		default:
			t.Fatal("the connection that sends nothing stays open after helloTimeout")
		}
		if n := logs.count("[WARN] closed: a connection: it sent no hello within 5 s\n"); n != 1 {
			t.Errorf("%d closed lines of the connection that sends nothing, want 1", n)
		}
		if got := show(p.do(protocol.Send{ID: uuid.NewV7(), Session: uuid.NewV7(), Text: "t"})); got != "refused: the session does not exist" {
			t.Fatalf("the send of the client after helloTimeout: %s", got)
		}
	})
}

func TestHelloOfAnotherVersion(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	p := dial(t, sock)
	p.send(protocol.Hello{Role: protocol.RoleApp, Version: 2})
	if m := p.next(); m != (protocol.VersionMismatch{Version: 1, Theirs: 2}) {
		t.Fatalf("got %#v, want versionMismatch{1, 2}", m)
	}
	if !p.closed() {
		t.Fatal("the connection stays open")
	}
}

func TestSocketMode(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	// The core accepts only after it sets the mode, so a welcome comes after.
	client(t, sock, nil)
	fi, err := os.Stat(sock)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Type() != fs.ModeSocket || fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, want a socket with 0600", fi.Mode())
	}
}

func TestSocketPathTooLong(t *testing.T) {
	dir := shortDir(t)
	dir = filepath.Join(dir, strings.Repeat("d", 104-len("/magos.sock")-len(dir)-1))
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(dir, "magos.sock")
	if len(sock) != 104 {
		t.Fatalf("the path of the test is %d bytes, want 104", len(sock))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := Run(ctx, Config{Dir: dir})
	want := "the socket path " + sock + " is 104 bytes, and macOS allows 103: give a shorter data folder"
	if err == nil || err.Error() != want {
		t.Fatalf("Run: %v, want %q", err, want)
	}
}

func TestStaleSocketIsReplaced(t *testing.T) {
	dir := shortDir(t)
	if err := os.WriteFile(filepath.Join(dir, "magos.sock"), []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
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
	if k := kinds(got); k != "Dispatched ServoLost ServoConnected AgentText" {
		t.Fatalf("entries %s", k)
	}
	e := got[3]
	if gv, gs := ids(e); e.Body != (protocol.AgentText{Text: "one"}) || gv != v || gs != s || e.At != 7 {
		t.Fatalf("entry of event 1: %+v", e)
	}

	sv.event(1, s, protocol.AgentText{Text: "one"})
	sv.event(2, s, protocol.AgentText{Text: "two"})
	if e := c.read(1)[0]; e.Body != (protocol.AgentText{Text: "two"}) {
		t.Fatalf("after the copy: %+v, want event 2", e)
	}
	copyLine := "[INFO] copy: event 1 of Servo " + v.String() + " is stored already\n"
	if n := logs.count(copyLine); n != 1 {
		t.Fatalf("%d lines %q, want 1", n, copyLine)
	}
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
	if err != nil {
		t.Fatal(err)
	}
	long := protocol.AgentText{Text: strings.Repeat("a", protocol.MaxBodyBytes+1-len(empty))}
	if b, _ := protocol.Marshal(long); len(b) != protocol.MaxBodyBytes+1 {
		t.Fatalf("the long body is %d bytes, want %d", len(b), protocol.MaxBodyBytes+1)
	}
	link := protocol.LinkRef{ID: uuid.NewV7(), URL: "file:///etc/passwd", Title: "passwd"}
	refused := []protocol.Event{
		{Session: s, Body: protocol.Dispatched{Command: uuid.NewV7(), Servo: v, Harness: "script", Prompt: "[]"}},
		{Session: s, Body: protocol.Sent{Command: uuid.NewV7(), Text: "t"}},
		{Session: s, Body: protocol.Answered{Command: uuid.NewV7(), Question: uuid.NewV7(), Text: new("t")}},
		{Session: s, Body: protocol.CancelRequested{Command: uuid.NewV7()}},
		{Session: s, Body: protocol.ServoConnected{}},
		{Session: s, Body: protocol.ServoLost{}},
		{Session: s, Body: protocol.SessionLost{}},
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
	if k := kinds(got); k != "Dispatched Dispatched ServoLost ServoLost ServoConnected AgentText" {
		t.Fatalf("entries %s, want only event %d after the servoConnected", k, unknown+1)
	}
	if got[5].Body != (protocol.AgentText{Text: "taken"}) {
		t.Fatalf("last entry %+v, want event %d", got[5], unknown+1)
	}
	if n := logs.count("[WARN] refused: event "); n != len(refused)+1 {
		t.Errorf("%d refused lines, want %d", n, len(refused)+1)
	}
	if n := logs.count(fmt.Sprintf("[WARN] skipped: event %d ", unknown)); n != 1 {
		t.Errorf("%d skipped lines of event %d, want 1", n, unknown)
	}
}

// An event with no body, and a question with no form, decode from a line, as
// Go skips a field that is not there. The log could not give them back, so
// the core refuses them, and each client and the next start read the log.
func TestBodyTheCoreCannotReadBackIsRefused(t *testing.T) {
	dir := shortDir(t)
	v, s := uuid.NewV7(), uuid.NewV7()
	seed(t, dir, dispatched(v, s))
	logs := captureLog(t)
	sock, stop := runCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	sv, _ := servo(t, sock, v, resume{live: []uuid.UUID{s}, last: 0})
	c.read(3)

	sv.sendLine(`{"t":"event","seq":1,"session":"` + s.String() + `","at":7}`)
	sv.ack(1)
	sv.sendLine(`{"t":"event","seq":2,"session":"` + s.String() + `` +
		`","at":7,"body":{"kind":"question","id":"` + uuid.NewV7().String() + `","header":"h","text":"q"}}`)
	sv.ack(2)
	sv.event(3, s, protocol.AgentText{Text: "after them"})
	if e := c.read(1)[0]; e.Body != (protocol.AgentText{Text: "after them"}) {
		t.Fatalf("entry %+v, want the one of event 3", e)
	}
	// A form of a kind that the core does not know does not encode.
	sv.sendLine(`{"t":"event","seq":4,"session":"` + s.String() + `` +
		`","at":7,"body":{"kind":"question","id":"` + uuid.NewV7().String() + `","header":"h","text":"q","form":{"kind":"later"}}}`)
	sv.ack(4)
	for _, n := range []int{1, 2, 4} {
		line := fmt.Sprintf("[WARN] refused: event %d of Servo %s: the core cannot read the body back: ", n, v)
		if logs.count(line) != 1 {
			t.Errorf("no line %q in the log", line)
		}
	}

	// Event 4 is the last one, so stored counts a refused event.
	if _, w := servo(t, sock, v, resume{live: []uuid.UUID{s}, last: 4}); w.Stored != 4 {
		t.Fatalf("welcome %+v, want stored 4", w)
	}
	if k := kinds(c.read(1)); k != "ServoConnected" {
		t.Fatalf("entry %s, want the servoConnected of the new connection", k)
	}

	stop()
	c, _ = client(t, startCore(t, Config{Dir: dir}), nil)
	want := "Dispatched ServoLost ServoConnected AgentText ServoConnected ServoLost"
	if k := kinds(c.read(6)); k != want {
		t.Fatalf("the log after a new start: %s, want %s", k, want)
	}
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
	if w.Stored != 3 {
		t.Fatalf("welcome %+v, want stored 3", w)
	}
	if !first.closed() {
		t.Fatal("the first connection stays open")
	}
	second.event(4, s, protocol.AgentText{Text: "b"})
	want := "Dispatched ServoLost ServoConnected AgentText AgentText AgentText ServoConnected AgentText"
	if k := kinds(c.read(8)); k != want {
		t.Fatalf("entries %s, want %s", k, want)
	}

	// The cleanup of the first connection can come later than event 4, so
	// the test reads the log after the stop. A core that stops adds no
	// servoLost, so a servoLost in the log is one of the first connection.
	stop()
	st, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	got, err := st.after(0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if k := kinds(got); k != want {
		t.Fatalf("the log after the stop: %s, want %s", k, want)
	}
}

func TestServoConnectedAndLost(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	c, _ := client(t, sock, nil)
	v, s := uuid.NewV7(), uuid.NewV7()
	sv, _ := servo(t, sock, v, resume{live: []uuid.UUID{s}, last: 0})
	e := c.read(1)[0]
	b, ok := e.Body.(protocol.ServoConnected)
	if gv, _ := ids(e); !ok || gv != v || !slices.Equal(b.Live, []uuid.UUID{s}) {
		t.Fatalf("entry %+v, want servoConnected of the Servo with live [S]", e)
	}
	sv.conn.Close()
	e = c.read(1)[0]
	if gv, _ := ids(e); e.Body != (protocol.ServoLost{}) || gv != v {
		t.Fatalf("entry %+v, want servoLost of the Servo", e)
	}
}

func TestServoShownConnectedAtStartIsLost(t *testing.T) {
	dir := shortDir(t)
	v, s := uuid.NewV7(), uuid.NewV7()
	seed(t, dir, dispatched(v, s))
	sock := startCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	got := c.read(2)
	if gv, _ := ids(got[1]); got[1].Body != (protocol.ServoLost{}) || gv != v {
		t.Fatalf("entry %+v, want servoLost of the Servo", got[1])
	}
	var f protocol.Folder
	for _, e := range got {
		f.Add(e)
	}
	o := f.Overview
	if len(o.Sessions) != 1 || o.Sessions[0].Connected {
		t.Fatalf("overview %+v, want the session not connected", o)
	}
	// The core writes its entries of the start before it listens.
	st, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if n, err := st.last(); n != 2 || err != nil {
		t.Fatalf("last %d (%v), want 2: the servoLost ends the log", n, err)
	}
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
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	got, err := st.after(pageSize+1, pageSize)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Seq != pageSize+2 || got[0].Body != (protocol.ServoLost{}) {
		t.Fatalf("after entry %d: the entries %q, numbers %q, want only the servoLost %d", pageSize+1, kinds(got), seqs(got), pageSize+2)
	}
	if gv, _ := ids(got[0]); gv != v {
		t.Fatalf("the servoLost is of %v, want %v", gv, v)
	}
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
	if w.Stored != 3 {
		t.Fatalf("welcome %+v, want stored 3", w)
	}
	sv.event(4, s1, protocol.AgentText{Text: "b"})
	// No sessionLost while the replay runs: event 4 comes right after the
	// servoConnected.
	want := "Dispatched Dispatched Dispatched Dispatched Ended Dispatched Ended " +
		"AgentText AgentText AgentText ServoLost ServoConnected AgentText"
	if k := kinds(c.read(13)); k != want {
		t.Fatalf("entries %s, want %s", k, want)
	}
	sv.event(5, s2, protocol.Ended{Outcome: protocol.EndingDone, Text: "it ended while the core was away"})
	got := c.read(2)
	if _, gs := ids(got[1]); kinds(got) != "Ended SessionLost" || gs != s3 {
		t.Fatalf("entries %s, %+v, want the ended and the sessionLost of S3", kinds(got), got[1])
	}
	// S1, S2, S4 and S5 get none: the next entry is the servoLost of the
	// close.
	sv.conn.Close()
	if k := kinds(c.read(1)); k != "ServoLost" {
		t.Fatalf("entry %s, want ServoLost", k)
	}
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
	if k := kinds(c.read(5)); k != "Dispatched Dispatched ServoLost ServoConnected ServoLost" {
		t.Fatalf("entries %s", k)
	}

	_, w := servo(t, sock, v, resume{live: []uuid.UUID{s1}, last: 1})
	if w.Stored != 1 {
		t.Fatalf("welcome %+v, want stored 1", w)
	}
	got := c.read(2)
	if _, gs := ids(got[1]); kinds(got) != "ServoConnected SessionLost" || gs != s2 {
		t.Fatalf("entries %s, %+v, want the servoConnected and the sessionLost of S2", kinds(got), got[1])
	}
}

func TestClientCursor(t *testing.T) {
	dir := shortDir(t)
	seed(t, dir, entry(nil, protocol.AgentText{Text: "1"}), entry(nil, protocol.AgentText{Text: "2"}),
		entry(nil, protocol.AgentText{Text: "3"}))
	sock := startCore(t, Config{Dir: dir})

	first, w := client(t, sock, nil)
	if w.Reset || w.Stored != 0 || w.Version != protocol.Version {
		t.Fatalf("welcome %+v, want no reset", w)
	}
	if s := seqs(first.read(3)); s != "1 2 3" {
		t.Fatalf("entries %s, want 1 2 3", s)
	}
	core := w.Core

	again, w := client(t, sock, &protocol.Cursor{Core: core, Seq: 2})
	if w.Reset {
		t.Fatalf("welcome %+v, want no reset", w)
	}
	if s := seqs(again.read(1)); s != "3" {
		t.Fatalf("entries %s, want 3", s)
	}
	// New entries come once each, after those of the cursor.
	v := uuid.NewV7()
	sv, _ := servo(t, sock, v, resume{})
	sv.conn.Close()
	if s := seqs(again.read(2)); s != "4 5" {
		t.Fatalf("entries %s, want 4 5", s)
	}

	for _, cur := range []protocol.Cursor{{Core: uuid.NewV7(), Seq: 2}, {Core: core, Seq: 6}} {
		p, rw := client(t, sock, &cur)
		if !rw.Reset {
			t.Fatalf("cursor %+v: welcome %+v, want reset", cur, rw)
		}
		if s := seqs(p.read(5)); s != "1 2 3 4 5" {
			t.Fatalf("cursor %+v: entries %s, want 1 to 5", cur, s)
		}
	}

	// A cursor at the end is no reset: the next entry comes.
	end, w := client(t, sock, &protocol.Cursor{Core: core, Seq: 5})
	if w.Reset {
		t.Fatalf("welcome %+v, want no reset", w)
	}
	servo(t, sock, v, resume{})
	if s := seqs(end.read(1)); s != "6" {
		t.Fatalf("entries %s, want 6", s)
	}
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
	if w.Overview == nil || w.Reset {
		t.Fatalf("welcome %+v, want an overview and no reset", w)
	}
	sv.conn.Close()
	if m := p.next(); m.(protocol.LogEntry).Seq != w.Stored+1 {
		t.Fatalf("got %#v, want entry %d", m, w.Stored+1)
	}
	if _, plain := client(t, sock, nil); plain.Overview != nil || plain.Stored != 0 {
		t.Fatalf("welcome %+v of a client that does not ask, want no overview and stored 0", plain)
	}

	var f protocol.Folder
	for _, e := range finalLog(t, dir, stop) {
		if e.Seq == w.Stored {
			if _, ok := e.Body.(protocol.ToolResult); !ok {
				t.Fatalf("stored is %d, the entry %+v, want the toolResult", w.Stored, e)
			}
		}
		if e.Seq <= w.Stored {
			f.Add(e)
		}
	}
	same(t, *w.Overview, f.Overview)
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
	type result struct {
		welcome protocol.Welcome
		last    int64 // the number of the last entry read, or stored
		err     error
	}
	results := make([]result, 20)
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() {
			time.Sleep(time.Duration(i) * 5 * time.Millisecond)
			results[i].welcome, results[i].last, results[i].err = readOverviewStream(sock)
		})
	}
	for range 50 {
		sv, _ := servo(t, sock, v, resume{})
		sv.conn.Close()
	}
	wg.Wait()
	entries := finalLog(t, dir, stop)
	last, behind := entries[len(entries)-1].Seq, 0
	for i, r := range results {
		if r.err != nil || r.last != last {
			t.Errorf("client %d: read up to %d (%v), want up to %d", i, r.last, r.err, last)
			continue
		}
		var f protocol.Folder
		for _, e := range entries {
			if e.Seq <= r.welcome.Stored {
				f.Add(e)
			}
		}
		same(t, *r.welcome.Overview, f.Overview)
		if r.welcome.Stored < last {
			behind++
		}
	}
	if behind == 0 {
		t.Error("each client came after the last entry, so no overview came while entries came")
	}
}

// readOverviewStream connects a client that asks for the overview, and reads
// entries until none comes for 3 s, long enough for a pause of a loaded CI
// runner. It gives the welcome, the number of the last entry, or stored with
// none, and an error for an entry out of order.
func readOverviewStream(sock string) (protocol.Welcome, int64, error) {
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
	for {
		if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
			return w, last, fmt.Errorf("set the deadline: %w", err)
		}
		m, err := r.Read()
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return w, last, nil
		}
		if err != nil {
			return w, last, fmt.Errorf("read entry %d: %w", last+1, err)
		}
		e, ok := m.(protocol.LogEntry)
		if !ok || e.Seq != last+1 {
			return w, last, fmt.Errorf("got %#v, want entry %d", m, last+1)
		}
		last = e.Seq
	}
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
	if k := kinds(got[:3]); k != "Dispatched ServoLost ServoConnected" {
		t.Fatalf("first entries %s", k)
	}
	for i, e := range got[3:] {
		if e.Seq != int64(i+4) || e.Body != protocol.EventBody(text) {
			t.Fatalf("entry %d: seq %d, %T, want event %d", i+4, e.Seq, e.Body, i+1)
		}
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
	if !bad.closed() || !long.closed() {
		t.Fatal("a connection with a bad line stays open")
	}

	sv, _ := servo(t, sock, v, resume{live: []uuid.UUID{s}, last: 0})
	sv.event(1, s, protocol.AgentText{Text: "after"})
	want := "Dispatched ServoLost ServoConnected ServoLost ServoConnected AgentText"
	if k := kinds(c.read(6)); k != want {
		t.Fatalf("entries %s, want %s", k, want)
	}
	if n := logs.count("[WARN] closed: Servo " + v.String() + ": "); n != 1 {
		t.Errorf("%d closed lines of the Servo, want 1", n)
	}
	if n := logs.count("[WARN] closed: a client: "); n != 1 {
		t.Errorf("%d closed lines of a client, want 1", n)
	}
}

func TestServoHelloWithNoServoClosesOnlyThatConnection(t *testing.T) {
	logs := captureLog(t)
	sock := startCore(t, Config{Dir: shortDir(t)})
	p := dial(t, sock)
	p.sendLine(`{"t":"hello","role":"servo","version":1,"live":[]}`)
	if !p.closed() {
		t.Fatal("the connection stays open")
	}
	client(t, sock, nil)
	if n := logs.count("[WARN] closed: a connection: the hello of a Servo has no servo\n"); n != 1 {
		t.Errorf("%d closed lines of the hello, want 1", n)
	}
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
	if got := show(c.do(protocol.Send{ID: uuid.NewV7(), Session: uuid.NewV7(), Text: "t"})); got != "refused: the session does not exist" {
		t.Fatalf("the send after the message: %s", got)
	}
	sv, _ := servo(t, sock, v, resume{live: []uuid.UUID{s}, last: 0})
	sv.sendLine(`{"t":"later"}`)
	sv.event(1, s, protocol.AgentText{Text: "after"})
	for _, line := range []string{
		`[WARN] skipped: a client sent the message "later"` + "\n",
		`[WARN] skipped: Servo ` + v.String() + ` sent the message "later"` + "\n",
	} {
		if n := logs.count(line); n != 1 {
			t.Errorf("%d lines %q in the log, want 1", n, line)
		}
	}
}

func TestServosInTheWelcome(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	c, w := overviewClient(t, sock, nil)
	if !reflect.DeepEqual(w.Servos, &[]uuid.UUID{}) {
		t.Fatalf("on an empty core: %+v, want []", w.Servos)
	}
	u, v := uuid.MustParse("00000000-0000-7000-8000-000000000001"), uuid.MustParse("00000000-0000-7000-8000-000000000002")
	sv, _ := servo(t, sock, v, resume{})
	c.read(1) // its servoConnected
	_, w = overviewClient(t, sock, nil)
	if !reflect.DeepEqual(w.Servos, &[]uuid.UUID{v}) {
		t.Fatalf("with a Servo: %+v, want [V]", w.Servos)
	}
	su, _ := servo(t, sock, u, resume{})
	c.read(1)
	_, w = overviewClient(t, sock, nil)
	if !reflect.DeepEqual(w.Servos, &[]uuid.UUID{u, v}) {
		t.Fatalf("with two Servos: %+v, want [U V], in the order of their ids", w.Servos)
	}
	su.conn.Close()
	c.read(1) // its servoLost
	_, w = client(t, sock, &protocol.Cursor{Core: w.Core})
	if w.Servos != nil {
		t.Fatalf("with a cursor: %+v, want none", w.Servos)
	}
	sv.conn.Close()
	if e := c.read(1)[0]; e.Body != (protocol.ServoLost{}) {
		t.Fatalf("entry %+v, want servoLost", e)
	}
	_, w = overviewClient(t, sock, nil)
	if !reflect.DeepEqual(w.Servos, &[]uuid.UUID{}) {
		t.Fatalf("after the loss: %+v, want []", w.Servos)
	}
}
