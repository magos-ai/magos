package servo

import (
	"fmt"
	"os"
	"strconv"
	"uuid"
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

// ofOpenedApp reports false: Linux has no launchd, which starts an app that a
// process opened on macOS.
func ofOpenedApp(int, uuid.UUID) bool { return false }
