package servo

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// procStart gives the start time of the process pid, as "<sec>.<usec>" of the
// clock, and "" when no process has the id. With the id, it tells the process
// from a later one that takes the id again.
func procStart(pid int) (string, error) {
	// The slice, not SysctlKinfoProc: that gives EIO for a pid with no
	// process, as for an answer of a wrong size.
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.pid", pid)
	if err != nil {
		return "", fmt.Errorf("read the start of the process %d: %w", pid, err)
	}
	if len(procs) == 0 {
		return "", nil
	}
	t := procs[0].Proc.P_starttime
	return fmt.Sprintf("%d.%06d", t.Sec, t.Usec), nil
}
