package supervisor

import (
	"syscall"
	"testing"
)

func TestCompanionAttr(t *testing.T) {
	attr := companionAttr(70000)
	c := attr.Credential
	if c == nil || c.Uid != 70000 || c.Gid != 70000 || c.Groups == nil || len(c.Groups) != 0 || c.NoSetGroups {
		t.Errorf("Credential = %+v, want user and group 70000 with no supplementary groups", c)
	}
	if attr.Cloneflags&syscall.CLONE_NEWNET == 0 {
		t.Error("Cloneflags has no CLONE_NEWNET, want a network namespace of its own")
	}
	if attr.Cloneflags&syscall.CLONE_NEWIPC == 0 {
		t.Error("Cloneflags has no CLONE_NEWIPC, want an IPC namespace of its own")
	}
	if attr.Cloneflags&syscall.CLONE_NEWUTS == 0 {
		t.Error("Cloneflags has no CLONE_NEWUTS, want a UTS namespace of its own")
	}
	if attr.Cloneflags&(syscall.CLONE_NEWCGROUP|syscall.CLONE_NEWPID|syscall.CLONE_NEWNS) != 0 {
		t.Error("Cloneflags creates a cgroup, PID, or mount namespace, want the agent's kept")
	}
}
