package servo

import (
	"bytes"
	"errors"
	"os"
	"runtime"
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
// debugger that attaches to a parent of its own makes the parents a circle. A
// pass over a script that calls itself costs the square of its depth, about
// 1 s at this one.
const maxParents = 256

// sessionGroups are the process groups of the session sid: the group of its
// harness, and each other group that holds a process with the mark of the
// session. Claude Code starts each command of its Bash tool in an OS session
// of its own, and a process that the command leaves behind has no parent that
// leads to the harness.
type sessionGroups struct {
	harness int          // the group of the harness, and 0 for none
	sid     uuid.UUID    // the session
	chosen  map[int]bool // the other groups that got a signal, up to their end
}

// signal sends sig to each group of the session. The harness gets the SIGTERM
// last, as it is the parent that shows that the processes of its tools are of
// the session, and the SIGKILL first, so that it starts no tool after the pass.
// The SIGKILL can come in the middle of the start of a tool, which the first
// pass then does not see: a second one ends it.
func (g *sessionGroups) signal(sig syscall.Signal) error {
	var errs []error
	if g.harness > 0 && sig == syscall.SIGKILL {
		errs = append(errs, signalGroup(g.harness, sig))
		_, err := g.signalMarked(sig)
		errs = append(errs, err)
	}
	_, err := g.signalMarked(sig)
	errs = append(errs, err)
	if g.harness > 0 && sig != syscall.SIGKILL {
		errs = append(errs, signalGroup(g.harness, sig))
	}
	return errors.Join(errs...)
}

// signalMarked sends sig to each group that holds a process with the mark and
// no foreign process, but the group of the harness and the group of the Servo
// itself, and gives the count of these groups. A group that got a signal
// before gets the next one while it is there: the first one can end each
// process that showed that the group is of the session. It reads the marks at
// the first signal, so a process that took the id of another one gets none.
// ponytail: a process that a tool starts in a new group during the last pass
// of the SIGKILL can stay, and so can a tool that started some 20 ms before
// it: its shell hides the mark, and its program is not there yet. A later pass
// would catch both.
func (g *sessionGroups) signalMarked(sig syscall.Signal) (int, error) {
	pids, listErr := userProcesses() // With no list, the chosen groups still get sig.
	mark := sessionMark(g.sid) + "\x00"
	groups, shells := map[int]bool{}, map[int]bool{}
	for _, pid := range pids {
		if !hasVariable(processEnv(pid), mark) {
			continue
		}
		// On macOS the parents that hide their environment, as /bin/zsh, passed
		// the mark on. On Linux no shell hides it, but systemd --user can, and
		// it is the parent of the person's apps too.
		for p := parentOf(pid); runtime.GOOS == "darwin" && p > 1 && !shells[p] && !hasVariable(processEnv(p), "HOME="); p = parentOf(p) {
			shells[p] = true
		}
		// A process that ended has no group. A signal to the group 1 would go
		// to each process of the user.
		pgid, err := syscall.Getpgid(pid)
		if err == nil && pgid > 1 && pgid != g.harness && pgid != syscall.Getpgrp() {
			groups[pgid] = true
		}
	}
	for _, pid := range pids {
		pgid, err := syscall.Getpgid(pid)
		if err == nil && groups[pgid] && foreign(pid, mark, shells) {
			delete(groups, pgid)
		}
	}
	for pgid := range g.chosen {
		if syscall.Kill(-pgid, 0) == nil {
			groups[pgid] = true
		} else {
			delete(g.chosen, pgid) // Another group can take its id.
		}
	}
	errs := make([]error, 0, 1+len(groups))
	errs = append(errs, listErr)
	for pgid := range groups {
		errs = append(errs, signalGroup(pgid, sig))
	}
	if sig != 0 {
		g.chosen = groups
	}
	return len(groups), errors.Join(errs...)
}

// foreign reports whether the process pid comes from outside the session: of
// the process and its parents, up to the Servo or launchd, the last one that
// tells started with no mark. So does an app that a command of the session
// sent its environment to, as zed does: its shells, in which the person works,
// have the mark, but the app has none. A process that dropped the mark, as
// brew and the servers of the MCP SDK do, has a parent with it. A process
// whose environment the system hides, with no HOME, tells nothing, unless it
// is in shells: a process with the mark got it from there. Parents in a circle
// tell nothing, so the process counts as foreign.
func foreign(pid int, mark string, shells map[int]bool) bool {
	outside := false
	for range maxParents {
		env := processEnv(pid)
		switch {
		case hasVariable(env, mark):
			outside = false
		case hasVariable(env, "HOME="):
			outside = true
		case shells[pid]:
			outside = false
		}
		pid = parentOf(pid)
		if pid <= 1 || pid == os.Getpid() {
			return outside
		}
	}
	return true
}

// hasVariable reports whether a variable of env, of processEnv, starts with v.
func hasVariable(env []byte, v string) bool {
	return bytes.HasPrefix(env, []byte(v)) || bytes.Contains(env, []byte("\x00"+v))
}
