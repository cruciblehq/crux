//go:build linux

package main

import (
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/crex"
)

// Byte offsets of fields in struct seccomp_data, which the kernel passes the
// filter for each syscall.
const (
	seccompNrOffset   = 0  // The syscall's number.
	seccompArchOffset = 4  // The architecture the call was made for.
	seccompArg0Offset = 16 // The first argument's low 32 bits.
)

// Flags of clone that create a namespace, which cruxw never asks for.
const cloneNamespaceFlags = unix.CLONE_NEWNS | unix.CLONE_NEWCGROUP | unix.CLONE_NEWUTS | unix.CLONE_NEWIPC | unix.CLONE_NEWUSER | unix.CLONE_NEWPID | unix.CLONE_NEWNET

// Syscalls cruxw makes once it is confined.
//
// They are those of the Go runtime, and those that serve the socket, read its
// peers' cgroups, talk to cruxd over the control connection, and write to
// journald. clone is not listed, since [companionFilter] allows it only to
// create a thread without namespace flags.
var companionSyscalls = append([]uint32{
	unix.SYS_ACCEPT4, unix.SYS_CLOCK_GETTIME, unix.SYS_CLOCK_NANOSLEEP,
	unix.SYS_CLOSE, unix.SYS_EPOLL_CREATE1, unix.SYS_EPOLL_CTL, unix.SYS_EPOLL_PWAIT,
	unix.SYS_EVENTFD2, unix.SYS_EXIT, unix.SYS_EXIT_GROUP, unix.SYS_FCNTL, unix.SYS_FSTAT,
	unix.SYS_FUTEX, unix.SYS_GETEGID, unix.SYS_GETEUID, unix.SYS_GETGID, unix.SYS_GETPEERNAME,
	unix.SYS_GETPID, unix.SYS_GETRANDOM, unix.SYS_GETSOCKNAME, unix.SYS_GETSOCKOPT,
	unix.SYS_GETTID, unix.SYS_GETUID, unix.SYS_LSEEK, unix.SYS_MADVISE, unix.SYS_MEMFD_CREATE,
	unix.SYS_MMAP, unix.SYS_MPROTECT, unix.SYS_MUNMAP, unix.SYS_NANOSLEEP, unix.SYS_OPENAT,
	unix.SYS_PIDFD_SEND_SIGNAL, unix.SYS_PIPE2, unix.SYS_PREAD64, unix.SYS_PRLIMIT64,
	unix.SYS_READ, unix.SYS_READLINKAT, unix.SYS_RECVFROM, unix.SYS_RECVMSG,
	unix.SYS_RT_SIGACTION, unix.SYS_RT_SIGPROCMASK, unix.SYS_RT_SIGRETURN,
	unix.SYS_SCHED_GETAFFINITY, unix.SYS_SCHED_YIELD, unix.SYS_SENDMSG, unix.SYS_SENDTO,
	unix.SYS_SETSOCKOPT, unix.SYS_SHUTDOWN, unix.SYS_SIGALTSTACK, unix.SYS_TGKILL,
	unix.SYS_WRITE,
}, architectureSyscalls...)

// Restricts cruxw to [companionSyscalls], on every one of its threads.
//
// Every other call is answered "not implemented", and a call of another
// architecture kills cruxw. The filter can never be removed, and every
// program cruxw would run keeps it. Needs no_new_privs.
func restrictOtherSyscalls() error {
	filter := companionFilter()
	prog := unix.SockFprog{
		Len:    uint16(len(filter)),
		Filter: &filter[0],
	}
	_, _, errno := unix.Syscall(unix.SYS_SECCOMP, unix.SECCOMP_SET_MODE_FILTER, unix.SECCOMP_FILTER_FLAG_TSYNC, uintptr(unsafe.Pointer(&prog)))
	if errno != 0 {
		return crex.From(crex.Explain(errno)).
			Description(descConfine).
			Reason("cruxw's syscalls filter could not be installed").
			Err()
	}
	return nil
}

// Returns the filter [restrictOtherSyscalls] installs.
//
// A seccomp filter is a program in classic BPF, a small language the kernel
// runs on each syscall. Its instructions load a field of seccomp_data,
// compare it and jump ahead, and end by returning the call's fate. The
// helpers below ([load], [jumpIfEqual], [jumpIfAnySet], [ret]) each build
// one instruction. clone is allowed only with CLONE_THREAD, which the Go
// runtime always sets, so cruxw can make threads but never a process.
func companionFilter() []unix.SockFilter {
	notImplemented := uint32(unix.SECCOMP_RET_ERRNO) | uint32(unix.ENOSYS)
	filter := []unix.SockFilter{
		load(seccompArchOffset),
		jumpIfEqual(auditArch, 1, 0),
		ret(unix.SECCOMP_RET_KILL_PROCESS),
		load(seccompNrOffset),
	}
	for _, nr := range companionSyscalls {
		filter = append(filter, jumpIfEqual(nr, 0, 1), ret(unix.SECCOMP_RET_ALLOW))
	}
	return append(filter,
		jumpIfEqual(unix.SYS_CLONE, 0, 4),
		load(seccompArg0Offset),
		jumpIfAnySet(cloneNamespaceFlags, 2, 0),
		jumpIfAnySet(unix.CLONE_THREAD, 0, 1),
		ret(unix.SECCOMP_RET_ALLOW),
		ret(notImplemented),
	)
}

// Returns a seccomp filter instruction that loads the 32 bits at offset in
// seccomp_data, for the next instructions to compare.
func load(offset uint32) unix.SockFilter {
	return unix.SockFilter{
		Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS,
		K:    offset,
	}
}

// Returns a filter instruction that skips the next jt instructions when the
// loaded value equals k, and the next jf otherwise.
func jumpIfEqual(k uint32, jt, jf uint8) unix.SockFilter {
	return unix.SockFilter{
		Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K,
		Jt:   jt,
		Jf:   jf,
		K:    k,
	}
}

// Returns a filter instruction that skips the next jt instructions when the
// loaded value has any bit of k set, and the next jf otherwise.
func jumpIfAnySet(k uint32, jt, jf uint8) unix.SockFilter {
	return unix.SockFilter{
		Code: unix.BPF_JMP | unix.BPF_JSET | unix.BPF_K,
		Jt:   jt,
		Jf:   jf,
		K:    k,
	}
}

// Returns a filter instruction that ends the filter, with action as the
// call's fate (allow it, fail it with an error, or kill the process).
func ret(action uint32) unix.SockFilter {
	return unix.SockFilter{
		Code: unix.BPF_RET | unix.BPF_K,
		K:    action,
	}
}
