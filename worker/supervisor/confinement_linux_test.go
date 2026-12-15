package supervisor

import (
	"syscall"
	"testing"
)

func TestServerAttr(t *testing.T) {
	attr := serverAttr(70000)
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
	if attr.Cloneflags&syscall.CLONE_NEWCGROUP != 0 {
		t.Error("Cloneflags has CLONE_NEWCGROUP, want the agent's cgroup namespace kept")
	}
}
