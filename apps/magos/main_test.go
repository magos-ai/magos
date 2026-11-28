package main

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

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
