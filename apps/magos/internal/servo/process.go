package servo

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"uuid"
)

const (
	// loginWait is the longest wait for the login shell to give its PATH.
	loginWait = 10 * time.Second
	// maxLine is the longest line of a harness that gives an event.
	maxLine = 64 << 20
	// pathMark comes before and after the PATH that the login shell prints.
	pathMark = "__MAGOS_PATH__"
)

// loginScript prints the PATH that a login shell exports between two marks.
// printenv runs as a program, so a shell whose $PATH is a list, as fish, gives
// the PATH that it exports too.
const loginScript = "/usr/bin/printf " + pathMark + "; /usr/bin/printenv PATH; /usr/bin/printf " + pathMark

// harnessProc is a started harness process. wait returns after stdout ends,
// with an error that has ExitCode() for a code other than 0. kill sends a
// signal to the process group of the harness.
type harnessProc struct {
	stdin  io.WriteCloser
	stdout io.Reader
	stderr io.Reader
	wait   func() error
	kill   func(sig syscall.Signal) error
}

//go:generate go tool moq -out starter_moq_test.go . starter

// starter starts the process of a harness session sid in dir: argv holds
// the binary, and then its arguments.
type starter interface {
	start(dir string, argv []string, sid uuid.UUID) (harnessProc, error)
}

// execStarter starts a process through os/exec, on the PATH of the login
// shell.
type execStarter struct {
	login *loginEnv
}

func (e *execStarter) start(dir string, argv []string, sid uuid.UUID) (harnessProc, error) {
	bin := argv[0]
	e.login.use()
	exe, err := exec.LookPath(bin)
	if err != nil {
		return harnessProc{}, fmt.Errorf("find %s: %w", bin, err)
	}
	cmd := exec.Command(exe, argv[1:]...)
	cmd.Dir = dir
	// The harness leads a session of its own, with no terminal, as under
	// launchd: a stop reaches its whole group, and a read of /dev/tty fails
	// at once, where a background group of a terminal would stop.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Env = harnessEnv(os.Environ(), sid)
	p := harnessProc{wait: cmd.Wait}
	if p.stdin, err = cmd.StdinPipe(); err != nil {
		return harnessProc{}, fmt.Errorf("start %s: %w", bin, err)
	}
	if p.stdout, err = cmd.StdoutPipe(); err != nil {
		return harnessProc{}, fmt.Errorf("start %s: %w", bin, err)
	}
	if p.stderr, err = cmd.StderrPipe(); err != nil {
		return harnessProc{}, fmt.Errorf("start %s: %w", bin, err)
	}
	if err := cmd.Start(); err != nil {
		return harnessProc{}, fmt.Errorf("start %s: %w", bin, err)
	}
	pid := cmd.Process.Pid
	p.kill = func(sig syscall.Signal) error { return signalGroup(pid, sig) }
	return p, nil
}

// loginEnv gives this process the PATH of the login shell, before the first
// harness or the first git, whichever comes first.
type loginEnv struct {
	shell string
	once  sync.Once
}

// use sets the PATH of this process to the PATH of the login shell at its
// first call. A shell that gives no PATH leaves the PATH of the Servo.
func (l *loginEnv) use() {
	l.once.Do(func() {
		path, err := loginPath(context.Background(), l.shell)
		if err != nil {
			log.Printf("[WARN] the login shell %s gives no PATH, so harnesses and git run on the PATH of the Servo: %v", l.shell, err)
			return
		}
		if err := os.Setenv("PATH", path); err != nil {
			log.Printf("[WARN] set the PATH of the login shell: %v", err)
		}
	})
}

// loginPath gives the PATH that the login shell exports, within loginWait.
// Its empty entries go, and each entry left must be absolute.
func loginPath(ctx context.Context, shell string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, loginWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, shell, "-l", "-c", loginScript)
	// The shell leads a session of its own, with no terminal, and the
	// children of its profile are in its group: the end of ctx sends SIGTERM
	// to them all, and the end of the read SIGKILL.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return signalGroup(cmd.Process.Pid, syscall.SIGTERM) }
	// A child of the profile can hold stdout open after the shell ends: the
	// wait for it ends after WaitDelay, and the output is whole.
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	// No grace before this SIGKILL: Output has waited for the shell, so a
	// later signal could reach a new group with the same id.
	if cmd.Process != nil {
		if kerr := signalGroup(cmd.Process.Pid, syscall.SIGKILL); kerr != nil {
			log.Printf("[WARN] end the children of the login shell %s: %v", shell, kerr)
		}
	}
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return "", fmt.Errorf("run %s: %w", shell, err)
	}
	_, rest, ok := strings.Cut(string(out), pathMark)
	text, _, ok2 := strings.Cut(rest, pathMark)
	if !ok || !ok2 {
		return "", fmt.Errorf("%s printed no PATH between the marks", shell)
	}
	var entries []string
	for entry := range strings.SplitSeq(strings.TrimSpace(text), ":") {
		if entry == "" {
			continue
		}
		if !filepath.IsAbs(entry) {
			return "", fmt.Errorf("the PATH of %s holds %q, which is not absolute", shell, entry)
		}
		entries = append(entries, entry)
	}
	if len(entries) == 0 {
		return "", fmt.Errorf("the PATH of %s is empty", shell)
	}
	return strings.Join(entries, ":"), nil
}

// signalGroup sends sig to each process of the group pgid. A group with no
// process left is no error, nor is EPERM on macOS: it gives EPERM for a group
// whose only process is a zombie, as a harness that has ended and that the
// Servo has not waited for yet. Linux signals a zombie with no error.
func signalGroup(pgid int, sig syscall.Signal) error {
	err := syscall.Kill(-pgid, sig)
	zombie := errors.Is(err, syscall.EPERM) && runtime.GOOS == "darwin"
	if err != nil && !errors.Is(err, syscall.ESRCH) && !zombie {
		return fmt.Errorf("send %v to the process group %d: %w", sig, pgid, err)
	}
	return nil
}

// harnessLog writes to the harness log of a session. A write that fails, as
// on a full disk, is logged once and stops no read of the harness: the log
// keeps what came before it.
type harnessLog struct {
	f      *os.File
	what   string
	failed bool
}

func (h *harnessLog) Write(b []byte) (int, error) {
	if h.failed {
		return len(b), nil
	}
	if _, err := h.f.Write(b); err != nil {
		h.failed = true
		log.Printf("[WARN] write %s: %v", h.what, err)
	}
	return len(b), nil
}

// harnessEnv gives base without CLAUDECODE, each CLAUDE_* and MAGOS_SESSION,
// and with MAGOS_SESSION=sid.
func harnessEnv(base []string, sid uuid.UUID) []string {
	env := make([]string, 0, len(base)+1)
	for _, kv := range base {
		name, _, _ := strings.Cut(kv, "=")
		if name == "CLAUDECODE" || strings.HasPrefix(name, "CLAUDE_") || name == "MAGOS_SESSION" {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "MAGOS_SESSION="+sid.String())
}

// readLines reads r a line at a time and gives each line that is not empty,
// with no \n, to each, as a new slice that each can keep. A line longer than
// maxLine is skipped, with a [WARN] line that names what. It returns nil at
// io.EOF.
func readLines(r io.Reader, what string, each func(line []byte)) error {
	br := bufio.NewReader(r)
	var line []byte
	size := 0
	for {
		part, err := br.ReadSlice('\n')
		size += len(part)
		if size <= maxLine+1 {
			line = append(line, part...)
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		eof := errors.Is(err, io.EOF)
		if err != nil && !eof {
			return fmt.Errorf("read %s: %w", what, err)
		}
		n := size
		if !eof {
			n-- // the \n
		}
		switch {
		case n > maxLine:
			log.Printf("[WARN] %s: skipped a line of %d bytes, over %d", what, n, maxLine)
		case n > 0:
			each(line[:n])
		}
		if eof {
			return nil
		}
		line, size = nil, 0
	}
}
