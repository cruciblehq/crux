package main

import (
	"errors"
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

func TestHoldsCapability(t *testing.T) {
	held, err := holdsCapability()
	if err != nil {
		t.Fatalf("holdsCapability() = %v, want nil", err)
	}
	if os.Geteuid() == 0 && !held {
		t.Error("holdsCapability() = false as root, want true")
	}
}

func TestConfine(t *testing.T) {
	held, err := holdsCapability()
	if err != nil {
		t.Fatal(err)
	}
	privileged := held || os.Getuid() == 0 || os.Geteuid() == 0 || os.Getgid() == 0 || os.Getegid() == 0

	err = confine()
	if privileged && !errors.Is(err, errPrivileged) {
		t.Errorf("confine() = %v, want %v", err, errPrivileged)
	}
	if !privileged && err != nil {
		t.Errorf("confine() = %v, want nil", err)
	}
	set, err := unix.PrctlRetInt(unix.PR_GET_NO_NEW_PRIVS, 0, 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if set != 1 {
		t.Errorf("no_new_privs = %d, want 1", set)
	}
}
