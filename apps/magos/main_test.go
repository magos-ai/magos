package main

import (
	"bufio"
	"crypto/sha256"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
	"github.com/magos-ai/magos/apps/magos/internal/servo"
	_ "modernc.org/sqlite"
)

var recordCases = flag.Bool("record-cases", false, "TestTwoProcesses writes packages/protocol/cases/two-processes.json")

// TestMain runs main when a test starts this binary as the program magos.
func TestMain(m *testing.M) {
	if os.Getenv("MAGOS_RUN_MAIN") == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

// A role runs until Ctrl-C or the SIGTERM of launchd, and then exits with 0.
// The role and the signal do not depend on each other in run, so each one
// is in one case.
func TestRoleRunsUntilSignal(t *testing.T) {
	for _, tc := range []struct {
		command, role string
		sig           os.Signal
	}{
		{"serve", "The core", os.Interrupt},
		{"servo", "The Servo", syscall.SIGTERM},
	} {
		t.Run(tc.command+" "+tc.sig.String(), func(t *testing.T) {
			dir := shortDir(t)
			args := []string{tc.command, "--data", filepath.Join(dir, "data")}
			if tc.command == "servo" {
				// No core listens here, so the Servo waits for it.
				args = append(args, "--core", filepath.Join(dir, "none.sock"))
			}
			cmd, r := startRole(t, nil, args...)
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			out := bufio.NewReader(r)
			if line, err := out.ReadString('\n'); line != tc.role+" runs.\n" {
				t.Fatalf("first line %q (%v), want %q", line, err, tc.role+" runs.\n")
			}
			select {
			case err := <-done:
				t.Fatalf("magos %s stopped before the signal: %v", tc.command, err)
			case <-time.After(100 * time.Millisecond):
			}
			if err := cmd.Process.Signal(tc.sig); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("after %v: %v, want exit 0", tc.sig, err)
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("magos %s still runs 5 s after %v", tc.command, tc.sig)
			}
			// The deadline of the first line must not cut this read. A new
			// one still ends it when another process holds the pipe open.
			r.SetReadDeadline(time.Now().Add(5 * time.Second))
			rest, err := io.ReadAll(out)
			if want := "Stop it with Ctrl-C.\n" + tc.role + " stopped.\n"; err != nil || string(rest) != want {
				t.Errorf("output after the first line %q (%v), want %q", rest, err, want)
			}
		})
	}
}

// shortDir makes a folder with a short path, as a socket in it needs.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "mg")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// startRole starts this binary as `magos args...` with env added.
func startRole(t *testing.T, env []string, args ...string) (*exec.Cmd, *os.File) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(append(os.Environ(), "MAGOS_RUN_MAIN=1"), env...)
	cmd.Stderr = w
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	w.Close()
	t.Cleanup(func() { cmd.Process.Kill() })
	r.SetReadDeadline(time.Now().Add(5 * time.Second))
	return cmd, r
}

// An error of the core stops magos with exit 1, and its last line says why.
func TestCoreErrorStopsMagos(t *testing.T) {
	dir := shortDir(t)
	data := filepath.Join(dir, strings.Repeat("d", 104-len("/magos.sock")-len(dir)-1))
	if n := len(filepath.Join(data, "magos.sock")); n != 104 {
		t.Fatalf("the socket path of the test is %d bytes, want 104", n)
	}
	cmd, r := startRole(t, nil, "serve", "--data", data)
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("output %q: %v", out, err)
	}
	err = cmd.Wait()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Errorf("magos serve: %v, want exit 1", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if last := lines[len(lines)-1]; !strings.HasPrefix(last, "The core stopped: the socket path") {
		t.Errorf("last line %q, want \"The core stopped: the socket path…\"", last)
	}
}

// A second role on a folder that another one holds stops with exit 1.
func TestSecondRoleOnTheSameFolderStops(t *testing.T) {
	for _, tc := range []struct {
		command, name string
	}{
		{"serve", "core"},
		{"servo", "Servo"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			dir := shortDir(t)
			args := []string{tc.command, "--data", dir}
			if tc.command == "servo" {
				// No core listens here, so the Servo does not reach the core
				// at the default path of this computer.
				args = append(args, "--core", filepath.Join(dir, "none.sock"))
			}
			first, out := startRole(t, nil, args...)
			if line, err := bufio.NewReader(out).ReadString('\n'); err != nil {
				t.Fatalf("first role: %q (%v)", line, err)
			}
			second, out2 := startRole(t, nil, args...)
			got, _ := io.ReadAll(out2)
			err := second.Wait()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 1 {
				t.Errorf("second role: %v, want exit 1", err)
			}
			want := "Another " + tc.name + " runs on " + dir + ".\nStop it, or give another --data.\n"
			if string(got) != want {
				t.Errorf("second role printed %q, want %q", got, want)
			}
			if first.ProcessState != nil {
				t.Errorf("the first role stopped")
			}
		})
	}
}

// With no --data, each role keeps its folder under the config folder.
func TestDefaultDataFolder(t *testing.T) {
	home := shortDir(t)
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	cfg, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []struct{ command, folder string }{
		{"serve", "core"},
		{"servo", "servo"},
	} {
		t.Run(role.command, func(t *testing.T) {
			_, out := startRole(t, nil, role.command)
			if line, err := bufio.NewReader(out).ReadString('\n'); err != nil {
				t.Fatalf("first line %q (%v)", line, err)
			}
			if _, err := os.Stat(filepath.Join(cfg, "Magos", role.folder, "lock")); err != nil {
				t.Error(err)
			}
		})
	}
}

// A call that runs no role exits at once. With no command, magos prints the
// usage. Any other wrong call says what is wrong, and then the next step.
func TestCallsWithoutARole(t *testing.T) {
	const wantUsage = "Usage: magos <command> [flags]\n\nCommands:\n" +
		"  serve  Run the core.\n  servo  Run the Servo.\n  help   Show this help.\n\n" +
		"Flags:\n  serve --data <folder>\n  servo --data <folder> --core <socket>\n"
	const serveText = "\"magos serve\" takes only --data <folder>.\nRun \"magos help\" for the flags.\n"
	const servoText = "\"magos servo\" takes only --data <folder> and --core <socket>.\nRun \"magos help\" for the flags.\n"
	for _, tc := range []struct {
		args           []string
		want           int
		stdout, stderr string
	}{
		{nil, 2, "", wantUsage},
		{[]string{"nope"}, 2, "", "Unknown command \"nope\".\nRun \"magos help\" for the commands.\n"},
		{[]string{"nope", "extra"}, 2, "", "Unknown command \"nope\".\nRun \"magos help\" for the commands.\n"},
		{[]string{"serve", "extra"}, 2, "", serveText},
		{[]string{"serve", "--core", "x"}, 2, "", serveText},
		{[]string{"serve", "--data", "x", "extra"}, 2, "", serveText},
		{[]string{"serve", "-h"}, 2, "", serveText},
		{[]string{"servo", "extra"}, 2, "", servoText},
		{[]string{"servo", "--nope"}, 2, "", servoText},
		{[]string{"servo", "--help"}, 2, "", servoText},
		{[]string{"help"}, 0, wantUsage, ""},
		{[]string{"-h"}, 0, wantUsage, ""},
		{[]string{"--help"}, 0, wantUsage, ""},
	} {
		var stdout, stderr strings.Builder
		got := run(tc.args, &stdout, &stderr)
		if got != tc.want || stdout.String() != tc.stdout || stderr.String() != tc.stderr {
			t.Errorf("magos %q: exit %d, stdout %q, stderr %q; want %d, %q, %q",
				tc.args, got, stdout.String(), stderr.String(), tc.want, tc.stdout, tc.stderr)
		}
	}
}

// TestTwoProcesses runs the core and the Servo as two processes, with the
// clients A, B and C in the test. The core stops four times at a point of
// MAGOS_TEST_STOP and twice by SIGKILL, and the Servo once by SIGKILL. Then
// the log holds each event of the Servo once, no start goes twice, each
// question has one answer, and the clients and core.db give one overview.
// With -record-cases, the entries of C become cases/two-processes.json.
func TestTwoProcesses(t *testing.T) {
	dir := shortDir(t)
	s := &scene{t: t, coreDir: filepath.Join(dir, "core"), servoDir: filepath.Join(dir, "servo")}
	s.sock = filepath.Join(s.coreDir, "magos.sock")
	t.Cleanup(s.logOnFailure)

	// 1. The core stops when the first event of the Servo comes.
	core := s.startCore("beforeStore")
	sv := s.startServo()
	a, b := connect(t, "A", s.sock), connect(t, "B", s.sock)

	// 2. The first event is the taken of the start of S1.
	choice := protocol.Choice{FreeText: true, Options: []protocol.Option{
		{Label: "Add a test", Description: "The safe way.", Recommended: true},
		{Label: "Ship it", Description: "The fast way."},
	}}
	d1 := a.dispatch(s.since,
		servo.Step{Step: "text", Text: "I read the issue."},
		servo.Step{Step: "tool", Name: "Bash", Arg: "ls", Output: "main.go"},
		servo.Step{Step: "file", Size: 1024},
		servo.Step{Step: "question", Header: "Next", Text: "What comes next?", Choice: &choice, Attach: true},
		servo.Step{Step: "end", Outcome: protocol.EndingDone})
	core.stoppedAt(t, "beforeStore")

	// 3. The core stops after it stores the first event that the Servo sends
	// again, before its ack.
	core = s.startCore("afterStore")
	core.stoppedAt(t, "afterStore")

	// 4. The welcome names that event, and the Servo sends only the rest.
	core = s.startCore("")
	s1 := a.session(d1)
	q1 := a.question(s1)
	b.question(s1)

	// 5. The core stops after it stores the answer X, before its result and
	// its reply.
	core.stop(t, syscall.SIGKILL)
	core = s.startCore("afterAnswer")
	x := uuid.NewV7()
	a.send(x, protocol.Answer{ID: x, Question: q1.ID, Options: []int64{0}, Text: new("a comment")})
	core.stoppedAt(t, "afterAnswer")

	// 6. A sends X again, and this core sends the reply.
	core = s.startCore("")
	a.outcome(x, protocol.OutcomeAlreadyDone)
	y := uuid.NewV7()
	b.send(y, protocol.Answer{ID: y, Question: q1.ID, Options: []int64{1}})
	b.outcome(y, protocol.OutcomeAlreadyAnswered)
	a.status(s1, protocol.StatusDone)

	// 7. The core stops after it stores the dispatch D, before its result and
	// its start.
	core.stop(t, syscall.SIGKILL)
	core = s.startCore("afterDispatch")
	d := a.dispatch(s.since, servo.Step{Step: "end"})
	core.stoppedAt(t, "afterDispatch")

	// 8. A sends D again. The start of S4 never went, so S4 is lost.
	core = s.startCore("")
	s4 := a.session(d)
	if r := a.outcome(d, protocol.OutcomeAlreadyDone); r.Session == nil || *r.Session != s4 {
		t.Fatalf("the result of D is %s, want the session %v", marshal(t, r), s4)
	}
	a.status(s4, protocol.StatusLost)

	// 9. S2 makes a file larger than a message, asks in text, and ends a turn.
	d2 := a.dispatch(s.since,
		servo.Step{Step: "file", Size: 20971520},
		servo.Step{Step: "question", Header: "Author", Text: "Who signs the notes?"},
		servo.Step{Step: "turn"},
		servo.Step{Step: "end", Outcome: protocol.EndingDone})
	s2 := a.session(d2)
	_, file := find(a, func(e protocol.LogEntry, _ protocol.FileRef) bool { return *e.Session == s2 })
	f1 := uuid.NewV7()
	a.send(f1, protocol.Fetch{ID: f1, File: &file.ID})
	a.outcome(f1, protocol.OutcomeDone)
	if data := a.fetched(f1); len(data) != 20971520 || fmt.Sprintf("%x", sha256.Sum256(data)) != file.SHA256 {
		t.Fatalf("the parts hold %d bytes, want 20971520 bytes with the SHA-256 %s", len(data), file.SHA256)
	}
	q2 := a.question(s2)
	a2 := uuid.NewV7()
	a.send(a2, protocol.Answer{ID: a2, Question: q2.ID, Text: new("the Magos team")})
	a.outcome(a2, protocol.OutcomeDone)
	find(a, func(e protocol.LogEntry, _ protocol.TurnEnded) bool { return *e.Session == s2 })
	a.status(s2, protocol.StatusWaiting)
	m := uuid.NewV7()
	a.send(m, protocol.Send{ID: m, Session: s2, Text: "go on"})
	a.outcome(m, protocol.OutcomeDone)
	a.status(s2, protocol.StatusDone)

	// 10. The Servo stops while S5 waits at its turn. Its new process does not
	// hold S5.
	d5 := a.dispatch(s.since, servo.Step{Step: "text", Text: "Over to you."}, servo.Step{Step: "turn"})
	s5 := a.session(d5)
	turn, _ := find(a, func(e protocol.LogEntry, _ protocol.TurnEnded) bool { return *e.Session == s5 })
	sv.stop(t, syscall.SIGKILL)
	find(a, func(e protocol.LogEntry, _ protocol.ServoLost) bool { return e.Seq > turn.Seq })
	f2 := uuid.NewV7()
	a.send(f2, protocol.Fetch{ID: f2, File: &file.ID})
	a.outcome(f2, protocol.OutcomeUnavailable)
	sv = s.startServo()
	a.status(s5, protocol.StatusLost)

	// 11. B connects again with its cursor while S3 runs.
	d3 := a.dispatch(s.since,
		servo.Step{Step: "text", Text: "I fix the typo."},
		servo.Step{Step: "tool", Name: "Edit", Arg: "README.md", Output: "Saved."},
		servo.Step{Step: "end", Outcome: protocol.EndingDone})
	b.drop()
	s3 := a.session(d3)
	a.status(s3, protocol.StatusDone)
	b.status(s3, protocol.StatusDone)

	// 12. C has no cursor, so it reads the whole log.
	c := connect(t, "C", s.sock)
	c.status(s3, protocol.StatusDone)

	// 13. A client that goes adds no entry. A core that stops adds none, and
	// so neither does the Servo after it.
	a.close()
	b.close()
	c.close()
	for _, p := range []*proc{core, sv} {
		if err := p.stop(t, syscall.SIGTERM); err != nil {
			t.Errorf("%s after SIGTERM: %v, want exit 0", p.name, err)
		}
	}

	// I-3: each role keeps its own folder, and the socket is the one file
	// that both open.
	holdsOnly(t, s.coreDir, "core.db", "core.db-wal", "core.db-shm", "magos.sock", "lock")
	holdsOnly(t, s.servoDir, "id", "lock", "files", "logs")

	log, numbers := readLog(t, s.coreDir)
	slices.Sort(numbers)
	for i, n := range numbers {
		if n != int64(i+1) {
			t.Fatalf("the numbers of the Servo in core.db are %v, want 1 to %d, each once", numbers, len(numbers))
		}
	}
	seen := map[string]bool{}
	for _, p := range slices.Concat(s.cores, s.servos) {
		for line := range strings.Lines(string(p.out)) {
			switch {
			case strings.HasPrefix(line, "copy:"):
				t.Errorf("%s printed %q", p.name, line)
			case strings.HasPrefix(line, "got start ") && seen[line]:
				t.Errorf("the Servos printed %q more than once", line)
			}
			seen[line] = true
		}
	}

	var folded protocol.Overview
	for _, e := range log {
		folded = protocol.Fold(folded, e)
	}
	for id, want := range map[uuid.UUID]protocol.Status{
		s1: protocol.StatusDone, s2: protocol.StatusDone, s3: protocol.StatusDone,
		s4: protocol.StatusLost, s5: protocol.StatusLost,
	} {
		i := slices.IndexFunc(folded.Sessions, func(x protocol.Session) bool { return x.ID == id })
		if i < 0 || folded.Sessions[i].Status != want {
			t.Errorf("session %v is not %s in the fold of core.db", id, want)
		}
	}

	// In S1, S2 and S3, one answered names each question, and one taken names
	// each command. S3 asks no question.
	named := map[uuid.UUID]int{}
	for _, e := range log {
		switch body := e.Body.(type) {
		case protocol.Answered:
			named[body.Question]++
		case protocol.Taken:
			named[body.Command]++
		}
	}
	for _, e := range log {
		if id, ok := once(e.Body); ok && slices.Contains([]uuid.UUID{s1, s2, s3}, *e.Session) && named[id] != 1 {
			t.Errorf("entry %d: %d answered or taken entries name %v, want 1", e.Seq, named[id], id)
		}
	}

	want := marshal(t, folded)
	for _, cl := range []*client{a, b, c} {
		if got := marshal(t, cl.overview); got != want {
			t.Errorf("the overview of client %s is\n%s\nwant the fold of core.db\n%s", cl.name, got, want)
		}
	}
	if len(c.entries) != len(log) {
		t.Errorf("client C read %d entries, and core.db holds %d", len(c.entries), len(log))
	}
	if *recordCases {
		writeCase(t, c.entries, c.overview)
	}
}

// scene holds the folders and the processes of TestTwoProcesses.
type scene struct {
	t                       *testing.T
	coreDir, servoDir, sock string
	// since is the clock in ms just before the last start of a role. A role
	// needs more than 1 ms to start, so each entry that the core makes after
	// that start has a later at, and each entry made before it does not.
	since         int64
	cores, servos []*proc
}

// startCore starts the core with MAGOS_TEST_STOP=stop. With "", the core runs
// until a signal.
func (s *scene) startCore(stop string) *proc {
	s.since = time.Now().UnixMilli()
	p := start(s.t, "the core", []string{"MAGOS_TEST_STOP=" + stop}, "serve", "--data", s.coreDir)
	s.cores = append(s.cores, p)
	return p
}

// startServo starts the Servo with the harness script.
func (s *scene) startServo() *proc {
	s.since = time.Now().UnixMilli()
	p := start(s.t, "the Servo", []string{"MAGOS_SCRIPT_HARNESS=1"}, "servo", "--data", s.servoDir, "--core", s.sock)
	s.servos = append(s.servos, p)
	return p
}

// logOnFailure logs the output of each process when the test fails. It runs
// after the cleanups of startRole, which kill the processes.
func (s *scene) logOnFailure() {
	if !s.t.Failed() {
		return
	}
	for _, p := range slices.Concat(s.cores, s.servos) {
		<-p.exited
		s.t.Logf("%s printed:\n%s", p.name, p.out)
	}
}

// proc is a role that runs as a process of its own. out and err are set
// once exited is closed.
type proc struct {
	name   string
	cmd    *exec.Cmd
	out    []byte
	err    error
	exited chan struct{}
}

// start starts `magos args...` with env, and reads its output until it exits.
func start(t *testing.T, name string, env []string, args ...string) *proc {
	t.Helper()
	cmd, r := startRole(t, env, args...)
	r.SetReadDeadline(time.Time{}) // The role runs past the deadline of startRole.
	p := &proc{name: name, cmd: cmd, exited: make(chan struct{})}
	go func() {
		p.out, _ = io.ReadAll(r)
		p.err = cmd.Wait()
		close(p.exited)
	}()
	return p
}

// wait waits at most 10 s for p to exit, and gives the error of its Wait.
func (p *proc) wait(t *testing.T) error {
	t.Helper()
	select {
	case <-p.exited:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s still runs after 10 s", p.name)
	}
	return p.err
}

// stoppedAt checks that p exits with 3 after the line "stop: <point>".
func (p *proc) stoppedAt(t *testing.T, point string) {
	t.Helper()
	err := p.wait(t)
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 3 || !slices.Contains(strings.Split(string(p.out), "\n"), "stop: "+point) {
		t.Fatalf("%s ended with %v and printed %q, want exit 3 after the line stop: %s", p.name, err, p.out, point)
	}
}

// stop sends sig to p, and gives the error of its Wait.
func (p *proc) stop(t *testing.T, sig syscall.Signal) error {
	t.Helper()
	if err := p.cmd.Process.Signal(sig); err != nil {
		t.Fatal(err)
	}
	return p.wait(t)
}

// client is a client of the core, as the Mac app will be. It keeps its cursor
// and its entries, and fails the test on an entry whose number is not the one
// after its last. When its connection ends, it connects again with its
// cursor, and sends again each command that has no result, with the same id.
type client struct {
	t          *testing.T
	name, sock string
	quit, done chan struct{} // close closes quit, and run closes done.

	// mu guards the fields below. changed is closed at each change of them,
	// and made again.
	mu       sync.Mutex
	changed  chan struct{}
	nc       net.Conn         // nil between two connections
	w        *protocol.Writer // nil until the welcome of nc
	core     uuid.UUID
	welcomes int
	entries  []protocol.LogEntry
	overview protocol.Overview
	waiting  []command // the commands with no result, in the order of their sends
	results  map[uuid.UUID]protocol.CommandResult
	parts    map[uuid.UUID][]byte // the data of the parts of each fetch
}

type command struct {
	id uuid.UUID
	m  protocol.Message
}

// connect starts the client name of the core at sock, and waits for its
// first welcome. Its first hello has no cursor.
func connect(t *testing.T, name, sock string) *client {
	t.Helper()
	c := &client{
		t: t, name: name, sock: sock, quit: make(chan struct{}), done: make(chan struct{}),
		changed: make(chan struct{}), results: map[uuid.UUID]protocol.CommandResult{}, parts: map[uuid.UUID][]byte{},
	}
	go c.run()
	t.Cleanup(c.close)
	c.wait("welcome", func() bool { return c.welcomes > 0 })
	return c
}

// run connects to the core until the client is closed. While the core is
// away, it dials every 10 ms.
func (c *client) run() {
	defer close(c.done)
	for {
		if nc, err := net.Dial("unix", c.sock); err == nil {
			c.serve(nc)
		}
		select {
		case <-c.quit:
			return
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// serve sends the hello on nc, with the cursor after the first welcome, and
// reads nc until it ends. Once the client is closed, it sends nothing.
func (c *client) serve(nc net.Conn) {
	defer nc.Close()
	r, w := protocol.NewReader(nc), protocol.NewWriter(nc)
	c.mu.Lock()
	select {
	case <-c.quit:
		c.mu.Unlock()
		return
	default:
	}
	c.nc = nc
	h := protocol.Hello{Role: protocol.RoleApp, Version: protocol.Version}
	if c.welcomes > 0 {
		// The entries run from 1 with no gap: their count is the last number.
		h.Cursor = &protocol.Cursor{Core: c.core, Seq: int64(len(c.entries))}
	}
	c.mu.Unlock()
	err := w.Write(h)
	for err == nil {
		var m protocol.Message
		if m, err = r.Read(); err == nil {
			c.mu.Lock()
			err = c.take(w, m)
			close(c.changed) // This wakes each wait.
			c.changed = make(chan struct{})
			c.mu.Unlock()
		}
	}
	c.mu.Lock()
	c.nc, c.w = nil, nil
	c.mu.Unlock()
}

// take takes a message of the core that came on the connection of w. It
// gives an error that ends the connection. The caller holds c.mu.
func (c *client) take(w *protocol.Writer, m protocol.Message) error {
	switch m := m.(type) {
	case protocol.Welcome:
		if m.Reset {
			c.t.Errorf("client %s: the core does not take its cursor", c.name)
		}
		c.core, c.w = m.Core, w
		c.welcomes++
		for _, cmd := range c.waiting {
			if err := w.Write(cmd.m); err != nil {
				return err
			}
		}
	case protocol.LogEntry:
		if want := int64(len(c.entries)) + 1; m.Seq != want {
			c.t.Errorf("client %s: got entry %d, want entry %d", c.name, m.Seq, want)
			return errors.New("an entry out of order")
		}
		c.entries = append(c.entries, m)
		c.overview = protocol.Fold(c.overview, m)
	case protocol.CommandResult:
		c.results[m.ID] = m
		c.waiting = slices.DeleteFunc(c.waiting, func(cmd command) bool { return cmd.id == m.ID })
	case protocol.Part:
		c.parts[m.ID] = append(c.parts[m.ID], m.Data...)
	}
	return nil
}

// wait waits at most 10 s until ok holds. ok runs with c.mu held.
func (c *client) wait(what string, ok func() bool) {
	c.t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		c.mu.Lock()
		done, changed := ok(), c.changed
		c.mu.Unlock()
		if done {
			return
		}
		select {
		case <-changed:
		case <-deadline:
			c.t.Fatalf("client %s: no %s within 10 s", c.name, what)
		}
	}
}

// send sends the command m, whose id is id, and keeps it until its result.
// With no welcome now, the next welcome sends it.
func (c *client) send(id uuid.UUID, m protocol.Message) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.waiting = append(c.waiting, command{id, m})
	if c.w != nil {
		c.w.Write(m) // After a failed write, the next welcome sends m again.
	}
}

// dispatch waits for a servoConnected after since, as the core refuses a
// dispatch with no Servo. Then it dispatches a script of steps.
func (c *client) dispatch(since int64, steps ...servo.Step) uuid.UUID {
	c.t.Helper()
	find(c, func(e protocol.LogEntry, _ protocol.ServoConnected) bool { return e.At > since })
	prompt, err := protocol.Marshal(steps)
	if err != nil {
		c.t.Fatal(err)
	}
	id := uuid.NewV7()
	c.send(id, protocol.Dispatch{ID: id, Harness: "script", Prompt: string(prompt)})
	return id
}

// outcome waits for the result of command id, and checks its outcome.
func (c *client) outcome(id uuid.UUID, o protocol.Outcome) (r protocol.CommandResult) {
	c.t.Helper()
	c.wait("result of "+id.String(), func() bool {
		var ok bool
		r, ok = c.results[id]
		return ok
	})
	if r.Outcome != o {
		c.t.Fatalf("client %s: the result of %v is %s, want the outcome %s", c.name, id, marshal(c.t, r), o)
	}
	return r
}

// fetched gives the data of the parts of fetch id.
func (c *client) fetched(id uuid.UUID) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.parts[id]
}

// session waits for the dispatched of command id, and gives its session.
func (c *client) session(id uuid.UUID) uuid.UUID {
	c.t.Helper()
	e, _ := find(c, func(_ protocol.LogEntry, d protocol.Dispatched) bool { return d.Command == id })
	return *e.Session
}

// status waits until session id has the status st, and gives the session.
func (c *client) status(id uuid.UUID, st protocol.Status) (s protocol.Session) {
	c.t.Helper()
	c.wait(fmt.Sprintf("session %v %s", id, st), func() bool {
		i := slices.IndexFunc(c.overview.Sessions, func(x protocol.Session) bool { return x.ID == id })
		if i >= 0 {
			s = c.overview.Sessions[i]
		}
		return i >= 0 && s.Status == st
	})
	return s
}

// question waits until session id waits at one question, and gives it.
func (c *client) question(id uuid.UUID) protocol.Question {
	c.t.Helper()
	s := c.status(id, protocol.StatusWaiting)
	if len(s.Questions) != 1 {
		c.t.Fatalf("client %s: session %v waits with %d open questions, want 1", c.name, id, len(s.Questions))
	}
	return s.Questions[0]
}

// drop closes the connection, and waits until the client connects again.
func (c *client) drop() {
	c.t.Helper()
	c.mu.Lock()
	n := c.welcomes
	if c.nc != nil {
		c.nc.Close()
	}
	c.mu.Unlock()
	c.wait("new welcome", func() bool { return c.welcomes > n })
}

// close stops the client, and waits for its goroutine.
func (c *client) close() {
	c.mu.Lock()
	select {
	case <-c.quit:
	default:
		close(c.quit)
	}
	if c.nc != nil {
		c.nc.Close()
	}
	c.mu.Unlock()
	<-c.done
}

// find waits for the first entry of c with a body of the type T that ok
// accepts, and gives the entry and its body.
func find[T protocol.EventBody](c *client, ok func(protocol.LogEntry, T) bool) (e protocol.LogEntry, b T) {
	c.t.Helper()
	c.wait(fmt.Sprintf("entry %T", b), func() bool {
		for _, e = range c.entries {
			var is bool
			if b, is = e.Body.(T); is && ok(e, b) {
				return true
			}
		}
		return false
	})
	return e, b
}

// once gives the id that exactly one entry must name: one answered names a
// question, and one taken names a command.
func once(body protocol.EventBody) (uuid.UUID, bool) {
	switch b := body.(type) {
	case protocol.Question:
		return b.ID, true
	case protocol.Dispatched:
		return b.Command, true
	case protocol.Sent:
		return b.Command, true
	case protocol.Answered:
		return b.Command, true
	case protocol.CancelRequested:
		return b.Command, true
	}
	return uuid.UUID{}, false
}

// readLog reads core.db in the folder dir: its entries, and the numbers that
// the Servo gave its events. SQLite writes each row as the JSON of an entry,
// so this read does not share the code of the core.
func readLog(t *testing.T, dir string) (log []protocol.LogEntry, numbers []int64) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(dir, "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT json_object('seq', seq, 'at', at, 'servo', servo,
		'session', session, 'body', json(body)), servo_seq FROM log ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var row string
		var number sql.NullInt64
		var e protocol.LogEntry
		if err := rows.Scan(&row, &number); err != nil {
			t.Fatal(err)
		}
		if err := protocol.Unmarshal([]byte(row), &e); err != nil {
			t.Fatal(err)
		}
		log = append(log, e)
		if number.Valid {
			numbers = append(numbers, number.Int64)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return log, numbers
}

// holdsOnly checks that the folder dir holds no name that is not in names.
func holdsOnly(t *testing.T, dir string, names ...string) {
	t.Helper()
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if !slices.Contains(names, f.Name()) {
			t.Errorf("the folder %s holds %s, want only %s", filepath.Base(dir), f.Name(), strings.Join(names, ", "))
		}
	}
}

// writeCase writes entries and o to packages/protocol/cases/two-processes.json,
// one entry a line and with no tag t, as the hand cases are.
func writeCase(t *testing.T, entries []protocol.LogEntry, o protocol.Overview) {
	t.Helper()
	type plain protocol.LogEntry // It has no MarshalJSONTo, so it has no tag.
	lines := make([]string, len(entries))
	for i, e := range entries {
		lines[i] = marshal(t, plain(e))
	}
	text := "{\n  \"entries\": [\n    " + strings.Join(lines, ",\n    ") + "\n  ],\n  \"overview\": " + marshal(t, o) + "\n}\n"
	if err := os.WriteFile(filepath.Join("..", "..", "packages", "protocol", "cases", "two-processes.json"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// marshal gives the JSON of v.
func marshal(t *testing.T, v any) string {
	t.Helper()
	b, err := protocol.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
