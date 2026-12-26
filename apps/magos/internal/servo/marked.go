package servo

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"syscall"
	"uuid"
)

// markVariable holds the mark of a session. macOS sets this variable to the
// identifier of an app that it opens, or removes it. So each process of a
// harness session inherits the mark, but not an app that the session opened
// with open, in which the person can work, nor a process from that app, but
// for the environment that a command sends to an app (foreign).
const markVariable = "__CFBundleIdentifier"

// sessionMark gives the variable with the mark of the harness session sid.
func sessionMark(sid uuid.UUID) string { return markVariable + "=magos.session." + sid.String() }

// maxParents is how many processes foreign reads, from a process up: a
// debugger that attaches to a parent of its own makes the parents a circle.
const maxParents = 64

// sessionGroups are the process groups of the session sid: the group of its
// harness, and each other group that holds a process with the mark of the
// session. Claude Code starts each command of its Bash tool in an OS session
// of its own, and a process that the command leaves behind has no parent that
// leads to the harness.
type sessionGroups struct {
	harness int          // the group of the harness, and 0 for none
	sid     uuid.UUID    // the session
	chosen  map[int]bool // the other groups that got a signal
}

// signal sends sig to each group of the session.
func (g *sessionGroups) signal(sig syscall.Signal) error {
	var err error
	if g.harness > 0 {
		err = signalGroup(g.harness, sig)
	}
	_, markedErr := g.signalMarked(sig)
	return errors.Join(err, markedErr)
}

// signalMarked sends sig to each group that holds a process with the mark and
// no foreign process, but the group of the harness and the group of the Servo
// itself, and gives the count of these groups. A group that got a signal
// before gets the next one while it holds a process with the mark: the first
// one can end the parent that showed that a process is not foreign. It reads
// the marks at each signal, so a process that took the id of another one gets
// no signal.
// ponytail: one pass, so a process that starts in a new group during the pass
// of the SIGKILL can stay; passes until one finds none would catch it.
func (g *sessionGroups) signalMarked(sig syscall.Signal) (int, error) {
	pids, err := userProcesses()
	if err != nil {
		return 0, err
	}
	mark := sessionMark(g.sid) + "\x00"
	groups, parents := map[int]bool{}, map[int]bool{} // of the processes with the mark
	for _, pid := range pids {
		if !hasVariable(processEnv(pid), mark) {
			continue
		}
		parents[parentOf(pid)] = true
		// A process that ended has no group. A signal to the group 1 would go
		// to each process of the user.
		pgid, err := syscall.Getpgid(pid)
		if err == nil && pgid > 1 && pgid != g.harness && pgid != syscall.Getpgrp() {
			groups[pgid] = true
		}
	}
	for _, pid := range pids {
		pgid, err := syscall.Getpgid(pid)
		if err == nil && groups[pgid] && !g.chosen[pgid] && foreign(pid, mark, parents) {
			delete(groups, pgid)
		}
	}
	var errs []error
	for pgid := range groups {
		errs = append(errs, signalGroup(pgid, sig))
	}
	if g.chosen == nil {
		g.chosen = map[int]bool{}
	}
	maps.Copy(g.chosen, groups)
	return len(groups), errors.Join(errs...)
}

// foreign reports whether the process pid comes from outside the session: of
// the process and its parents, up to the Servo or launchd, the last one that
// tells started with no mark. So does an app that a command of the session
// sent its environment to, as zed does: its shells, in which the person works,
// have the mark, but the app has none. A process that dropped the mark, as
// brew and the servers of the MCP SDK do, has a parent with it. A process
// whose environment the system hides, with no HOME, tells nothing, unless it
// is in parents, the parents of the processes with the mark: they got the mark
// from it.
func foreign(pid int, mark string, parents map[int]bool) bool {
	outside := false
	for range maxParents {
		env := processEnv(pid)
		switch {
		case hasVariable(env, mark):
			outside = false
		case hasVariable(env, "HOME="):
			outside = true
		case parents[pid]:
			outside = false
		}
		pid = parentOf(pid)
		if pid <= 1 || pid == os.Getpid() {
			break
		}
	}
	return outside
}

// hasVariable reports whether a variable of env, of processEnv, starts with v.
func hasVariable(env []byte, v string) bool {
	return bytes.HasPrefix(env, []byte(v)) || bytes.Contains(env, []byte("\x00"+v))
}
