//go:build linux

package main

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

func filteredChild() string {
	if err := setNoNewPrivs(); err != nil {
		return err.Error()
	}
	if err := restrictOtherSyscalls(); err != nil {
		return err.Error()
	}
	if os.Getpid() <= 0 {
		return "getpid failed under the filter"
	}
	if err := unix.Unshare(unix.CLONE_NEWUSER); !errors.Is(err, unix.ENOSYS) {
		return fmt.Sprintf("unshare() = %v, want %v", err, unix.ENOSYS)
	}
	if err := unix.Mkdirat(unix.AT_FDCWD, "x", 0o700); !errors.Is(err, unix.ENOSYS) {
		return fmt.Sprintf("mkdirat() = %v, want %v", err, unix.ENOSYS)
	}
	done := make(chan struct{})
	go func() { close(done) }()
	<-done
	return ""
}

func TestRestrictOtherSyscalls(t *testing.T) {
	runChild(t, "seccomp")
}

func TestServerFilterChecksArchitectureFirst(t *testing.T) {
	f := serverFilter()
	if f[0] != load(seccompArchOffset) || f[1] != jumpIfEqual(auditArch, 1, 0) || f[2] != ret(unix.SECCOMP_RET_KILL_PROCESS) {
		t.Errorf("filter starts %+v, want a check of the architecture", f[:3])
	}
}

func TestServerFilterAllowsEachCall(t *testing.T) {
	f := serverFilter()
	for _, nr := range serverSyscalls {
		found := false
		for i := range len(f) - 1 {
			if f[i] == jumpIfEqual(nr, 0, 1) && f[i+1] == ret(unix.SECCOMP_RET_ALLOW) {
				found = true
			}
		}
		if !found {
			t.Errorf("syscall %d is not allowed", nr)
		}
	}
}

func TestServerFilterRefusesNamespaces(t *testing.T) {
	f := serverFilter()
	if f[len(f)-4] != jumpIfAnySet(cloneNamespaceFlags, 1, 0) {
		t.Errorf("clone check = %+v, want the namespace flags refused", f[len(f)-4])
	}
}
