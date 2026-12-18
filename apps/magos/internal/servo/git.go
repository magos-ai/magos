package servo

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// gitRunner runs the git of the person, on the PATH of the login shell, with
// the person's own config and credentials.
type gitRunner struct {
	login *loginEnv
	allow string        // GIT_ALLOW_PROTOCOL: the transports that git may use, as "https:ssh"
	limit time.Duration // the longest run of one git
}

// run runs git with args in the folder dir, with its stdout into out, nil
// for none. Git runs in a session of its own, with no terminal and no
// prompt, and its group ends at the end of ctx or after limit. The error
// holds the last line of the stderr of git, or the limit that ended it.
func (g *gitRunner) run(ctx context.Context, dir string, out io.Writer, args ...string) error {
	g.login.use()
	ctx, cancel := context.WithTimeoutCause(ctx, g.limit, fmt.Errorf("git ran longer than %v", g.limit))
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_ALLOW_PROTOCOL="+g.allow, "GIT_TERMINAL_PROMPT=0")
	cmd.Stdout = out
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	// Git leads a session of its own, with no terminal to prompt on, and the
	// end of ctx sends SIGTERM to its whole group, as ssh.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return signalGroup(cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return fmt.Errorf("git %s: %w", args[0], context.Cause(ctx))
	}
	line := strings.TrimSpace(stderr.String())
	line = line[strings.LastIndexByte(line, '\n')+1:]
	if line == "" {
		return fmt.Errorf("git %s: %w", args[0], err)
	}
	return fmt.Errorf("git %s: %s", args[0], line)
}

// output runs git as run does, and gives its stdout with no white space at
// its ends.
func (g *gitRunner) output(ctx context.Context, dir string, args ...string) (string, error) {
	var out strings.Builder
	err := g.run(ctx, dir, &out, args...)
	return strings.TrimSpace(out.String()), err
}
