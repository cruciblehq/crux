package containerd

import (
	"runtime"
	"slices"

	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/crex"
)

// Linux's ENOSYS, the error a refused system call returns, so programs that
// probe for a newer call fall back to an older one.
const errnoNotImplemented uint = 38

// Linux's EPROTONOSUPPORT, the error a refused netlink protocol returns, as
// from a kernel without it. Programs that use the kernel's audit log, such
// as useradd, carry on without it on this error, and abort on others.
const errnoProtocolNotSupported uint = 93

// Positions of the arguments [conditionalSystemCalls] checks.
const (
	cloneFlagsArg     uint = 0 // clone's flags.
	socketFamilyArg   uint = 0 // socket's family.
	socketProtocolArg uint = 2 // socket's protocol.
	personalityArg    uint = 0 // personality's persona.
)

// Flags of clone that create a mount, cgroup, UTS, IPC, user, PID, or network
// namespace, with Linux's values.
const cloneNamespaceFlags uint64 = 0x00020000 | 0x02000000 | 0x04000000 | 0x08000000 | 0x10000000 | 0x20000000 | 0x40000000

// Socket families a container may create sockets of, with Linux's values.
const (
	familyUnix    uint64 = 1  // AF_UNIX, sockets on the instance's file system or in the abstract namespace.
	familyInet    uint64 = 2  // AF_INET, IPv4.
	familyInet6   uint64 = 10 // AF_INET6, IPv6.
	familyNetlink uint64 = 16 // AF_NETLINK, messages with the kernel, only of [netlinkRoute].
)

// Netlink protocol that reads and changes the network namespace's interfaces,
// addresses, and routes, with Linux's value. C libraries read it to resolve
// names; changing anything takes a capability no container holds.
const netlinkRoute uint64 = 0

// Values of personality a container may pass, with Linux's values.
const (
	personalityLinux uint64 = 0x0        // PER_LINUX, the default.
	personalityQuery uint64 = 0xffffffff // Reads the personality without changing it.
)

// System calls of 64-bit Linux that every container may make.
//
// The list starts from containerd's default profile, with the calls of 32-bit
// compatibility removed, since a container may only make the calls of the
// instance's own architecture, and with ptrace, process_vm_readv, modify_ldt,
// process_vm_writev, and remap_file_pages removed. chroot is added, which the
// kernel still allows only with CAP_SYS_CHROOT. It holds no call that creates
// a namespace, mounts, loads BPF programs, uses io_uring, reaches the kernel's
// keyrings, traces other processes, or changes the instance. Some names exist
// on one architecture only, such as open, which arm64 lacks; runc skips the
// names the instance's architecture does not have. personality, clone, and
// socket are allowed only with the arguments [conditionalSystemCalls] allows.
var ordinarySystemCalls = []string{
	"accept", "accept4", "access", "adjtimex", "alarm",
	"bind", "brk",
	"cachestat", "capget", "capset", "chdir", "chmod", "chown", "chroot",
	"clock_adjtime", "clock_getres", "clock_gettime", "clock_nanosleep",
	"close", "close_range", "connect", "copy_file_range", "creat",
	"dup", "dup2", "dup3",
	"epoll_create", "epoll_create1", "epoll_ctl", "epoll_pwait", "epoll_pwait2", "epoll_wait",
	"eventfd", "eventfd2", "execve", "execveat", "exit", "exit_group",
	"faccessat", "faccessat2", "fadvise64", "fallocate", "fanotify_mark",
	"fchdir", "fchmod", "fchmodat", "fchmodat2", "fchown", "fchownat", "fcntl",
	"fdatasync", "fgetxattr", "flistxattr", "flock", "fork", "fremovexattr",
	"fsetxattr", "fstat", "fstatfs", "fsync", "ftruncate",
	"futex", "futex_requeue", "futex_wait", "futex_waitv", "futex_wake", "futimesat",
	"getcpu", "getcwd", "getdents", "getdents64", "getegid", "geteuid", "getgid",
	"getgroups", "getitimer", "getpeername", "getpgid", "getpgrp", "getpid",
	"getppid", "getpriority", "getrandom", "getresgid", "getresuid", "getrlimit",
	"get_robust_list", "getrusage", "getsid", "getsockname", "getsockopt",
	"gettid", "gettimeofday", "getuid", "getxattr",
	"inotify_add_watch", "inotify_init", "inotify_init1", "inotify_rm_watch",
	"io_cancel", "ioctl", "io_destroy", "io_getevents", "io_pgetevents",
	"ioprio_get", "ioprio_set", "io_setup", "io_submit",
	"kill",
	"landlock_add_rule", "landlock_create_ruleset", "landlock_restrict_self",
	"lchown", "lgetxattr", "link", "linkat", "listen", "listxattr", "llistxattr",
	"lremovexattr", "lseek", "lsetxattr", "lstat",
	"madvise", "map_shadow_stack", "membarrier", "memfd_create", "memfd_secret",
	"mincore", "mkdir", "mkdirat", "mknod", "mknodat", "mlock", "mlock2", "mlockall",
	"mmap", "mprotect", "mq_getsetattr", "mq_notify", "mq_open", "mq_timedreceive",
	"mq_timedsend", "mq_unlink", "mremap", "msgctl", "msgget", "msgrcv", "msgsnd",
	"msync", "munlock", "munlockall", "munmap",
	"name_to_handle_at", "nanosleep", "newfstatat",
	"open", "openat", "openat2",
	"pause", "pidfd_open", "pidfd_send_signal", "pipe", "pipe2",
	"pkey_alloc", "pkey_free", "pkey_mprotect", "poll", "ppoll", "prctl",
	"pread64", "preadv", "preadv2", "prlimit64", "process_mrelease", "pselect6",
	"pwrite64", "pwritev", "pwritev2",
	"read", "readahead", "readlink", "readlinkat", "readv", "recvfrom", "recvmmsg",
	"recvmsg", "removexattr", "rename", "renameat", "renameat2", "restart_syscall",
	"rmdir", "rseq", "rt_sigaction", "rt_sigpending", "rt_sigprocmask",
	"rt_sigqueueinfo", "rt_sigreturn", "rt_sigsuspend", "rt_sigtimedwait",
	"rt_tgsigqueueinfo",
	"sched_getaffinity", "sched_getattr", "sched_getparam", "sched_get_priority_max",
	"sched_get_priority_min", "sched_getscheduler", "sched_rr_get_interval",
	"sched_setaffinity", "sched_setattr", "sched_setparam", "sched_setscheduler",
	"sched_yield", "seccomp", "select", "semctl", "semget", "semop", "semtimedop",
	"sendfile", "sendmmsg", "sendmsg", "sendto", "setfsgid", "setfsuid", "setgid",
	"setgroups", "setitimer", "setpgid", "setpriority", "setregid", "setresgid",
	"setresuid", "setreuid", "setrlimit", "set_robust_list", "setsid", "setsockopt",
	"set_tid_address", "setuid", "setxattr", "shmat", "shmctl", "shmdt", "shmget",
	"shutdown", "sigaltstack", "signalfd", "signalfd4", "socketpair", "splice",
	"stat", "statfs", "statx", "symlink", "symlinkat", "sync", "sync_file_range",
	"syncfs", "sysinfo",
	"tee", "tgkill", "time", "timer_create", "timer_delete", "timer_getoverrun",
	"timer_gettime", "timer_settime", "timerfd_create", "timerfd_gettime",
	"timerfd_settime", "times", "tkill", "truncate",
	"umask", "uname", "unlink", "unlinkat", "utime", "utimensat", "utimes",
	"vfork", "vmsplice",
	"wait4", "waitid", "write", "writev",
}

// System calls a container may make with some arguments only. Each entry
// applies to its call when every condition holds; a call with several entries
// is allowed when one of them allows it. A netlink socket of another protocol
// than [netlinkRoute] is refused as by a kernel without that protocol.
var conditionalSystemCalls = []specs.LinuxSyscall{
	allowWhen("clone", argMasked(cloneFlagsArg, cloneNamespaceFlags, 0)),
	allowWhen("socket", argIs(socketFamilyArg, familyUnix)),
	allowWhen("socket", argIs(socketFamilyArg, familyInet)),
	allowWhen("socket", argIs(socketFamilyArg, familyInet6)),
	allowWhen("socket", argIs(socketFamilyArg, familyNetlink), argIs(socketProtocolArg, netlinkRoute)),
	refuseWhen("socket", errnoProtocolNotSupported, argIs(socketFamilyArg, familyNetlink), argIsNot(socketProtocolArg, netlinkRoute)),
	allowWhen("personality", argIs(personalityArg, personalityLinux)),
	allowWhen("personality", argIs(personalityArg, personalityQuery)),
}

// Returns the rule that allows the system call name when every condition in
// args holds.
func allowWhen(name string, args ...specs.LinuxSeccompArg) specs.LinuxSyscall {
	return specs.LinuxSyscall{
		Names:  []string{name},
		Action: specs.ActAllow,
		Args:   args,
	}
}

// Returns the rule that answers the system call name with errno when every
// condition in args holds.
func refuseWhen(name string, errno uint, args ...specs.LinuxSeccompArg) specs.LinuxSyscall {
	return specs.LinuxSyscall{
		Names:    []string{name},
		Action:   specs.ActErrno,
		ErrnoRet: &errno,
		Args:     args,
	}
}

// Returns the condition that the argument at index equals value.
func argIs(index uint, value uint64) specs.LinuxSeccompArg {
	return specs.LinuxSeccompArg{
		Index: index,
		Value: value,
		Op:    specs.OpEqualTo,
	}
}

// Returns the condition that the argument at index differs from value.
func argIsNot(index uint, value uint64) specs.LinuxSeccompArg {
	return specs.LinuxSeccompArg{
		Index: index,
		Value: value,
		Op:    specs.OpNotEqual,
	}
}

// Returns the condition that the bits of mask in the argument at index equal value.
func argMasked(index uint, mask, value uint64) specs.LinuxSeccompArg {
	return specs.LinuxSeccompArg{
		Index:    index,
		Value:    mask,
		ValueTwo: value,
		Op:       specs.OpMaskedEqual,
	}
}

// System calls that exist on one architecture only, which every container of
// that architecture may make.
var architectureSystemCalls = map[string][]string{
	"amd64": {"arch_prctl"}, // Sets the thread's registers that C libraries keep thread data in.
	"arm64": nil,
}

// Seccomp architectures of the instances cruxd runs on, by Go architecture.
var seccompArchitectures = map[string]specs.Arch{
	"amd64": specs.ArchX86_64,
	"arm64": specs.ArchAARCH64,
}

// Returns the seccomp filter that allows [conditionalSystemCalls], goarch's
// calls in [architectureSystemCalls], and [ordinarySystemCalls], and answers
// every other call with [errnoNotImplemented].
//
// The filter names only goarch's own architecture, so the calls of any other,
// such as those of 32-bit compatibility, are refused. Fails with [ErrContainer]
// when goarch is not an architecture cruxd runs on.
func ordinarySeccompFilter(goarch string) (*specs.LinuxSeccomp, error) {
	arch, ok := seccompArchitectures[goarch]
	if !ok {
		return nil, crex.Fail(ErrContainer).
			Reason("the architecture %s has no list of the system calls containers may make", crex.Safe(goarch)).
			Blame(crex.BlameSystem).
			Err()
	}
	names := slices.Concat(ordinarySystemCalls, architectureSystemCalls[goarch])
	syscalls := slices.Concat([]specs.LinuxSyscall{{Names: names, Action: specs.ActAllow}}, conditionalSystemCalls)
	errno := errnoNotImplemented
	return &specs.LinuxSeccomp{
		DefaultAction:   specs.ActErrno,
		DefaultErrnoRet: &errno,
		Architectures:   []specs.Arch{arch},
		Syscalls:        syscalls,
	}, nil
}

// Returns [ordinarySeccompFilter] for the architecture cruxd runs on.
func instanceSeccompFilter() (*specs.LinuxSeccomp, error) {
	return ordinarySeccompFilter(runtime.GOARCH)
}
