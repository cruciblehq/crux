package main

import "golang.org/x/sys/unix"

// Architecture seccomp reports for cruxw's own syscalls.
const auditArch = unix.AUDIT_ARCH_X86_64

// Syscalls of this architecture only that cruxw makes once confined.
var architectureSyscalls = []uint32{
	unix.SYS_EPOLL_WAIT, // Waiting on the network poller where the runtime does not use epoll_pwait.
	unix.SYS_ARCH_PRCTL, // Setting a new thread's thread local storage.
}
