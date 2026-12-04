package servo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"runtime/pprof"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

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
	if err != nil {
		t.Fatal(err)
	}
	// A role that the test stops can still hold a file here for a moment, and
	// a folder left in /tmp fails no test.
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// startServo runs a Servo of cfg, in a new data folder when cfg has no Dir,
// and with the log of the test when it has no Log. stop ends its ctx: run
// must then return nil within waitLimit, with no goroutine of the Servo left. The
// cleanup of the test calls stop.
func startServo(t *testing.T, cfg Config) (*servo, func()) {
	t.Helper()
	if cfg.Dir == "" {
		cfg.Dir = t.TempDir()
	}
	s, err := newServo(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.run(ctx) }()
	stop := sync.OnceFunc(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("run: %v, want nil when ctx ends", err)
			}
		case <-time.After(waitLimit):
			t.Errorf("run still runs %v after its ctx ended", waitLimit)
			return
		}
		var stacks strings.Builder
		if err := pprof.Lookup("goroutine").WriteTo(&stacks, 1); err != nil {
			t.Errorf("write the goroutines: %v", err)
		}
		if strings.Contains(stacks.String(), "servo.(*servo).") {
			t.Errorf("a goroutine of the Servo runs after run returned:\n%s", stacks.String())
		}
	})
	t.Cleanup(stop)
	return s, stop
}

// fakeCore takes the place of the core: a listener on a socket.
type fakeCore struct {
	t    *testing.T
	ln   *net.UnixListener
	sock string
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
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return &fakeCore{t: t, ln: ln, sock: sock}
}

// accept takes the next connection of the Servo, and reads its hello. It
// fails the test after waitLimit.
func (f *fakeCore) accept() (*peer, protocol.Hello) {
	f.t.Helper()
	if err := f.ln.SetDeadline(time.Now().Add(waitLimit)); err != nil {
		f.t.Fatal(err)
	}
	nc, err := f.ln.Accept()
	if err != nil {
		f.t.Fatalf("no connection of the Servo: %v", err)
	}
	f.t.Cleanup(func() { nc.Close() })
	p := &peer{t: f.t, conn: nc, r: protocol.NewReader(nc), w: protocol.NewWriter(nc)}
	m := p.next()
	h, ok := m.(protocol.Hello)
	if !ok || h.Role != protocol.RoleServo || h.Version != protocol.Version || h.Servo == nil {
		f.t.Fatalf("got %#v, want the hello of a Servo", m)
	}
	return p, h
}

// peer is one connection of the Servo, on the side of the fake core.
type peer struct {
	t    *testing.T
	conn net.Conn
	r    *protocol.Reader
	w    *protocol.Writer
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

// closed reports whether the Servo closes the connection within waitLimit. It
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

// welcome answers the hello with stored, and waits until the Servo takes
// it. A test emits only after it, as a session starts only after a welcome.
func (p *peer) welcome(s *servo, stored int64) {
	p.t.Helper()
	p.send(protocol.Welcome{Version: protocol.Version, Core: uuid.NewV7(), Stored: stored})
	deadline := time.Now().Add(waitLimit)
	for {
		s.mu.Lock()
		taken := s.conn != nil
		s.mu.Unlock()
		if taken {
			return
		}
		if time.Now().After(deadline) {
			p.t.Fatalf("the Servo takes no welcome within %v", waitLimit)
		}
		time.Sleep(time.Millisecond)
	}
}

// event reads the next message, which must be the event seq.
func (p *peer) event(seq int64) protocol.Event {
	p.t.Helper()
	m := p.next()
	ev, ok := m.(protocol.Event)
	if !ok || ev.Seq != seq {
		p.t.Fatalf("got %#v, want event %d", m, seq)
	}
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
	if !first.closed() {
		t.Fatal("the connection stays open after a bad line")
	}
	f.accept()
	if n := logs.count("[WARN] closed: the core: "); n != 1 {
		t.Errorf("%d closed lines in the log, want 1", n)
	}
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
	if id := *first.Servo; id == uuid.Nil() || *second.Servo != id {
		t.Fatalf("ids %v and %v, want one id that is not nil", id, *second.Servo)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "id")); err != nil || !strings.Contains(string(b), first.Servo.String()) {
		t.Fatalf("the file id holds %q (%v), want %v", b, err, *first.Servo)
	}
}

// A file id that holds no id stops the Servo, and stays as it is: the core
// knows the old id, and a new id would make each session of it lost.
func TestIDFileWithNoID(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "id")
	if err := os.WriteFile(path, []byte("not an id\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := newServo(Config{Dir: dir}); err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("newServo: %v, want an error that names %s", err, path)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "not an id\n" {
		t.Fatalf("the file holds %q (%v), want what it held", b, err)
	}
}

// The first welcome sets the next number to stored + 1. The hello before it
// has no last, as the Servo has given no number.
func TestNumbersStartAfterStored(t *testing.T) {
	f := listen(t)
	s, _ := startServo(t, Config{Core: f.sock})
	p, h := f.accept()
	if h.Last != nil {
		t.Fatalf("the hello has last %d, want none before the first number", *h.Last)
	}
	p.welcome(s, 41)
	sid := uuid.NewV7()
	texts := []string{"a", "b", "c"}
	before := time.Now().UnixMilli()
	for _, text := range texts {
		if !s.emit(sid, protocol.AgentText{Text: text}) {
			t.Fatal("emit gave false")
		}
	}
	after := time.Now().UnixMilli()
	for i, text := range texts {
		ev := p.event(int64(42 + i))
		if ev.Session != sid || ev.Body != (protocol.AgentText{Text: text}) || ev.At < before || ev.At > after {
			t.Fatalf("event %+v, want %q of session %v, at %d to %d", ev, text, sid, before, after)
		}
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
	if h.Last == nil {
		t.Fatal("the hello has no last, want 3")
	}
	if *h.Last != 3 {
		t.Fatalf("the hello has last %d, want 3", *h.Last)
	}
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
// the core listens.
func TestConnectsWhenTheCoreComes(t *testing.T) {
	sock := filepath.Join(shortDir(t), "magos.sock")
	startServo(t, Config{Core: sock})
	// Not a wait for an event: in this case the core comes 300 ms after the
	// Servo.
	time.Sleep(300 * time.Millisecond)
	f := listenAt(t, sock)
	begin := time.Now()
	f.accept()
	if d := time.Since(begin); d > 2500*time.Millisecond {
		t.Fatalf("the hello came %v after the core listened, want at most 2.5 s", d)
	}
}

// A versionMismatch stops the Servo: run returns its error.
func TestVersionMismatchStops(t *testing.T) {
	f := listen(t)
	s, err := newServo(Config{Dir: t.TempDir(), Core: f.sock})
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	done := make(chan error, 1)
	go func() { done <- s.run(ctx) }()
	p, _ := f.accept()
	p.send(protocol.VersionMismatch{Version: 2, Theirs: protocol.Version})
	select {
	case err := <-done:
		if want := "the core speaks version 2, and this Servo 1"; err == nil || err.Error() != want {
			t.Fatalf("run: %v, want %q", err, want)
		}
	case <-time.After(waitLimit):
		t.Fatalf("run still runs %v after the versionMismatch", waitLimit)
	}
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
	if err := second.conn.(*net.UnixConn).SetWriteBuffer(4096); err != nil {
		t.Fatal(err)
	}
	second.welcome(s, 0)
	for seq := range int64(2000) {
		second.event(seq + 1)
		if err := second.conn.SetWriteDeadline(time.Now().Add(waitLimit)); err != nil {
			t.Fatal(err)
		}
		if err := second.w.Write(protocol.Ack{Seq: seq + 1}); err != nil {
			t.Fatalf("the ack of event %d: %v", seq+1, err)
		}
	}
}

// The goroutine that reads the connection never waits for a fetch either: the
// parts go in a goroutine of their own. So while the core does not read the
// parts, the Servo reads the acks.
func TestKeepsReadingWhileAFetchWrites(t *testing.T) {
	s, _, p := connected(t, Config{})
	id := uuid.NewV7()
	data := make([]byte, 3*partBytes)
	if err := os.WriteFile(s.filePath(id), data, 0o600); err != nil {
		t.Fatal(err)
	}
	// With the small send buffer of TestKeepsReadingWhileItSendsAgain, acks
	// that the Servo does not read stop this side. The 3 MiB of the parts do
	// not fit in the buffers of the socket, so the fetch waits until this
	// side reads them.
	if err := p.conn.(*net.UnixConn).SetWriteBuffer(4096); err != nil {
		t.Fatal(err)
	}
	fetch := protocol.Fetch{ID: uuid.NewV7(), File: &id}
	p.send(fetch)
	for seq := range int64(2000) {
		if err := p.conn.SetWriteDeadline(time.Now().Add(waitLimit)); err != nil {
			t.Fatal(err)
		}
		if err := p.w.Write(protocol.Ack{Seq: seq + 1}); err != nil {
			t.Fatalf("the ack %d: %v", seq+1, err)
		}
	}
	if got := p.fetched(fetch.ID); sum(got) != sum(data) {
		t.Fatalf("the parts hold %d bytes with the SHA-256 %s, want the %d bytes of the file", len(got), sum(got), len(data))
	}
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
	if n := logs.count(`[WARN] skipped: the core sent the message "later"` + "\n"); n != 1 {
		t.Errorf("%d skipped lines, want 1", n)
	}
	s.emit(uuid.NewV7(), protocol.AgentText{Text: "on the same connection"})
	p.event(1)
}
