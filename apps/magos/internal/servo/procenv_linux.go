package servo

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// userProcesses gives the ids of the processes of the computer: processEnv
// reads only those of the user of the Servo.
func userProcesses() ([]int, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, fmt.Errorf("list the processes: %w", err)
	}
	var pids []int
	for _, e := range entries {
		if pid, err := strconv.Atoi(e.Name()); err == nil {
			pids = append(pids, pid)
		}
	}
	return pids, nil
}

// processEnv gives the environment that the process pid started with, each
// variable with a NUL after it. It gives none for a process that ended or
// that another user runs.
func processEnv(pid int) []byte {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/environ")
	if err != nil {
		return nil
	}
	return b
}

// parentOf gives the id of the parent of the process pid, and 0 when no
// process has the id.
func parentOf(pid int) int {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0
	}
	// The state and the parent come after the name in parentheses, which can
	// hold spaces and parentheses.
	fields := strings.Fields(string(b[bytes.LastIndexByte(b, ')')+1:]))
	if len(fields) < 2 {
		return 0
	}
	ppid, err := strconv.Atoi(fields[1])
	if err != nil {
		return 0
	}
	return ppid
}
