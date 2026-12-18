package servo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// runCommand runs argv in dir, in a session and a process group of its own,
// and gives its stdout and stderr. The end of ctx sends SIGTERM to the group,
// and the end of the wait for the command SIGKILL. With env nil the command
// gets the environment of the Servo.
func runCommand(ctx context.Context, dir string, argv, env []string) ([]byte, []byte, error) {
	exe, err := exec.LookPath(argv[0])
	if err != nil {
		return nil, nil, fmt.Errorf("find %s: %w", argv[0], err)
	}
	cmd := exec.CommandContext(ctx, exe, argv[1:]...)
	cmd.Dir, cmd.Env = dir, env
	// The command leads a session of its own, with no terminal, and its
	// children are in its group: the end of ctx sends SIGTERM to them all.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return signalGroup(cmd.Process.Pid, syscall.SIGTERM) }
	// A child can hold stdout open after the command ends: the wait for it
	// ends after WaitDelay.
	cmd.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	// No grace before this SIGKILL: Run has waited for the command, so a
	// later signal could reach a new group with the same id.
	if cmd.Process != nil {
		if kerr := signalGroup(cmd.Process.Pid, syscall.SIGKILL); kerr != nil {
			log.Printf("[WARN] end the children of %s: %v", argv[0], kerr)
		}
	}
	// ErrWaitDelay comes only after an exit with 0: the output is whole.
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return stdout.Bytes(), stderr.Bytes(), fmt.Errorf("run %s: %w", argv[0], err)
	}
	return stdout.Bytes(), stderr.Bytes(), nil
}

// firstLine gives the first line of b that is not empty, trimmed.
func firstLine(b []byte) string {
	for line := range strings.Lines(string(b)) {
		if t := strings.TrimSpace(line); t != "" {
			return t
		}
	}
	return ""
}

// lastLine gives the last line of b that is not empty, trimmed.
func lastLine(b []byte) string {
	last := ""
	for line := range strings.Lines(string(b)) {
		if t := strings.TrimSpace(line); t != "" {
			last = t
		}
	}
	return last
}
