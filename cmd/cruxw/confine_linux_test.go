package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Names the check that a child process of the test runs in place of the tests.
const childEnv = "CRUXW_TEST_CHILD"

var children = map[string]func() string{
	"confine":  confinedChild,
	"restrict": restrictedChild,
	"seccomp":  filteredChild,
}

func TestMain(m *testing.M) {
	if child, ok := children[os.Getenv(childEnv)]; ok {
		if failure := child(); failure != "" {
			fmt.Fprintln(os.Stderr, failure)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// Confining the test process would confine every later test, so each check runs in a process of its own.
func runChild(t *testing.T, name string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), fmt.Sprintf("%s=%s", childEnv, name))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%s: %v: %s", name, err, out)
	}
}

func privileged() (bool, error) {
	held, err := holdsCapability()
	if err != nil {
		return false, err
	}
	return held || os.Getuid() == 0 || os.Geteuid() == 0 || os.Getgid() == 0 || os.Getegid() == 0, nil
}

func confinedChild() string {
	root, err := privileged()
	if err != nil {
		return err.Error()
	}
	err = confine()
	if root && !errors.Is(err, errPrivileged) {
		return fmt.Sprintf("confine() = %v, want %v", err, errPrivileged)
	}
	if !root && err != nil {
		return fmt.Sprintf("confine() = %v, want nil", err)
	}
	// prctl is refused once cruxw is confined, so the flag is read from /proc.
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return err.Error()
	}
	if !strings.Contains(string(status), "NoNewPrivs:\t1\n") {
		return "no_new_privs is not set"
	}
	return ""
}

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
	if _, err := landlockABI(); err != nil {
		t.Skip("the kernel has no Landlock")
	}
	runChild(t, "confine")
}
