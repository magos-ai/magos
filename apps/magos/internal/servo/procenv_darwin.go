package servo

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"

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
	// The count of the arguments, the path of the program, NULs up to the
	// arguments, the arguments, the environment, and strings of the system.
	b, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil || len(b) < 4 {
		return nil
	}
	argc := binary.NativeEndian.Uint32(b)
	_, b, _ = bytes.Cut(b[4:], []byte{0})
	b = bytes.TrimLeft(b, "\x00")
	for ; argc > 0 && len(b) > 0; argc-- {
		_, b, _ = bytes.Cut(b, []byte{0})
	}
	return b
}

// parentOf gives the id of the parent of the process pid, and 0 when no
// process has the id.
func parentOf(pid int) int {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.pid", pid)
	if err != nil || len(procs) == 0 {
		return 0
	}
	return int(procs[0].Eproc.Ppid)
}
