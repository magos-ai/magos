package main

import (
	"bufio"
	"crypto/sha256"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
	"uuid"

	_ "modernc.org/sqlite"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
	"github.com/magos-ai/magos/apps/magos/internal/servo"
)

// waitLimit is how long a test waits for a thing to happen. Under the race
// detector, a file of 20 MiB takes seconds to pass from a Servo through the
// core to a client, and a runner of CI took more than 10 s. A test waits this
// long only when it fails.
const waitLimit = 60 * time.Second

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
			case <-time.After(waitLimit):
				t.Fatalf("magos %s still runs %v after %v", tc.command, waitLimit, tc.sig)
			}
			// The deadline of the first line must not cut this read. A new
			// one still ends it when another process holds the pipe open.
			if err := r.SetReadDeadline(time.Now().Add(waitLimit)); err != nil {
				t.Fatal(err)
			}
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
	// A role that the test stops can still hold a file here for a moment, and
	// a folder left in /tmp fails no test.
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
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
	t.Cleanup(func() {
		_ = cmd.Process.Kill() // The role may have exited already.
	})
	if err := r.SetReadDeadline(time.Now().Add(waitLimit)); err != nil {
		t.Fatal(err)
	}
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

// A second role on a folder that another one holds stops with exit 1, and the
// first one runs on.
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
			// The first role still runs: a SIGTERM stops it with exit 0.
			if err := first.Process.Signal(syscall.SIGTERM); err != nil {
				t.Fatalf("SIGTERM to the first role: %v, want it to run", err)
			}
			done := make(chan error, 1)
			go func() { done <- first.Wait() }()
			select {
			case err := <-done:
				if err != nil {
					t.Errorf("the first role after SIGTERM: %v, want exit 0", err)
				}
			case <-time.After(waitLimit):
				t.Errorf("the first role still runs %v after SIGTERM", waitLimit)
			}
		})
	}
}

// With no flags, each role keeps its folder under the config folder, and the
// Servo finds the core there: the log of the core gets a servoConnected.
func TestDefaultDataFolder(t *testing.T) {
	home := shortDir(t)
	t.Setenv("HOME", home)
	// Go takes an empty XDG_CONFIG_HOME as none, so the config folder of
	// Linux is in HOME too.
	t.Setenv("XDG_CONFIG_HOME", "")
	cfg, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []struct{ command, folder string }{
		{"serve", "core"},
		{"servo", "servo"},
	} {
		_, out := startRole(t, nil, role.command)
		if line, err := bufio.NewReader(out).ReadString('\n'); err != nil {
			t.Fatalf("magos %s: first line %q (%v)", role.command, line, err)
		}
		if _, err := os.Stat(filepath.Join(cfg, "Magos", role.folder, "lock")); err != nil {
			t.Error(err)
		}
	}
	a := connect(t, "A", filepath.Join(cfg, "Magos", "core", "magos.sock"))
	find(a, func(protocol.LogEntry, protocol.ServoConnected) bool { return true })
}

// defaults fills only the paths that a flag left empty, each one alone.
func TestDefaults(t *testing.T) {
	t.Setenv("HOME", "/h")
	t.Setenv("XDG_CONFIG_HOME", "")
	cfg, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(cfg, "Magos", "core", "magos.sock")
	for _, tc := range []struct {
		name               string
		data, core         string
		servo              bool
		wantData, wantCore string
	}{
		{"serve with --data", "/d", "", false, "/d", ""},
		{"serve with no flag", "", "", false, filepath.Join(cfg, "Magos", "core"), ""},
		{"servo with --data only", "/d", "", true, "/d", sock},
		{"servo with --core only", "", "/c.sock", true, filepath.Join(cfg, "Magos", "servo"), "/c.sock"},
		{"servo with both", "/d", "/c.sock", true, "/d", "/c.sock"},
	} {
		folder := "core"
		var core *string
		if tc.servo {
			folder, core = "servo", &tc.core
		}
		data := tc.data
		if err := defaults(folder, &data, core); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		gotCore := ""
		if core != nil {
			gotCore = *core
		}
		if data != tc.wantData || gotCore != tc.wantCore {
			t.Errorf("%s: got %q and %q, want %q and %q", tc.name, data, gotCore, tc.wantData, tc.wantCore)
		}
	}
}

// With --log, as the LaunchAgents of Magos.app start it, a role writes its
// log to the file log in its data folder, with the mode 0600, and nothing to
// stderr.
func TestLogFlag(t *testing.T) {
	data := filepath.Join(shortDir(t), "data")
	cmd, r := startRole(t, nil, "serve", "--data", data, "--log")
	file := filepath.Join(data, "log")
	waitForLog(t, file, 1)
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("after SIGTERM: %v, want exit 0", err)
	}
	// The deadline of startRole may have passed while the test waited.
	if err := r.SetReadDeadline(time.Now().Add(waitLimit)); err != nil {
		t.Fatal(err)
	}
	if out, err := io.ReadAll(r); err != nil || len(out) > 0 {
		t.Errorf("stderr %q, %v; want nothing", out, err)
	}
	if b, _ := os.ReadFile(file); !strings.HasSuffix(string(b), "The core stopped.\n") {
		t.Errorf("the log %q, want it to end with the stop", b)
	}
	if st, err := os.Stat(file); err != nil {
		t.Error(err)
	} else if st.Mode().Perm() != 0o600 {
		t.Errorf("the log has the mode %v, want 0600", st.Mode().Perm())
	}
}

// With --log, a crash of the Go runtime goes to the log too: launchd gives
// the agents no stderr, so the trace would be lost. The next start, as
// KeepAlive makes it, keeps the trace.
func TestLogFlagKeepsACrash(t *testing.T) {
	data := filepath.Join(shortDir(t), "data")
	cmd, r := startRole(t, nil, "serve", "--data", data, "--log")
	// The runtime writes the trace to stderr first: a full pipe would stop
	// the role before the log gets the trace.
	go func() {
		_, _ = io.Copy(io.Discard, r) // A drain: its error has no use.
	}()
	file := filepath.Join(data, "log")
	waitForLog(t, file, 1)
	// SIGQUIT makes the runtime print its trace and exit, as a panic does.
	if err := cmd.Process.Signal(syscall.SIGQUIT); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait() // The exit status of a killed or crashed role has no use.
	cmd, _ = startRole(t, nil, "serve", "--data", data, "--log")
	waitForLog(t, file, 2)
	_ = cmd.Process.Kill() // The role may have exited already.
	_ = cmd.Wait()         // The exit status of a killed or crashed role has no use.
	if b, _ := os.ReadFile(file); !strings.Contains(string(b), "SIGQUIT: quit") {
		t.Errorf("the log %q, want the trace of the crash", b)
	}
}

// --log does not follow a symbolic link at the file log: a role writes only
// its own file.
func TestLogFlagRefusesALink(t *testing.T) {
	data := shortDir(t)
	other := filepath.Join(shortDir(t), "other")
	if err := os.WriteFile(other, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(data, "log")); err != nil {
		t.Fatal(err)
	}
	cmd, r := startRole(t, nil, "serve", "--data", data, "--log")
	// A role that runs keeps stderr open, so the read ends at its deadline;
	// the kill then ends the role, and a role that stopped keeps its exit.
	got, _ := io.ReadAll(r)
	_ = cmd.Process.Kill() // The role may have exited already.
	err := cmd.Wait()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Errorf("magos serve: %v, want exit 1", err)
	}
	if !strings.HasPrefix(string(got), "Magos cannot open the log in "+data+": ") {
		t.Errorf("stderr %q, want the error of the log", got)
	}
	if b, _ := os.ReadFile(other); len(b) > 0 {
		t.Errorf("the linked file holds %q, want nothing", b)
	}
}

// waitForLog waits up to waitLimit until the file holds the start line of the
// core n times.
func waitForLog(t *testing.T, file string, n int) {
	t.Helper()
	deadline := time.Now().Add(waitLimit)
	for b, _ := os.ReadFile(file); strings.Count(string(b), "The core runs.\n") < n; b, _ = os.ReadFile(file) {
		if time.Now().After(deadline) {
			t.Fatalf("the log holds %q %v after the start", b, waitLimit)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A call that runs no role exits at once. With no command, magos prints the
// usage. Any other wrong call says what is wrong, and then the next step.
func TestCallsWithoutARole(t *testing.T) {
	const wantUsage = "Usage: magos <command> [flags]\n\nCommands:\n" +
		"  serve  Run the core.\n  servo  Run the Servo.\n  help   Show this help.\n\n" +
		"Flags:\n  serve --data <folder> [--log]\n  servo --data <folder> --core <socket> [--log]\n\n" +
		"--log writes the log to the file log in the data folder, not to stderr.\n"
	const serveText = "\"magos serve\" takes only --data <folder> and --log.\nRun \"magos help\" for the flags.\n"
	const servoText = "\"magos servo\" takes only --data <folder>, --core <socket> and --log.\nRun \"magos help\" for the flags.\n"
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
// With -record-cases, a run that passes writes the entries of C to
// cases/two-processes.json.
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
	_ = core.stop(t, syscall.SIGKILL) // A killed process exits with an error.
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
	_ = core.stop(t, syscall.SIGKILL) // A killed process exits with an error.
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
	_ = sv.stop(t, syscall.SIGKILL) // A killed process exits with an error.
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
	// The start of S4 never went, so the Servos got four starts, each once.
	s.checkStarts(map[string]int{d1.String(): 1, d2.String(): 1, d5.String(): 1, d3.String(): 1})

	var folded protocol.Folder
	for _, e := range log {
		folded.Add(e)
	}
	for id, want := range map[uuid.UUID]protocol.Status{
		s1: protocol.StatusDone, s2: protocol.StatusDone, s3: protocol.StatusDone,
		s4: protocol.StatusLost, s5: protocol.StatusLost,
	} {
		if s, ok := folded.Session(id); !ok || s.Status != want {
			t.Errorf("session %v is not %s in the fold of core.db", id, want)
		}
	}

	// In S1, S2 and S3, one answered names each question, and one taken names
	// each command. S3 asks no question.
	checkNamedOnce(t, log, []uuid.UUID{s1, s2, s3})

	want := marshal(t, folded.Overview)
	for _, cl := range []*client{a, b, c} {
		if got := marshal(t, cl.fold.Overview); got != want {
			t.Errorf("the overview of client %s is\n%s\nwant the fold of core.db\n%s", cl.name, got, want)
		}
	}
	if len(c.entries) != len(log) {
		t.Errorf("client C read %d entries, and core.db holds %d", len(c.entries), len(log))
	}
	if *recordCases && !t.Failed() {
		writeCase(t, c.entries, c.fold.Overview)
	}
}

// checkNamedOnce checks that each question and each command of the sessions
// has exactly one answered or taken entry in log that names it.
func checkNamedOnce(t *testing.T, log []protocol.LogEntry, sessions []uuid.UUID) {
	t.Helper()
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
		if id, ok := once(e.Body); ok && slices.Contains(sessions, *e.Session) && named[id] != 1 {
			t.Errorf("entry %d: %d answered or taken entries name %v, want 1", e.Seq, named[id], id)
		}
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

// checkStarts checks that the roles printed no copy of a file and no data
// race, and that the Servos got the starts of want, each as often as it says.
// A role runs on after the race detector reports a race, and the test kills
// it later, so its exit code does not show the race.
func (s *scene) checkStarts(want map[string]int) {
	s.t.Helper()
	starts := map[string]int{}
	for _, p := range slices.Concat(s.cores, s.servos) {
		for line := range strings.Lines(string(p.out)) {
			if strings.HasPrefix(logText(line), "copy:") || strings.Contains(line, "WARNING: DATA RACE") {
				s.t.Errorf("%s printed %q", p.name, line)
			}
			if id, ok := strings.CutPrefix(logText(line), "got start "); ok {
				starts[strings.TrimSuffix(id, "\n")]++
			}
		}
	}
	if !maps.Equal(starts, want) {
		s.t.Errorf("the Servos got the starts %v, want those of S1, S2, S5 and S3, each once: %v", starts, want)
	}
}

// startCore starts the core with MAGOS_TEST_STOP=stop. With "", the core runs
// until a signal. Its name gives its number from 1, and its stop point.
func (s *scene) startCore(stop string) *proc {
	s.since = time.Now().UnixMilli()
	name := fmt.Sprintf("core %d", len(s.cores)+1)
	if stop != "" {
		name += " (stop: " + stop + ")"
	}
	p := start(s.t, name, []string{"MAGOS_TEST_STOP=" + stop}, "serve", "--data", s.coreDir)
	s.cores = append(s.cores, p)
	return p
}

// startServo starts the Servo with the harness script. Its name gives its
// number from 1.
func (s *scene) startServo() *proc {
	s.since = time.Now().UnixMilli()
	name := fmt.Sprintf("Servo %d", len(s.servos)+1)
	p := start(s.t, name, []string{"MAGOS_SCRIPT_HARNESS=1"}, "servo", "--data", s.servoDir, "--core", s.sock)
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
	if err := r.SetReadDeadline(time.Time{}); err != nil { // // The role runs past the deadline of startRole.
		t.Fatal(err)
	}
	p := &proc{name: name, cmd: cmd, exited: make(chan struct{})}
	go func() {
		p.out, _ = io.ReadAll(r)
		p.err = cmd.Wait()
		close(p.exited)
	}()
	return p
}

// wait waits at most waitLimit for p to exit, and gives the error of its Wait.
func (p *proc) wait(t *testing.T) error {
	t.Helper()
	select {
	case <-p.exited:
	case <-time.After(waitLimit):
		t.Fatalf("%s still runs after %v", p.name, waitLimit)
	}
	return p.err
}

// logText gives the text of a line of the log, after the time and the level
// that lgr writes before it, and "" for a line that is not of the log.
func logText(line string) string {
	_, text, _ := strings.Cut(line, "]  ")
	return text
}

// stoppedAt checks that p exits with 3 after the line "stop: <point>".
func (p *proc) stoppedAt(t *testing.T, point string) {
	t.Helper()
	err := p.wait(t)
	var exit *exec.ExitError
	stopped := func(line string) bool { return logText(line) == "stop: "+point }
	if !errors.As(err, &exit) || exit.ExitCode() != 3 || !slices.ContainsFunc(strings.Split(string(p.out), "\n"), stopped) {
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
	if err := os.WriteFile(filepath.Join("..", "..", "packages", "protocol", "cases", "two-processes.json"), []byte(text), 0o600); err != nil {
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
