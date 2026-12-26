package servo

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

// strayMain runs a stray in mode, and gives its exit code: a process in a
// session of its own, as a dev server that the Bash tool of Claude Code
// starts. It prints a line once it handles SIGTERM. It is this test binary,
// as macOS hides the environment of /bin/sh.
//   - tidy writes the file stray-termed at SIGTERM, and ends.
//   - stubborn ignores SIGTERM.
func strayMain(mode string) int {
	terms := make(chan os.Signal, 1)
	if mode == "stubborn" {
		signal.Ignore(syscall.SIGTERM)
	} else {
		signal.Notify(terms, syscall.SIGTERM)
	}
	fmt.Println()
	select {
	case <-terms:
		if err := os.WriteFile("stray-termed", []byte("\n"), 0o600); err != nil {
			return 1
		}
	case <-time.After(time.Hour):
	}
	return 0
}

// strayCommand gives the command of a stray in mode, with args that it does
// not read.
func strayCommand(mode string, args ...string) (*exec.Cmd, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("find the test binary: %w", err)
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), "MAGOS_FAKE_STRAY="+mode)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd, nil
}

// startStray starts cmd, and returns once the stray handles SIGTERM.
func startStray(cmd *exec.Cmd) error {
	out, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("start a stray: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start a stray: %w", err)
	}
	if _, err := bufio.NewReader(out).ReadString('\n'); err != nil {
		return fmt.Errorf("read the first line of a stray: %w", err)
	}
	return nil
}

// startStrays starts a stray in each mode, and gives their pids. It stops at
// the first one that does not start.
func startStrays(modes ...string) []int {
	var pids []int
	for _, mode := range modes {
		cmd, err := strayCommand(mode)
		if err != nil || startStray(cmd) != nil {
			return pids
		}
		pids = append(pids, cmd.Process.Pid)
	}
	return pids
}
