package servo

import (
	"bytes"
	"cmp"
	"context"
	"errors"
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

// gitError is the answer of a git that ended by itself with an error, as for
// an object that the repository does not have: not a stop of the run.
type gitError struct {
	sub  string // the command of git, as cat-file
	line string // the last line of the stderr of git, or its exit status
}

func (e *gitError) Error() string { return "git " + e.sub + ": " + e.line }

// run runs git with args in the repository gitDir, or in none when it is
// empty, with its stdout into out, nil for none. Git runs in a session of
// its own, with no terminal and no prompt, and its group ends at the end of
// ctx or after limit. When git ends by itself with an error, the error is a
// *gitError; else it names the limit or the cancel that ended git.
func (g *gitRunner) run(ctx context.Context, gitDir string, out io.Writer, args ...string) error {
	g.login.use()
	sub := args[0]
	if gitDir != "" {
		// --git-dir, not the folder of the process: a config with
		// safe.bareRepository=explicit takes a bare repository only so, and
		// it comes before GIT_DIR of the environment.
		args = append([]string{"--git-dir=" + gitDir}, args...)
	}
	ctx, cancel := context.WithTimeoutCause(ctx, g.limit, fmt.Errorf("git ran longer than %v", g.limit))
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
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
		return fmt.Errorf("git %s: %w", sub, context.Cause(ctx))
	}
	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		// Git did not run, as with no git on the PATH, or out failed.
		return fmt.Errorf("git %s: %w", sub, err)
	}
	line := strings.TrimSpace(stderr.String())
	return &gitError{sub: sub, line: cmp.Or(line[strings.LastIndexByte(line, '\n')+1:], exit.Error())}
}

// output runs git as run does, and gives its stdout with no white space at
// its ends.
func (g *gitRunner) output(ctx context.Context, gitDir string, args ...string) (string, error) {
	var out strings.Builder
	err := g.run(ctx, gitDir, &out, args...)
	return strings.TrimSpace(out.String()), err
}
