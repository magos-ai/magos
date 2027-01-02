package main

import (
	"bufio"
	"crypto/sha256"
	"database/sql"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
			line, err := out.ReadString('\n')
			require.NoError(t, err, "first line %q", line)
			require.Equal(t, tc.role+" runs.\n", line, "first line")
			line, err = out.ReadString('\n')
			require.NoError(t, err, "second line %q", line)
			require.Equal(t, "Stop it with Ctrl-C.\n", line, "second line")
			if tc.command == "servo" {
				// The signal comes after this line, so the first dial is over.
				line, err = out.ReadString('\n')
				require.NoError(t, err, "third line %q", line)
				require.Regexp(t, `^\d{4}/\d\d/\d\d \d\d:\d\d:\d\d\.\d{3} \[WARN\] +cannot reach the core: dial unix `+
					regexp.QuoteMeta(filepath.Join(dir, "none.sock"))+`: connect: no such file or directory\n$`, line, "third line")
			}
			// A window with no stop: a role that stopped by itself would pass
			// the rest of the test, so only a wait shows that it runs.
			select {
			case stopErr := <-done:
				require.Failf(t, "stopped early", "magos %s stopped before the signal: %v", tc.command, stopErr)
			case <-time.After(100 * time.Millisecond):
			}
			require.NoError(t, cmd.Process.Signal(tc.sig))
			select {
			case exitErr := <-done:
				require.NoError(t, exitErr, "exit after %v", tc.sig)
			case <-time.After(waitLimit):
				require.Failf(t, "still runs", "magos %s still runs %v after %v", tc.command, waitLimit, tc.sig)
			}
			// The deadline of the first line must not cut this read. A new
			// one still ends it when another process holds the pipe open.
			require.NoError(t, r.SetReadDeadline(time.Now().Add(waitLimit)))
			rest, err := io.ReadAll(out)
			require.NoError(t, err, "read the rest of the output")
			assert.Equal(t, tc.role+" stopped.\n", string(rest), "output at the end")
		})
	}
}

// shortDir makes a folder with a short path, as a socket in it needs. It is
// in the home folder, as a role refuses a data folder in /tmp, where
// t.TempDir() is on Linux. It gives the path with no symbolic link, as a role
// names its data folder.
func shortDir(t *testing.T) string {
	t.Helper()
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	dir, err := os.MkdirTemp(home, ".mg")
	require.NoError(t, err)
	// A role that the test stops can still hold a file here for a moment, and
	// a folder left behind fails no test.
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	dir, err = filepath.EvalSymlinks(dir)
	require.NoError(t, err)
	return dir
}

// startRole starts this binary as `magos args...` with env added.
func startRole(t *testing.T, env []string, args ...string) (*exec.Cmd, *os.File) {
	t.Helper()
	r, w, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { r.Close() })
	cmd := exec.Command(os.Args[0], args...)
	// A test that runs inside a Magos session starts its roles as outside one.
	base := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "MAGOS_SESSION=") })
	cmd.Env = append(append(base, "MAGOS_RUN_MAIN=1"), env...)
	cmd.Stderr = w
	require.NoError(t, cmd.Start())
	w.Close()
	t.Cleanup(func() {
		_ = cmd.Process.Kill() // The role may have exited already.
	})
	require.NoError(t, r.SetReadDeadline(time.Now().Add(waitLimit)))
	return cmd, r
}

// An error of the core stops magos with exit 1, and its last line says why.
func TestCoreErrorStopsMagos(t *testing.T) {
	dir := shortDir(t)
	data := filepath.Join(dir, strings.Repeat("d", 104-len("/magos.sock")-len(dir)-1))
	require.Len(t, filepath.Join(data, "magos.sock"), 104, "the socket path of the test")
	cmd, r := startRole(t, nil, "serve", "--data", data)
	out, err := io.ReadAll(r)
	require.NoError(t, err, "output %q", out)
	assertExitCode(t, cmd.Wait(), 1, "magos serve")
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	last := lines[len(lines)-1]
	assert.True(t, strings.HasPrefix(last, "The core stopped: the socket path"),
		"last line %q, want \"The core stopped: the socket path…\"", last)
}

// Inside a Magos session, a role takes no default folder, so a session in the
// checkout of Magos never reaches the live core.
func TestSessionTakesNoDefaultFolder(t *testing.T) {
	env := []string{"MAGOS_SESSION=s1"}
	d := filepath.Join(shortDir(t), "data")
	for _, tc := range []struct {
		args []string
		give string
	}{
		{[]string{"serve"}, "Give --data <folder>."},
		{[]string{"servo"}, "Give --data <folder> and --core <socket>."},
		{[]string{"servo", "--data", d}, "Give --data <folder> and --core <socket>."},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			cmd, r := startRole(t, env, tc.args...)
			out, err := io.ReadAll(r)
			require.NoError(t, err, "output %q", out)
			assertExitCode(t, cmd.Wait(), 2, strings.Join(tc.args, " "))
			assert.Equal(t, "\"magos "+tc.args[0]+"\" runs inside a Magos session, so it takes no default folder.\n"+tc.give+"\n", string(out))
		})
	}
	_, r := startRole(t, env, "serve", "--data", d)
	line, err := bufio.NewReader(r).ReadString('\n')
	require.NoError(t, err, "first line %q", line)
	assert.Equal(t, "The core runs.\n", line)
}

// assertExitCode checks that err is the exit of a process with the code want.
func assertExitCode(t *testing.T, err error, want int, what string) {
	t.Helper()
	var exit *exec.ExitError
	if assert.ErrorAs(t, err, &exit, what) {
		assert.Equal(t, want, exit.ExitCode(), "exit code of %s", what)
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
			line, err := bufio.NewReader(out).ReadString('\n')
			require.NoError(t, err, "first role: %q", line)
			second, out2 := startRole(t, nil, args...)
			got, err := io.ReadAll(out2)
			require.NoError(t, err, "the output of the second role")
			assertExitCode(t, second.Wait(), 1, "second role")
			want := "Another " + tc.name + " runs on " + dir + ".\nStop it, or give another --data.\n"
			assert.Equal(t, want, string(got), "second role printed")
			// The first role still runs: a SIGTERM stops it with exit 0.
			require.NoError(t, first.Process.Signal(syscall.SIGTERM), "SIGTERM to the first role, which should run")
			done := make(chan error, 1)
			go func() { done <- first.Wait() }()
			select {
			case err := <-done:
				require.NoError(t, err, "the first role after SIGTERM")
			case <-time.After(waitLimit):
				assert.Failf(t, "still runs", "the first role still runs %v after SIGTERM", waitLimit)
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
	require.NoError(t, err)
	for _, role := range []struct{ command, folder string }{
		{"serve", "core"},
		{"servo", "servo"},
	} {
		_, out := startRole(t, nil, role.command)
		line, err := bufio.NewReader(out).ReadString('\n')
		require.NoError(t, err, "magos %s: first line %q", role.command, line)
		assert.FileExists(t, filepath.Join(cfg, "Magos", role.folder, "lock"))
	}
	a := connect(t, "A", filepath.Join(cfg, "Magos", "core", "magos.sock"))
	find(a, func(protocol.LogEntry, protocol.ServoConnected) bool { return true })
}

// withDefaults fills only the paths that a flag left empty, each one alone.
func TestDefaults(t *testing.T) {
	t.Setenv("HOME", "/h")
	t.Setenv("XDG_CONFIG_HOME", "")
	cfg, err := os.UserConfigDir()
	require.NoError(t, err)
	sock := filepath.Join(cfg, "Magos", "core", "magos.sock")
	for _, tc := range []struct {
		name               string
		data, core         string
		servo              bool
		wantData, wantCore string
	}{
		{"serve with --data keeps it", "/d", "", false, "/d", ""},
		{"serve with no flag takes the core folder", "", "", false, filepath.Join(cfg, "Magos", "core"), ""},
		{"servo with --data only takes the core socket", "/d", "", true, "/d", sock},
		{"servo with --core only takes the servo folder", "", "/c.sock", true, filepath.Join(cfg, "Magos", "servo"), "/c.sock"},
		{"servo with both keeps them", "/d", "/c.sock", true, "/d", "/c.sock"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			folder := "core"
			if tc.servo {
				folder = "servo"
			}
			opts := servoOpts{Data: tc.data, Core: tc.core}
			require.NoError(t, opts.withDefaults(folder, tc.servo))
			assert.Equal(t, tc.wantData, opts.Data, "the data folder")
			assert.Equal(t, tc.wantCore, opts.Core, "the core socket")
		})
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
	// A first message that is not a hello makes a line of the log of the
	// core, and with --log it goes to the file too.
	var nc net.Conn
	require.Eventually(t, func() bool {
		var err error
		nc, err = net.Dial("unix", filepath.Join(data, "magos.sock"))
		return err == nil
	}, waitLimit, 10*time.Millisecond, "the core does not listen")
	defer nc.Close()
	_, err := nc.Write([]byte(`{"t":"later"}` + "\n"))
	require.NoError(t, err)
	line := `closed: a connection: its first message is "later", not a hello`
	require.Eventually(t, func() bool {
		b, _ := os.ReadFile(file) // The file may not be there yet.
		return strings.Contains(string(b), line)
	}, waitLimit, 10*time.Millisecond, "no line of the core in the log")
	require.NoError(t, cmd.Process.Signal(syscall.SIGTERM))
	require.NoError(t, cmd.Wait(), "exit after SIGTERM")
	// The deadline of startRole may have passed while the test waited.
	require.NoError(t, r.SetReadDeadline(time.Now().Add(waitLimit)))
	out, err := io.ReadAll(r)
	require.NoError(t, err, "read stderr")
	assert.Empty(t, out, "stderr")
	b, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(string(b), "The core stopped.\n"), "the log %q, want it to end with the stop", b)
	st, err := os.Stat(file)
	if assert.NoError(t, err) {
		assert.Equal(t, os.FileMode(0o600), st.Mode().Perm(), "the mode of the log")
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
	require.NoError(t, cmd.Process.Signal(syscall.SIGQUIT))
	_ = cmd.Wait() // The exit status of a killed or crashed role has no use.
	cmd, _ = startRole(t, nil, "serve", "--data", data, "--log")
	waitForLog(t, file, 2)
	_ = cmd.Process.Kill() // The role may have exited already.
	_ = cmd.Wait()         // The exit status of a killed or crashed role has no use.
	b, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Contains(t, string(b), "SIGQUIT: quit", "the log, which should hold the trace of the crash")
}

// --log does not follow a symbolic link at the file log: a role writes only
// its own file.
func TestLogFlagRefusesALink(t *testing.T) {
	data := shortDir(t)
	other := filepath.Join(shortDir(t), "other")
	require.NoError(t, os.WriteFile(other, nil, 0o600))
	require.NoError(t, os.Symlink(other, filepath.Join(data, "log")))
	cmd, r := startRole(t, nil, "serve", "--data", data, "--log")
	// A role that runs keeps stderr open, so the read ends at its deadline;
	// the kill then ends the role, and a role that stopped keeps its exit.
	got, _ := io.ReadAll(r) // Its error is the deadline of a role that runs.
	_ = cmd.Process.Kill()  // The role may have exited already.
	assertExitCode(t, cmd.Wait(), 1, "magos serve")
	assert.True(t, strings.HasPrefix(string(got), "Magos cannot open the log in "+data+": "), "stderr %q, want the error of the log", got)
	b, err := os.ReadFile(other)
	require.NoError(t, err)
	assert.Empty(t, b, "the linked file")
}

// A role uses its data folder by the path with no symbolic link, so a link
// that the check did not read cannot point to another folder later.
func TestDataFolderThroughALinkIsTheRealOne(t *testing.T) {
	data := shortDir(t)
	link := filepath.Join(shortDir(t), "link")
	require.NoError(t, os.Symlink(data, link))
	_, out := startRole(t, nil, "serve", "--data", link)
	line, err := bufio.NewReader(out).ReadString('\n')
	require.NoError(t, err, "first role: %q", line)
	second, out2 := startRole(t, nil, "serve", "--data", link)
	got, err := io.ReadAll(out2)
	require.NoError(t, err, "the output of the second role")
	assertExitCode(t, second.Wait(), 1, "second role")
	assert.Equal(t, "Another core runs on "+data+".\nStop it, or give another --data.\n", string(got), "second role printed")
}

// A role takes no data folder that another user can open, or replace from a
// folder above it, as /tmp/magos that another user made first: that user
// could read core.db, or put a socket of their own in place of the core's.
// In a folder as /tmp, they could add a .mcp.json that each session reads.
// The role stops before it makes a file there.
func TestOpenDataFolderIsRefused(t *testing.T) {
	for _, tc := range []struct {
		name, command string
		parent, data  os.FileMode
		want          string
	}{
		{"the core in a folder that others can open", "serve", 0o700, 0o755, "Other users can open the folder "},
		{"the Servo in a folder that others can write", "servo", 0o777, 0o700, "Other users can write the folder "},
		{"the Servo in a folder with the sticky bit, as /tmp", "servo", os.ModeSticky | 0o777, 0o700, "Other users can write the folder "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parent := filepath.Join(shortDir(t), "parent")
			data := filepath.Join(parent, "data")
			require.NoError(t, os.MkdirAll(data, 0o700))
			require.NoError(t, os.Chmod(data, tc.data))
			require.NoError(t, os.Chmod(parent, tc.parent))
			args := []string{tc.command, "--data", data}
			if tc.command == "servo" {
				args = append(args, "--core", filepath.Join(parent, "none.sock"))
			}
			cmd, r := startRole(t, nil, args...)
			out, err := io.ReadAll(r)
			require.NoError(t, err, "output %q", out)
			assertExitCode(t, cmd.Wait(), 1, "magos "+tc.command)
			assert.True(t, strings.HasPrefix(string(out), tc.want), "stderr %q, want %q first", out, tc.want)
			holdsOnly(t, data)
		})
	}
}

// waitForLog waits up to waitLimit until the file holds the start line of the
// core n times.
func waitForLog(t *testing.T, file string, n int) {
	t.Helper()
	require.Eventually(t, func() bool {
		b, _ := os.ReadFile(file) // The file may not be there yet.
		return strings.Count(string(b), "The core runs.\n") >= n
	}, waitLimit, 10*time.Millisecond, "the log holds no start %d", n)
}

// A hook of the tests with a value that it does not take stops the role
// before it runs.
func TestScriptHarnessTakesOnlyOne(t *testing.T) {
	t.Setenv("MAGOS_SCRIPT_HARNESS", "true")
	var stdout, stderr strings.Builder
	got := run([]string{"servo", "--data", t.TempDir(), "--core", "/c.sock"}, &stdout, &stderr)
	assert.Equal(t, 2, got, "exit code")
	assert.Equal(t, "MAGOS_SCRIPT_HARNESS is \"true\".\nSet it to 1, or unset it.\n", stderr.String())
	assert.Empty(t, (&servoOpts{Data: t.TempDir()}).validate("serve", false), "the core reads no MAGOS_SCRIPT_HARNESS")
}

// A call that runs no role exits at once. With no command, magos prints the
// usage. Any other wrong call says what is wrong, and then the next step.
func TestCallsWithoutARole(t *testing.T) {
	const wantUsage = "Usage: magos <command> [flags]\n\nCommands:\n" +
		"  serve  Run the core.\n  servo  Run the Servo.\n  mcp    Serve the tools of an agent on stdio.\n  help   Show this help.\n\n" +
		"Flags:\n  serve --data <folder> [--log]\n  servo --data <folder> --core <socket> [--log]\n" +
		"  mcp --core <socket> --session <id>\n\n" +
		"--log writes the log to the file log in the data folder, not to stderr.\n"
	const serveText = "\"magos serve\" takes only --data <folder> and --log.\nRun \"magos help\" for the flags.\n"
	const servoText = "\"magos servo\" takes only --data <folder>, --core <socket> and --log.\nRun \"magos help\" for the flags.\n"
	const mcpText = "\"magos mcp\" needs --core <socket> and --session <id>, and takes no more.\nRun \"magos help\" for the flags.\n"
	const noID = "--session is \"nope\", which is no id of a session.\nGive the id that Magos gave the session.\n"
	const id = "01890a5d-ac96-774b-bcce-b302099a8057"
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
		{[]string{"mcp"}, 2, "", mcpText},
		{[]string{"mcp", "--core", "x"}, 2, "", mcpText},
		{[]string{"mcp", "--session", id}, 2, "", mcpText},
		{[]string{"mcp", "--core", "x", "--session", "nope"}, 2, "", noID},
		{[]string{"mcp", "--core", "x", "--session", id, "extra"}, 2, "", mcpText},
		{[]string{"help"}, 0, wantUsage, ""},
		{[]string{"-h"}, 0, wantUsage, ""},
		{[]string{"--help"}, 0, wantUsage, ""},
	} {
		t.Run(fmt.Sprintf("magos %q", tc.args), func(t *testing.T) {
			var stdout, stderr strings.Builder
			got := run(tc.args, &stdout, &stderr)
			assert.Equal(t, tc.want, got, "exit code")
			assert.Equal(t, tc.stdout, stdout.String(), "stdout")
			assert.Equal(t, tc.stderr, stderr.String(), "stderr")
		})
	}
}

// TestTwoProcesses runs the core and the Servo as two processes, with the
// clients A, B and C in the test. The core stops five times at a point of
// MAGOS_TEST_STOP and three times by SIGKILL, and the Servo twice by
// SIGKILL. Then the log holds each event of the Servo once, no start goes
// twice, each question has one answer, and the clients and core.db give one
// overview.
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
	r := a.outcome(d, protocol.OutcomeAlreadyDone)
	require.NotNil(t, r.Session, "the result of D is %s", marshal(t, r))
	require.Equal(t, s4, *r.Session, "the session of the result of D")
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
	data := a.fetched(f1)
	require.Len(t, data, 20971520, "the bytes of the parts")
	require.Equal(t, file.SHA256, fmt.Sprintf("%x", sha256.Sum256(data)), "the SHA-256 of the parts")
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

	// 10. The Servo stops while S5 waits at its turn. Its new process resumes
	// S5, which waits again, and a send ends it.
	d5 := a.dispatch(s.since, servo.Step{Step: "text", Text: "Over to you."}, servo.Step{Step: "turn"})
	s5 := a.session(d5)
	turn, _ := find(a, func(e protocol.LogEntry, _ protocol.TurnEnded) bool { return *e.Session == s5 })
	_ = sv.stop(t, syscall.SIGKILL) // A killed process exits with an error.
	lost, _ := find(a, func(e protocol.LogEntry, _ protocol.ServoLost) bool { return e.Seq > turn.Seq })
	f2 := uuid.NewV7()
	a.send(f2, protocol.Fetch{ID: f2, File: &file.ID})
	a.outcome(f2, protocol.OutcomeUnavailable)
	sv = s.startServo()
	find(a, func(e protocol.LogEntry, _ protocol.ServoConnected) bool { return e.Seq > lost.Seq })
	m5 := uuid.NewV7()
	a.send(m5, protocol.Send{ID: m5, Session: s5, Text: "go on"})
	a.outcome(m5, protocol.OutcomeDone)
	a.status(s5, protocol.StatusDone)

	// 11. The core stops after it stores the taken of the start of S6, before
	// its ack. S6 asks, and the Servo gets SIGKILL while the question is open.
	// Both start again: the answer ends S6.
	_ = core.stop(t, syscall.SIGKILL) // A killed process exits with an error.
	core = s.startCore("afterStore")
	d6 := a.dispatch(s.since,
		servo.Step{Step: "question", Header: "Branch", Text: "Which branch?"},
		servo.Step{Step: "end", Outcome: protocol.EndingDone})
	core.stoppedAt(t, "afterStore")
	waitForAsked(t, s.servoDir, d6)
	_ = sv.stop(t, syscall.SIGKILL) // A killed process exits with an error.
	core = s.startCore("")
	sv = s.startServo()
	s6 := a.session(d6)
	q6 := a.question(s6)
	x6 := uuid.NewV7()
	a.send(x6, protocol.Answer{ID: x6, Question: q6.ID, Text: new("main")})
	a.outcome(x6, protocol.OutcomeDone)
	a.status(s6, protocol.StatusDone)

	// 12. B connects again with its cursor while S3 runs.
	d3 := a.dispatch(s.since,
		servo.Step{Step: "text", Text: "I fix the typo."},
		servo.Step{Step: "tool", Name: "Edit", Arg: "README.md", Output: "Saved."},
		servo.Step{Step: "end", Outcome: protocol.EndingDone})
	b.drop()
	s3 := a.session(d3)
	a.status(s3, protocol.StatusDone)
	b.status(s3, protocol.StatusDone)

	// 13. C has no cursor, so it reads the whole log.
	c := connect(t, "C", s.sock)
	c.status(s3, protocol.StatusDone)

	// 14. A client that goes adds no entry. A core that stops adds none, and
	// so neither does the Servo after it.
	a.close()
	b.close()
	c.close()
	for _, p := range []*proc{core, sv} {
		require.NoError(t, p.stop(t, syscall.SIGTERM), "%s after SIGTERM", p.name)
	}

	// I-3: each role keeps its own folder, and the socket is the one file
	// that both open.
	holdsOnly(t, s.coreDir, "core.db", "core.db-wal", "core.db-shm", "magos.sock", "lock")
	holdsOnly(t, s.servoDir, "id", "lock", "files", "logs", "repos", "sessions", "extensions", "servo.db", "servo.db-wal", "servo.db-shm")

	log, numbers := readLog(t, s.coreDir)
	slices.Sort(numbers)
	for i, n := range numbers {
		require.Equal(t, int64(i+1), n, "the numbers of the Servo in core.db are %v, want 1 to %d, each once", numbers, len(numbers))
	}
	// The start of S4 never went, so the Servos got five starts, each once.
	s.checkStarts(map[string]int{d1.String(): 1, d2.String(): 1, d5.String(): 1, d6.String(): 1, d3.String(): 1})

	var folded protocol.Folder
	for _, e := range log {
		folded.Add(e)
	}
	for id, want := range map[uuid.UUID]protocol.Status{
		s1: protocol.StatusDone, s2: protocol.StatusDone, s3: protocol.StatusDone,
		s4: protocol.StatusLost, s5: protocol.StatusDone, s6: protocol.StatusDone,
	} {
		s, ok := folded.Session(id)
		if assert.True(t, ok, "session %v is in the fold of core.db", id) {
			assert.Equal(t, want, s.Status, "the status of session %v in the fold of core.db", id)
		}
	}

	// In S1, S2, S3, S5 and S6, one answered names each question, and one
	// taken names each command. S3 and S5 ask no question.
	checkNamedOnce(t, log, []uuid.UUID{s1, s2, s3, s5, s6})

	want := marshal(t, folded.Copy())
	for _, cl := range []*client{a, b, c} {
		assert.Equal(t, want, marshal(t, cl.fold.Copy()), "the overview of client %s, want the fold of core.db", cl.name)
	}
	assert.Len(t, c.entries, len(log), "the entries that client C read, and core.db holds %d", len(log))
	if *recordCases && !t.Failed() {
		writeCase(t, c.entries, c.fold.Copy())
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
		if id, ok := once(e.Body); ok && slices.Contains(sessions, *e.Session) {
			assert.Equal(t, 1, named[id], "entry %d: the answered or taken entries that name %v", e.Seq, id)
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
			assert.False(s.t, strings.HasPrefix(logText(line), "copy:"), "%s printed %q", p.name, line)
			assert.NotContains(s.t, line, "WARNING: DATA RACE", "%s printed", p.name)
			if id, ok := strings.CutPrefix(logText(line), "got start "); ok {
				starts[strings.TrimSuffix(id, "\n")]++
			}
		}
	}
	assert.Equal(s.t, want, starts, "the starts that the Servos got, want those of S1, S2, S5, S6 and S3, each once")
}

// startCore starts the core with MAGOS_TEST_STOP=stop. With "", the core runs
// until a signal. Its name gives its number from 1, and its stop point.
func (s *scene) startCore(stop string) *proc {
	s.t.Helper()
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
	s.t.Helper()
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
	require.NoError(t, r.SetReadDeadline(time.Time{})) // The role runs past the deadline of startRole.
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
		require.Failf(t, "still runs", "%s still runs after %v", p.name, waitLimit)
	}
	return p.err
}

// logText gives the text of a line of the log, after the time and the level
// that lgr writes before it, and "" for a line that is not of the log.
func logText(line string) string {
	_, text, _ := strings.Cut(line, "] ")
	return strings.TrimLeft(text, " ")
}

// stoppedAt checks that p exits with 3 after the line "stop: <point>".
func (p *proc) stoppedAt(t *testing.T, point string) {
	t.Helper()
	err := p.wait(t)
	var exit *exec.ExitError
	stopped := func(line string) bool { return logText(line) == "stop: "+point }
	require.ErrorAs(t, err, &exit, "%s printed %q, want exit 3 after the line stop: %s", p.name, p.out, point)
	require.Equal(t, 3, exit.ExitCode(), "exit code of %s, which printed %q", p.name, p.out)
	require.True(t, slices.ContainsFunc(strings.Split(string(p.out), "\n"), stopped),
		"%s printed %q, want the line stop: %s", p.name, p.out, point)
}

// stop sends sig to p, and gives the error of its Wait.
func (p *proc) stop(t *testing.T, sig syscall.Signal) error {
	t.Helper()
	require.NoError(t, p.cmd.Process.Signal(sig))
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
func readLog(t *testing.T, dir string) ([]protocol.LogEntry, []int64) {
	t.Helper()
	var (
		log     []protocol.LogEntry
		numbers []int64
	)
	db, err := sql.Open("sqlite", filepath.Join(dir, "core.db"))
	require.NoError(t, err)
	defer db.Close()
	rows, err := db.Query(`SELECT json_object('seq', seq, 'at', at, 'servo', servo,
		'session', session, 'body', json(body)), servo_seq FROM log ORDER BY seq`)
	require.NoError(t, err)
	defer rows.Close()
	for rows.Next() {
		var row string
		var number sql.NullInt64
		var e protocol.LogEntry
		require.NoError(t, rows.Scan(&row, &number))
		require.NoError(t, protocol.Unmarshal([]byte(row), &e))
		log = append(log, e)
		if number.Valid {
			numbers = append(numbers, number.Int64)
		}
	}
	require.NoError(t, rows.Err())
	return log, numbers
}

// waitForAsked waits until servo.db in the folder dir holds the run of the
// start id with a question. The Servo writes the run, so this read does not
// share its code.
func waitForAsked(t *testing.T, dir string, id uuid.UUID) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(dir, "servo.db"))
	require.NoError(t, err)
	defer db.Close()
	require.Eventually(t, func() bool {
		var n int
		err := db.QueryRow(`SELECT count(*) FROM runs JOIN facts USING (session) WHERE json_extract(run, '$.start.id') = ?
			AND json_extract(fact, '$.kind') = 'question'`, id.String()).Scan(&n)
		return err == nil && n > 0
	}, waitLimit, 10*time.Millisecond, "the run of %v with a question in servo.db", id)
}

// holdsOnly checks that the folder dir holds no name that is not in names.
func holdsOnly(t *testing.T, dir string, names ...string) {
	t.Helper()
	files, err := os.ReadDir(dir)
	require.NoError(t, err)
	for _, f := range files {
		assert.Contains(t, names, f.Name(), "the folder %s holds %s, want only %s", filepath.Base(dir), f.Name(), strings.Join(names, ", "))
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
	require.NoError(t, os.WriteFile(filepath.Join("..", "..", "packages", "protocol", "cases", "two-processes.json"), []byte(text), 0o600))
}

// marshal gives the JSON of v.
func marshal(t *testing.T, v any) string {
	t.Helper()
	b, err := protocol.Marshal(v)
	require.NoError(t, err)
	return string(b)
}
