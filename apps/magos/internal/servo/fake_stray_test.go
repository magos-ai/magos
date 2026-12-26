package servo

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"syscall"
	"time"
	"uuid"
)

// strayMain runs a stray in mode, and gives its exit code: a process in a
// session of its own, as a dev server that the Bash tool of Claude Code
// starts. It prints a line once it handles SIGTERM. It is this test binary,
// as macOS hides the environment of /bin/sh.
//   - tidy writes the file stray-termed at SIGTERM, and ends.
//   - stubborn ignores SIGTERM.
//   - piped ends at the end of its stdin.
//   - app starts a shell with a stray in the mode piped, on its own stdin
//     and with the variable of its last argument, and ends with it: so an
//     app gives its shells the environment that a command of a session sent.
//   - orphans starts a stray in the mode stubborn in its own group, with the
//     variable of its last argument and no parent, and ignores SIGTERM.
//   - job starts a stray in the mode orphans in a group of its own, with the
//     variable of its last argument, writes its pid to the file job, and
//     ignores SIGTERM: so an app has a job in its shell.
//   - drops starts a stray in the mode piped in its own group, with HOME and
//     no mark, as brew and the servers of the MCP SDK start, and ignores
//     SIGTERM.
//   - signals sends SIGKILL to the processes of the session of its last
//     argument, and exits with 0 when it lives on.
func strayMain(mode string) int {
	switch mode {
	case "signals":
		return signalsMain()
	case "piped":
		fmt.Println()
		_, _ = io.Copy(io.Discard, os.Stdin) // An error ends it too.
		return 0
	case "drops":
		child := exec.Command(os.Args[0])
		child.Env = []string{"HOME=/", "MAGOS_FAKE_STRAY=piped"}
		if _, err := child.StdinPipe(); err != nil || startReady(child) != nil {
			return 1
		}
		mode = "stubborn"
	case "job":
		mark := os.Args[len(os.Args)-1]
		child, err := strayCommand("orphans", mark)
		if err != nil {
			return 1
		}
		child.Env = append(child.Env, mark)
		if startReady(child) != nil || os.WriteFile("job", []byte(strconv.Itoa(child.Process.Pid)), 0o600) != nil {
			return 1
		}
		mode = "stubborn"
	case "orphans":
		child := exec.Command("/bin/bash", "-c", `"$0" & true`, os.Args[0])
		child.Env = append(os.Environ(), "MAGOS_FAKE_STRAY=stubborn", os.Args[len(os.Args)-1])
		if startReady(child) != nil || child.Wait() != nil {
			return 1
		}
		mode = "stubborn"
	case "app":
		child := exec.Command("/bin/bash", "-c", `"$0"; true`, os.Args[0])
		child.Env = append(os.Environ(), "MAGOS_FAKE_STRAY=piped", os.Args[len(os.Args)-1])
		child.Stdin, child.Stdout = os.Stdin, os.Stdout
		if child.Run() != nil {
			return 1
		}
		return 0
	}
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

// signalsMain runs the mode signals of strayMain.
func signalsMain() int {
	sid, err := uuid.Parse(os.Args[len(os.Args)-1])
	if err != nil {
		return 1
	}
	if n, err := (&sessionGroups{sid: sid}).signalMarked(syscall.SIGKILL); n != 0 || err != nil {
		return 1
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

// startReady starts cmd, and returns once it printed its first line, as it is
// ready for a signal.
func startReady(cmd *exec.Cmd) error {
	out, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("start %s: %w", cmd.Path, err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", cmd.Path, err)
	}
	if _, err := bufio.NewReader(out).ReadString('\n'); err != nil {
		return fmt.Errorf("read the first line of %s: %w", cmd.Path, err)
	}
	return nil
}

// startStrays starts a stray in each mode, and gives their pids. It stops at
// the first one that does not start.
func startStrays(modes ...string) []int {
	var pids []int
	for _, mode := range modes {
		cmd, err := strayCommand(mode)
		if err != nil || startReady(cmd) != nil {
			return pids
		}
		pids = append(pids, cmd.Process.Pid)
	}
	return pids
}
