package main

import "golang.org/x/sys/unix"

// Architecture seccomp reports for cruxw's own syscalls.
const auditArch = unix.AUDIT_ARCH_AARCH64

// Syscalls of this architecture only that cruxw makes once confined.
var architectureSyscalls []uint32
