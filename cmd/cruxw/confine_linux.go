//go:build linux

package main

import (
	"os"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/crex"
)

// Description of errors from [confine].
const descConfine = "failed to confine cruxw"

// Keeps cruxw from gaining privileges, checks that it holds none, and
// restricts what it can reach.
//
// Sets no_new_privs on every thread, so no program cruxw runs can gain
// privileges, even from file capabilities or the set-user-ID bit. Fails
// with [errPrivileged] when cruxw runs as root or holds a capability,
// since the agent starts it as a user of its own with none. Then denies
// cruxw every file except those below /proc ([restrictAccess]), and every
// syscall it does not make ([restrictOtherSyscalls]).
func confine() error {
	if err := setNoNewPrivs(); err != nil {
		return err
	}
	if err := checkUnprivileged(); err != nil {
		return err
	}
	if err := restrictAccess(); err != nil {
		return err
	}
	return restrictOtherSyscalls()
}

// Fails with [errPrivileged] when cruxw runs as root or holds a capability.
func checkUnprivileged() error {
	if os.Getuid() == 0 || os.Geteuid() == 0 || os.Getgid() == 0 || os.Getegid() == 0 {
		return crex.Fail(errPrivileged).
			Description(descConfine).
			Reason("cruxw runs as root").
			Err()
	}
	held, err := holdsCapability()
	if err != nil {
		return err
	}
	if held {
		return crex.Fail(errPrivileged).
			Description(descConfine).
			Reason("cruxw holds a capability").
			Err()
	}
	return nil
}

// Whether this process holds any capability, permitted, effective, or inheritable.
func holdsCapability() (bool, error) {
	header := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var data [2]unix.CapUserData
	if err := unix.Capget(&header, &data[0]); err != nil {
		return false, crex.From(crex.Explain(err)).
			Description(descConfine).
			Reason("cruxw's capabilities could not be read").
			Err()
	}
	for _, d := range data {
		if d.Effective != 0 || d.Permitted != 0 || d.Inheritable != 0 {
			return true, nil
		}
	}
	return false, nil
}
