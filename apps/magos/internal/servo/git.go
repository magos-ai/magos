package servo

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// emptyTree is the id of the tree with no entry, in a repository of SHA-1.
const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// emptyTree256 is the id of the tree with no entry, in a repository of
// SHA-256.
const emptyTree256 = "6ef19b41225c5369f1c104d45d8d85efa9b057b53b14b4b9b939dd74decc5321"

// gitRunner runs the git of the person, on the PATH of the login shell, with
// the person's own config and credentials.
type gitRunner struct {
	usePath func()        // sets the PATH of the login shell once
	allow   string        // GIT_ALLOW_PROTOCOL of the runs that may reach a source: their transports, as "https:ssh"
	limit   time.Duration // the longest run of one git
}

// gitError is the answer of a git that ended by itself with an error, as for
// an object that the repository does not have: not a stop of the run.
type gitError struct {
	sub  string // the command of git, as cat-file
	line string // the last line of the stderr of git, or its exit status
}

func (e *gitError) Error() string { return "git " + e.sub + ": " + e.line }

// gitIO holds the streams of a run of git.
type gitIO struct {
	in   io.Reader             // the stdin of git, nil for none
	out  io.Writer             // the stdout of git, nil for none
	read func(io.Reader) error // reads the stdout of git as it comes, in place of out; nil for none
}

// run runs git with args in the repository gitDir, or in none when it is
// empty, with the streams std. Git runs in a session of its own, with no
// terminal and no prompt, and its group ends at the end of ctx or after
// limit. When git ends by itself with an error, the error is a *gitError;
// else it names the limit or the cancel that ended git. With std.read, the
// run is the one of stream.
func (g *gitRunner) run(ctx context.Context, gitDir string, std gitIO, args ...string) error {
	if std.read != nil {
		return g.stream(ctx, gitDir, std, args...)
	}
	g.usePath()
	sub := args[0]
	if sub == "-c" && len(args) > 2 {
		// A setting of this run comes before the command.
		sub = args[2]
	}
	// No run reads the attributes of a tree of the source: git 2.43 to
	// 2.45.2 read them from HEAD in a bare repository, and attr.tree of the
	// person can name a tree. An older git skips the key. A path that git
	// prints is quoted when it is not ASCII, as the app reads a diff,
	// whatever core.quotePath of the person says.
	// No fetch starts the maintenance of git: git 2.54 runs it also with the
	// gc.auto=0 of a mirror, and it drops a pinned commit with no ref.
	// The path of an item is the name of a folder, never a pattern of git: a
	// folder a* is not the folder another too.
	global := []string{"--literal-pathspecs", "-c", "attr.tree=" + emptyTree, "-c", "core.quotePath=true", "-c", "maintenance.auto=false"}
	if gitDir != "" {
		// --git-dir, not the folder of the process: a config with
		// safe.bareRepository=explicit takes a bare repository only so, and
		// it comes before GIT_DIR of the environment.
		global = append(global, "--git-dir="+gitDir)
	}
	args = append(global, args...)
	ctx, cancel := context.WithTimeoutCause(ctx, g.limit, fmt.Errorf("git ran longer than %v", g.limit))
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	// A mirror can lack blobs, and git fetches each object that it lacks by
	// itself, one at a time. Only the runs that must reach the source get a
	// transport; the fetch of diff brings all its blobs at once. In any other
	// run such a fetch fails at once, with each git: GIT_NO_LAZY_FETCH needs
	// git 2.45.
	allow := ""
	switch sub {
	case "clone", "ls-remote", "fetch", "diff":
		allow = g.allow
	}
	// GIT_NO_REPLACE_OBJECTS: a refs/replace that the mirror fetched from
	// the source changes no object of a pinned commit.
	cmd.Env = append(os.Environ(), "GIT_ALLOW_PROTOCOL="+allow, "GIT_TERMINAL_PROMPT=0", "GIT_NO_REPLACE_OBJECTS=1")
	cmd.Stdin, cmd.Stdout = std.in, std.out
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	// Git leads a session of its own, with no terminal to prompt on, and the
	// end of ctx sends SIGTERM to its whole group, as ssh. WaitDelay is the
	// grace of the group: then Go kills git alone.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return signalGroup(cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	if ctx.Err() != nil && cmd.Process != nil {
		// After the grace, SIGKILL ends the rest of the group, as an ssh that
		// ignores SIGTERM. A group with a process left keeps its id.
		if kerr := signalGroup(cmd.Process.Pid, syscall.SIGKILL); kerr != nil {
			log.Printf("[WARN] end the group of git %s: %v", sub, kerr)
		}
	}
	if gitDir != "" && allow != "" {
		removePackParts(gitDir)
	}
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

// removePackParts removes the parts of packs in the mirror gitDir: a fetch
// that stops leaves its part, and no run of git cleans a mirror up. It runs
// after each run that can fetch, also one that ends well, so it takes what a
// killed Servo left too. The caller of run holds the lock of the source, and
// the group of git has ended, so no fetch of this Servo still writes one.
func removePackParts(gitDir string) {
	dir := filepath.Join(gitDir, "objects", "pack")
	entries, err := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "tmp_") {
			err = errors.Join(err, os.Remove(filepath.Join(dir, e.Name())))
		}
	}
	if err != nil {
		// The error to give is the one of git: the next fetch tries again.
		log.Printf("[WARN] remove the parts of packs: %v", err)
	}
}

// output runs git as run does, and gives its stdout with no white space at
// its ends.
func (g *gitRunner) output(ctx context.Context, gitDir string, args ...string) (string, error) {
	var out strings.Builder
	err := g.run(ctx, gitDir, gitIO{out: &out}, args...)
	return strings.TrimSpace(out.String()), err
}

// stream runs git as run does, with std.in as its stdin, and std.read reads
// its stdout as it comes. An error of read ends git, and is the error to
// give.
func (g *gitRunner) stream(ctx context.Context, gitDir string, std gitIO, args ...string) error {
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := std.read(pr)
		// After an error, a write of git fails at once, and git ends.
		pr.CloseWithError(err)
		done <- err
	}()
	runErr := g.run(ctx, gitDir, gitIO{in: std.in, out: pw}, args...)
	// With no error, read has had all of the stdout of git.
	pw.CloseWithError(runErr)
	err := <-done
	// An error of read that is not the one of git came first: git failed
	// only as read stopped.
	if runErr != nil && (err == nil || errors.Is(err, runErr)) {
		err = runErr
	}
	return err
}
