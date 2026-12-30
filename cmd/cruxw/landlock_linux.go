//go:build linux

package main

import (
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/crex"
)

// Directory cruxw reads its peers' cgroups from, the only files it may open
// once confined.
const procDir = "/proc"

// Rights cruxw keeps on [procDir].
const procRights = unix.LANDLOCK_ACCESS_FS_READ_FILE | unix.LANDLOCK_ACCESS_FS_READ_DIR

// Rights on files and directories of the first version of the Landlock interface.
const landlockV1Rights = unix.LANDLOCK_ACCESS_FS_EXECUTE | unix.LANDLOCK_ACCESS_FS_WRITE_FILE |
	unix.LANDLOCK_ACCESS_FS_READ_FILE | unix.LANDLOCK_ACCESS_FS_READ_DIR |
	unix.LANDLOCK_ACCESS_FS_REMOVE_DIR | unix.LANDLOCK_ACCESS_FS_REMOVE_FILE |
	unix.LANDLOCK_ACCESS_FS_MAKE_CHAR | unix.LANDLOCK_ACCESS_FS_MAKE_DIR |
	unix.LANDLOCK_ACCESS_FS_MAKE_REG | unix.LANDLOCK_ACCESS_FS_MAKE_SOCK |
	unix.LANDLOCK_ACCESS_FS_MAKE_FIFO | unix.LANDLOCK_ACCESS_FS_MAKE_BLOCK |
	unix.LANDLOCK_ACCESS_FS_MAKE_SYM

// Rights Landlock can deny, by the first version of its interface that knows them.
var landlockRights = []struct {
	abi    uintptr // First version of the Landlock interface with these rights.
	fs     uint64  // Rights on files and directories.
	net    uint64  // Rights on TCP ports.
	scoped uint64  // What outside the domain the process may not reach.
}{
	{abi: 1, fs: landlockV1Rights},
	{abi: 2, fs: unix.LANDLOCK_ACCESS_FS_REFER},
	{abi: 3, fs: unix.LANDLOCK_ACCESS_FS_TRUNCATE},
	{abi: 4, net: unix.LANDLOCK_ACCESS_NET_BIND_TCP | unix.LANDLOCK_ACCESS_NET_CONNECT_TCP},
	{abi: 5, fs: unix.LANDLOCK_ACCESS_FS_IOCTL_DEV},
	{abi: 6, scoped: unix.LANDLOCK_SCOPE_ABSTRACT_UNIX_SOCKET | unix.LANDLOCK_SCOPE_SIGNAL},
}

// Description of errors from [restrictAccess].
const descRestrict = "failed to restrict what cruxw can reach"

// Denies every thread of cruxw, with Landlock, every right the kernel knows
// except reading [procDir].
//
// cruxw then can create no file anywhere, so it leaves nothing behind for the
// next companion that gets its user ID. Fails with [errUnsupportedLandlock]
// when the kernel has no Landlock. no_new_privs must be set first.
func restrictAccess() error {
	abi, err := landlockABI()
	if err != nil {
		return err
	}
	ruleset, err := createRuleset(rulesetFor(abi))
	if err != nil {
		return err
	}
	defer unix.Close(ruleset)
	if err := allowProc(ruleset); err != nil {
		return err
	}
	return restrictAllThreads(ruleset)
}

// Returns the version of the kernel's Landlock interface.
func landlockABI() (uintptr, error) {
	abi, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, unix.LANDLOCK_CREATE_RULESET_VERSION)
	if errno != 0 {
		return 0, crex.From(crex.Explain(errno)).
			Is(errUnsupportedLandlock).
			Description(descRestrict).
			Recovery("Run cruxd on Linux 5.13 or later, with landlock in the list of security modules the kernel enables.").
			Blame(crex.BlameSystem).
			Err()
	}
	return abi, nil
}

// Returns the ruleset that handles every right of [landlockRights] that
// version abi of the Landlock interface knows.
func rulesetFor(abi uintptr) unix.LandlockRulesetAttr {
	var attr unix.LandlockRulesetAttr
	for _, r := range landlockRights {
		if r.abi <= abi {
			attr.Handled_access_fs |= r.fs
			attr.Handled_access_net |= r.net
			attr.Scoped |= r.scoped
		}
	}
	return attr
}

// Creates a Landlock ruleset that handles the rights of attr, and returns its
// file descriptor.
//
// A kernel with an older interface accepts attr, since the fields it does not
// know are zero.
func createRuleset(attr unix.LandlockRulesetAttr) (int, error) {
	fd, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, uintptr(unsafe.Pointer(&attr)), unsafe.Sizeof(attr), 0)
	if errno != 0 {
		return 0, crex.From(crex.Explain(errno)).
			Description(descRestrict).
			Reason("the Landlock ruleset could not be created").
			Err()
	}
	return int(fd), nil
}

// Adds to ruleset the rule that allows [procRights] below [procDir].
func allowProc(ruleset int) error {
	dir, err := os.OpenFile(procDir, unix.O_PATH|unix.O_CLOEXEC, 0)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descRestrict).
			Reason("%s could not be opened", crex.Safe(procDir)).
			Err()
	}
	defer dir.Close()
	rule := unix.LandlockPathBeneathAttr{
		Allowed_access: procRights,
		Parent_fd:      int32(dir.Fd()),
	}
	_, _, errno := unix.Syscall6(unix.SYS_LANDLOCK_ADD_RULE, uintptr(ruleset), unix.LANDLOCK_RULE_PATH_BENEATH, uintptr(unsafe.Pointer(&rule)), 0, 0, 0)
	if errno != 0 {
		return crex.From(crex.Explain(errno)).
			Description(descRestrict).
			Reason("the rule for %s could not be added", crex.Safe(procDir)).
			Err()
	}
	return nil
}

// Restricts every thread of cruxw to ruleset.
func restrictAllThreads(ruleset int) error {
	_, _, errno := syscall.AllThreadsSyscall(unix.SYS_LANDLOCK_RESTRICT_SELF, uintptr(ruleset), 0, 0)
	if errno == syscall.ENOTSUP {
		return cgoError(errno, descRestrict)
	}
	if errno != 0 {
		return crex.From(crex.Explain(errno)).
			Description(descRestrict).
			Reason("the threads of cruxw could not be restricted").
			Err()
	}
	return nil
}

// Sets no_new_privs on every thread of cruxw, so no program it runs can gain
// privileges, even from file capabilities or the set-user-ID bit.
func setNoNewPrivs() error {
	_, _, errno := syscall.AllThreadsSyscall6(unix.SYS_PRCTL, unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0, 0)
	if errno == syscall.ENOTSUP {
		return cgoError(errno, descConfine)
	}
	if errno != 0 {
		return crex.From(crex.Explain(errno)).
			Description(descConfine).
			Reason("no_new_privs could not be set").
			Err()
	}
	return nil
}

// Returns the error of a call on every thread that Go refused with errno,
// which it does only in a program built with cgo.
func cgoError(errno syscall.Errno, description string) error {
	return crex.From(crex.Explain(errno)).
		Description(description).
		Reason("cruxw is built with cgo, so its threads cannot be confined together").
		Blame(crex.BlameDeveloper).
		Err()
}
