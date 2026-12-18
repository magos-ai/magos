package servo

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
)

// procStart gives the start time of the process pid, as "<boot id>:<ticks>",
// and "" when no process has the id. The ticks count from the boot, so the
// boot id comes with them. With the id, it tells the process from a later
// one that takes the id again.
func procStart(pid int) (string, error) {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read the start of the process %d: %w", pid, err)
	}
	// The name of the program, the field 2, is in parentheses and can hold
	// spaces and parentheses: the fields from 3 on come after the last ")".
	const startField = 22 // starttime, in proc_pid_stat(5)
	i := strings.LastIndexByte(string(stat), ')')
	var fields []string
	if i >= 0 {
		fields = strings.Fields(string(stat[i+1:]))
	}
	if len(fields) < startField-2 {
		return "", fmt.Errorf("read the start of the process %d: /proc/%d/stat has no field %d", pid, pid, startField)
	}
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return "", fmt.Errorf("read the boot id: %w", err)
	}
	return strings.TrimSpace(string(boot)) + ":" + fields[startField-3], nil
}
