package servo

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"strings"
	"uuid"

	"golang.org/x/sys/unix"
)

// userProcesses gives the ids of the processes of the user of the Servo.
func userProcesses() ([]int, error) {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid())
	if err != nil {
		return nil, fmt.Errorf("list the processes of the user: %w", err)
	}
	pids := make([]int, 0, len(procs))
	for i := range procs {
		pids = append(pids, int(procs[i].Proc.P_pid))
	}
	return pids, nil
}

// processEnv gives the environment that the process pid started with, each
// variable with a NUL after it, and then strings of the system. It gives none
// for a process that ended, nor the variables of a program of macOS itself,
// as /bin/sh, or signed with the flag restrict, as Google Chrome: the system
// hides them.
func processEnv(pid int) []byte {
	_, env := processArgs(pid)
	return env
}

// processArgs gives the path of the program of the process pid, and its
// environment as processEnv does.
func processArgs(pid int) (path string, env []byte) {
	// The count of the arguments, the path of the program, NULs up to the
	// arguments, the arguments, the environment, and strings of the system.
	b, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil || len(b) < 4 {
		return "", nil
	}
	argc := binary.NativeEndian.Uint32(b)
	name, b, _ := bytes.Cut(b[4:], []byte{0})
	b = bytes.TrimLeft(b, "\x00")
	for ; argc > 0 && len(b) > 0; argc-- {
		_, b, _ = bytes.Cut(b, []byte{0})
	}
	return string(name), b
}

// ofOpenedApp reports whether the process pid with the mark of the session
// sid is an app that the session opened with open, or comes from one: open
// passes the mark on, but the person can work in the app. launchd starts it
// with an XPC_SERVICE_NAME of its own, application.<id>, and a child that it
// forks has 0, as each child of a shell, so the parents decide. An app that
// hides its environment, as Terminal, shows by its path. A Servo that an app
// started, as in an IDE, passes the name of that app on.
func ofOpenedApp(pid int, sid uuid.UUID) bool {
	const service = "XPC_SERVICE_NAME="
	own := []byte("\x00" + service + os.Getenv("XPC_SERVICE_NAME") + "\x00")
	for pid > 1 && pid != os.Getpid() {
		path, env := processArgs(pid)
		if strings.Contains(path, ".app/Contents/MacOS/") && !hasMark(env, sid) {
			return true
		}
		env = append([]byte{0}, env...)
		if bytes.Contains(env, []byte("\x00"+service+"application.")) && !bytes.Contains(env, own) {
			return true
		}
		procs, err := unix.SysctlKinfoProcSlice("kern.proc.pid", pid)
		if err != nil || len(procs) == 0 {
			return false
		}
		pid = int(procs[0].Eproc.Ppid)
	}
	return false
}
