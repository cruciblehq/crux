//go:build linux

package supervisor

import "syscall"

// Returns how the server with user and group id is started.
//
// Runs as that user and group, with no supplementary groups, so it holds no
// capability. It gets a network namespace of its own with no interface but
// loopback, so it reaches no network, and an IPC namespace of its own, so the
// IPC objects it makes go with it when it exits. It keeps the cgroup namespace
// of the agent, since it reads the cgroups of its peers as paths from the root
// of the hierarchy.
func serverAttr(id uint32) *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		Credential: &syscall.Credential{
			Uid:    id,
			Gid:    id,
			Groups: []uint32{},
		},
		Cloneflags: syscall.CLONE_NEWNET | syscall.CLONE_NEWIPC,
	}
}
