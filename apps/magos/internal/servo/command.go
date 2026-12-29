package servo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// command is a command that the Servo runs to its end: its folder, its argv and
// its environment, nil for the one of the Servo.
type command struct {
	dir  string
	argv []string
	env  []string
}

// make gives the process of the command, in a session and a process group of
// its own. The end of ctx sends SIGTERM to the group.
func (c command) make(ctx context.Context) (*exec.Cmd, error) {
	exe, err := exec.LookPath(c.argv[0])
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", c.argv[0], err)
	}
	cmd := exec.CommandContext(ctx, exe, c.argv[1:]...)
	cmd.Dir, cmd.Env = c.dir, c.env
	// The command leads a session of its own, with no terminal, and its
	// children are in its group: the end of ctx sends SIGTERM to them all.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return signalGroup(cmd.Process.Pid, syscall.SIGTERM) }
	// A child can hold stdout open after the command ends: the wait for it
	// ends after WaitDelay.
	cmd.WaitDelay = time.Second
	return cmd, nil
}

// endChildren sends SIGKILL to the group of a command that ended. No grace
// before it: the caller has waited for the command, so a later signal could
// reach a new group with the same id.
func endChildren(cmd *exec.Cmd, name string) {
	if cmd.Process == nil {
		return
	}
	if err := signalGroup(cmd.Process.Pid, syscall.SIGKILL); err != nil {
		log.Printf("[WARN] end the children of %s: %v", name, err)
	}
}

// runCommand runs argv in dir, in a session and a process group of its own,
// and gives its stdout and stderr. The end of ctx sends SIGTERM to the group,
// and the end of the wait for the command SIGKILL. With env nil the command
// gets the environment of the Servo.
func runCommand(ctx context.Context, dir string, argv, env []string) ([]byte, []byte, error) {
	cmd, err := command{dir, argv, env}.make(ctx)
	if err != nil {
		return nil, nil, err
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	endChildren(cmd, argv[0])
	// ErrWaitDelay comes only after an exit with 0: the output is whole.
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return stdout.Bytes(), stderr.Bytes(), fmt.Errorf("run %s: %w", argv[0], err)
	}
	return stdout.Bytes(), stderr.Bytes(), nil
}

// converse runs the command c, writes the line first to its stdin, and gives
// each line of its stdout to answer, which can write more lines. The command
// ends once answer reports that it is done. A command that ends before gives an
// error.
func converse(ctx context.Context, c command, first string, answer func(w io.Writer, line []byte) bool) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd, err := c.make(ctx)
	if err != nil {
		return err
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("run %s: %w", c.argv[0], err)
	}
	done := false
	cmd.Stdout = &stdoutLines{each: func(line []byte) {
		if done {
			return
		}
		if done = answer(stdin, line); done {
			cancel()
		}
	}}
	if err = cmd.Start(); err != nil {
		return fmt.Errorf("run %s: %w", c.argv[0], err)
	}
	// A command that ended reads nothing, and its Wait says so.
	_, _ = io.WriteString(stdin, first+"\n")
	err = cmd.Wait()
	endChildren(cmd, c.argv[0])
	switch {
	case done:
		return nil
	case err != nil:
		return fmt.Errorf("run %s: %w", c.argv[0], err)
	}
	return fmt.Errorf("%s ended with no answer", c.argv[0])
}

// stdoutLines gives each whole line that is written to it, with no \n, to each.
type stdoutLines struct {
	rest []byte
	each func(line []byte)
}

func (w *stdoutLines) Write(p []byte) (int, error) {
	w.rest = append(w.rest, p...)
	for {
		line, rest, ok := bytes.Cut(w.rest, []byte("\n"))
		if !ok {
			return len(p), nil
		}
		w.each(line)
		w.rest = rest
	}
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
