//go:build linux

package main

import (
	"os"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/crex"
)

// Description of errors from [confine].
const descConfine = "cannot confine cruxw"

// Keeps cruxw from gaining privileges, and checks that it holds none.
//
// Sets no_new_privs, so no program cruxw runs can gain privileges, even from
// file capabilities or the set-user-ID bit. Fails with [errPrivileged] when
// cruxw runs as root or holds a capability, since the agent starts it as a
// user of its own with none.
func confine() error {
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descConfine).
			Reason("no_new_privs could not be set").
			Err()
	}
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

// Whether this process holds any capability, permitted, effective, or
// inheritable.
func holdsCapability() (bool, error) {
	header := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var data [2]unix.CapUserData
	if err := unix.Capget(&header, &data[0]); err != nil {
		return false, crex.From(crex.Explain(err)).
			Description(descConfine).
			Reason("the capabilities of cruxw could not be read").
			Err()
	}
	for _, d := range data {
		if d.Effective != 0 || d.Permitted != 0 || d.Inheritable != 0 {
			return true, nil
		}
	}
	return false, nil
}
