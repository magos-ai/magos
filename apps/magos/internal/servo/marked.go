package servo

import (
	"bytes"
	"errors"
	"os"
	"syscall"
	"uuid"
)

// sessionMark gives the variable that each process of the harness session sid
// inherits from its harness.
func sessionMark(sid uuid.UUID) string { return "MAGOS_SESSION=" + sid.String() }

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

// hasMark reports whether env, of processEnv, is of a process of the session
// sid: it has the mark, and the XPC_SERVICE_NAME of the Servo, or none as the
// Servo. launchd gives each process that it starts a name of its own, so an
// app of the person that the session opened with open, which passes the mark
// on, is no process of the session.
func hasMark(env []byte, sid uuid.UUID) bool {
	const service = "XPC_SERVICE_NAME="
	env = append([]byte{0}, env...)
	if !bytes.Contains(env, []byte("\x00"+sessionMark(sid)+"\x00")) {
		return false
	}
	name, ok := os.LookupEnv("XPC_SERVICE_NAME")
	if !ok {
		return !bytes.Contains(env, []byte("\x00"+service))
	}
	return bytes.Contains(env, []byte("\x00"+service+name+"\x00"))
}

// signalMarked sends sig to each group, but the group skip and the group of
// the Servo itself, that holds a process of the session sid, and gives the count of these
// groups. It reads the mark of a process right before the signal, not from a
// list, so a process that took the id of another one gets no signal.
// ponytail: one pass, so a process that starts in a new group during the pass
// of the SIGKILL can stay; passes until one finds none would catch it.
func signalMarked(sid uuid.UUID, skip int, sig syscall.Signal) (int, error) {
	pids, err := userProcesses()
	if err != nil {
		return 0, err
	}
	groups := map[int]bool{}
	var errs []error
	for _, pid := range pids {
		if !hasMark(processEnv(pid), sid) {
			continue
		}
		pgid, err := syscall.Getpgid(pid)
		// A process that ended has no group. A signal to the group 1 would go
		// to each process of the user.
		if err != nil || pgid <= 1 || pgid == skip || pgid == syscall.Getpgrp() || groups[pgid] {
			continue
		}
		groups[pgid] = true
		errs = append(errs, signalGroup(pgid, sig))
	}
	return len(groups), errors.Join(errs...)
}
