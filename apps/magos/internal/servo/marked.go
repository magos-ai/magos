package servo

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"syscall"
	"uuid"
)

// markVariable holds the mark of a session. macOS sets this variable to the
// identifier of an app that it opens, or removes it. So each process of a
// harness session inherits the mark, but not an app that the session opened
// with open, in which the person can work, nor a process from that app, but
// for the environment that a command sends to an app (sentMark).
const markVariable = "__CFBundleIdentifier"

// sessionMark gives the variable with the mark of the harness session sid.
func sessionMark(sid uuid.UUID) string { return markVariable + "=magos.session." + sid.String() }

// maxParents is how many parents of a process sentMark reads: a debugger that
// attaches to a parent of its own makes the parents a circle.
const maxParents = 64

// signalSession sends sig to the group pgid of the harness of the session sid,
// when it is not 0, and to each other group that holds a process with the
// mark of the session: Claude Code starts each command of its Bash tool in an
// OS session of its own, and a process that the command leaves behind has no
// parent that leads to the harness.
func signalSession(pgid int, sid uuid.UUID, sig syscall.Signal) error {
	var err error
	if pgid > 0 {
		err = signalGroup(pgid, sig)
	}
	_, markedErr := signalMarked(sid, pgid, sig)
	return errors.Join(err, markedErr)
}

// hasVariable reports whether a variable of env, of processEnv, starts with v.
func hasVariable(env []byte, v string) bool {
	return bytes.HasPrefix(env, []byte(v)) || bytes.Contains(env, []byte("\x00"+v))
}

// unmarked reports whether the process pid started with no mark. A process
// whose environment the system hides, with no HOME, tells nothing.
func unmarked(pid int, mark string) bool {
	env := processEnv(pid)
	return hasVariable(env, "HOME=") && !hasVariable(env, mark+"\x00")
}

// inGroup reports whether the process pid is in the group pgid.
func inGroup(pid, pgid int) bool {
	g, err := syscall.Getpgid(pid)
	return err == nil && g == pgid
}

// sentMark reports whether the process pid with mark did not inherit it: a
// parent below the Servo or launchd started with no mark. So does an app that
// a command of the session sent its environment to, as zed does, and that
// gives it to its shells, in which the person works.
func sentMark(pid int, mark string) bool {
	p := pid
	for range maxParents {
		p = parentOf(p)
		if p <= 1 || p == os.Getpid() {
			return false
		}
		if unmarked(p, mark) {
			return true
		}
	}
	return false
}

// signalMarked sends sig to each group, but the group skip and the group of
// the Servo itself, that holds a process that inherited the mark of the session
// sid, and no process that started with none. It gives the count of these
// groups. It reads the mark of a process right before the signal, not from a
// list, so a process that took the id of another one gets no signal.
// ponytail: one pass, so a process that starts in a new group during the pass
// of the SIGKILL can stay; passes until one finds none would catch it.
func signalMarked(sid uuid.UUID, skip int, sig syscall.Signal) (int, error) {
	pids, err := userProcesses()
	if err != nil {
		return 0, err
	}
	mark := sessionMark(sid)
	n, groups := 0, map[int]bool{} // the groups that got the signal, and those seen
	var errs []error
	for _, pid := range pids {
		if !hasVariable(processEnv(pid), mark+"\x00") || sentMark(pid, mark) {
			continue
		}
		pgid, err := syscall.Getpgid(pid)
		// A process that ended has no group. A signal to the group 1 would go
		// to each process of the user.
		if err != nil || pgid <= 1 || pgid == skip || pgid == syscall.Getpgrp() || groups[pgid] {
			continue
		}
		groups[pgid] = true
		if slices.ContainsFunc(pids, func(p int) bool { return inGroup(p, pgid) && unmarked(p, mark) }) {
			// An app can be in the group: its process lost its parent.
			continue
		}
		n++
		errs = append(errs, signalGroup(pgid, sig))
	}
	return n, errors.Join(errs...)
}
