package containerd

import (
	"runtime"
	"slices"

	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/crex"
)

// Linux's ENOSYS, the error a refused syscall returns, so programs that probe
// for a newer call fall back to an older one.
const errnoNotImplemented uint = 38

// Linux's EPROTONOSUPPORT, the error a refused netlink protocol returns, as
// from a kernel without it. Programs that use the kernel's audit log, such
// as useradd, carry on without it on this error, and abort on others.
const errnoProtocolNotSupported uint = 93

// Positions of the arguments [conditionalSyscalls] checks.
const (
	cloneFlagsArg     uint = 0 // clone's flags.
	socketFamilyArg   uint = 0 // socket's family.
	socketProtocolArg uint = 2 // socket's protocol.
	personalityArg    uint = 0 // personality's persona.
	ioctlRequestArg   uint = 1 // ioctl's request, the command it carries out.
)

// Bits of an ioctl request the kernel reads. Some C libraries pass the request
// sign extended to 64 bits, so only these are compared.
const ioctlRequestBits uint64 = 0xffffffff

// ioctl requests a container may make, with Linux's values, which are the
// same on every architecture cruxd runs on. They read and set terminals and
// pseudo-terminals, read sockets and network interfaces, set file descriptor
// flags, and read, set, and clone files. Requests that inject input into a
// terminal (TIOCSTI), change its line discipline, take the console, or reach
// devices are not among them.
var ordinaryIoctls = []uint64{
	0x5401,     // TCGETS, reads a terminal's settings.
	0x5402,     // TCSETS, sets a terminal's settings.
	0x5403,     // TCSETSW, sets them once output drains.
	0x5404,     // TCSETSF, sets them once output drains, discarding input.
	0x5409,     // TCSBRK, drains output or sends a break.
	0x540A,     // TCXONC, suspends or resumes a terminal.
	0x540B,     // TCFLSH, discards a terminal's queued data.
	0x540E,     // TIOCSCTTY, makes a terminal the controlling one.
	0x540F,     // TIOCGPGRP, reads a terminal's foreground process group.
	0x5410,     // TIOCSPGRP, sets it.
	0x5411,     // TIOCOUTQ, reads the bytes queued for output.
	0x5413,     // TIOCGWINSZ, reads a terminal's size.
	0x5414,     // TIOCSWINSZ, sets it.
	0x541B,     // FIONREAD, reads the bytes ready to read.
	0x5420,     // TIOCPKT, switches a pseudo-terminal to packet mode.
	0x5421,     // FIONBIO, makes a file descriptor nonblocking.
	0x5422,     // TIOCNOTTY, gives up the controlling terminal.
	0x5425,     // TCSBRKP, sends a break of a given length.
	0x5429,     // TIOCGSID, reads a terminal's session.
	0x5441,     // TIOCGPTPEER, opens a pseudo-terminal's other side.
	0x5450,     // FIONCLEX, keeps a file descriptor open when a new program is executed.
	0x5451,     // FIOCLEX, closes a file descriptor when a new program is executed.
	0x5452,     // FIOASYNC, signals a file descriptor's readiness.
	0x5460,     // FIOQSIZE, reads a file's size.
	0x802C542A, // TCGETS2, reads a terminal's settings with any speed.
	0x402C542B, // TCSETS2, sets them.
	0x402C542C, // TCSETSW2, sets them once output drains.
	0x402C542D, // TCSETSF2, sets them once output drains, discarding input.
	0x80045430, // TIOCGPTN, reads a pseudo-terminal's number.
	0x40045431, // TIOCSPTLCK, locks or unlocks a pseudo-terminal.
	0x80045432, // TIOCGDEV, reads a terminal's device number.
	0x80045439, // TIOCGPTLCK, reads whether a pseudo-terminal is locked.
	0x8905,     // SIOCATMARK, reads whether a socket is at its urgent mark.
	0x8910,     // SIOCGIFNAME, reads an interface's name.
	0x8912,     // SIOCGIFCONF, lists the interfaces' addresses.
	0x8913,     // SIOCGIFFLAGS, reads an interface's flags.
	0x8915,     // SIOCGIFADDR, reads an interface's address.
	0x891B,     // SIOCGIFNETMASK, reads an interface's netmask.
	0x8921,     // SIOCGIFMTU, reads an interface's MTU.
	0x8927,     // SIOCGIFHWADDR, reads an interface's hardware address.
	0x8933,     // SIOCGIFINDEX, reads an interface's index.
	0x80086601, // FS_IOC_GETFLAGS, reads a file's attributes.
	0x40086602, // FS_IOC_SETFLAGS, sets them.
	0xC020660B, // FS_IOC_FIEMAP, reads where a file's data is.
	0x40049409, // FICLONE, makes a file share another's data.
	0x4020940D, // FICLONERANGE, makes part of a file share another's data.
	0xC0189436, // FIDEDUPERANGE, makes identical data of two files shared.
}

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

// Syscalls of 64-bit Linux that every container may make.
//
// The list starts from containerd's default profile, with the calls of 32-bit
// compatibility removed, since a container may only make the calls of the
// instance's own architecture, and with ptrace, process_vm_readv, modify_ldt,
// process_vm_writev, and remap_file_pages removed. chroot is added, which the
// kernel still allows only with CAP_SYS_CHROOT. It holds no call that creates
// a namespace, mounts, loads BPF programs, uses io_uring, reaches the kernel's
// keyrings, traces other processes, or changes the instance. Some names exist
// on one architecture only, such as open, which arm64 lacks; runc skips the
// names the instance's architecture does not have. personality, clone, socket,
// and ioctl are allowed only with the arguments [conditionalSyscalls] allows.
var ordinarySyscalls = []string{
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
	"io_cancel", "io_destroy", "io_getevents", "io_pgetevents",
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

// Syscalls a container may make with some arguments only. Each entry applies
// to its call when every condition holds; a call with several entries is
// allowed when one of them allows it. A netlink socket of another protocol
// than [netlinkRoute] is refused as by a kernel without that protocol. ioctl
// is allowed for each of [ordinaryIoctls] ([ioctlRules]).
var conditionalSyscalls = slices.Concat([]specs.LinuxSyscall{
	allowWhen("clone", argMasked(cloneFlagsArg, cloneNamespaceFlags, 0)),
	allowWhen("socket", argIs(socketFamilyArg, familyUnix)),
	allowWhen("socket", argIs(socketFamilyArg, familyInet)),
	allowWhen("socket", argIs(socketFamilyArg, familyInet6)),
	allowWhen("socket", argIs(socketFamilyArg, familyNetlink), argIs(socketProtocolArg, netlinkRoute)),
	refuseWhen("socket", errnoProtocolNotSupported, argIs(socketFamilyArg, familyNetlink), argIsNot(socketProtocolArg, netlinkRoute)),
	allowWhen("personality", argIs(personalityArg, personalityLinux)),
	allowWhen("personality", argIs(personalityArg, personalityQuery)),
}, ioctlRules())

// Returns a rule that allows ioctl for each of [ordinaryIoctls].
//
// Any other request gets the filter's default answer. seccomp cannot answer
// them with an error of their own, since a rule for every ioctl request would
// override these.
func ioctlRules() []specs.LinuxSyscall {
	rules := make([]specs.LinuxSyscall, len(ordinaryIoctls))
	for i, request := range ordinaryIoctls {
		rules[i] = allowWhen("ioctl", argMasked(ioctlRequestArg, ioctlRequestBits, request))
	}
	return rules
}

// Returns the rule that allows the syscall name when every condition in args holds.
func allowWhen(name string, args ...specs.LinuxSeccompArg) specs.LinuxSyscall {
	return specs.LinuxSyscall{
		Names:  []string{name},
		Action: specs.ActAllow,
		Args:   args,
	}
}

// Returns the rule that answers the syscall name with errno when every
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

// Syscalls that exist on one architecture only, which every container of that
// architecture may make.
var architectureSyscalls = map[string][]string{
	"amd64": {"arch_prctl"}, // Sets the thread's registers that C libraries keep thread data in.
	"arm64": nil,
}

// Seccomp architectures of the instances cruxd runs on, by Go architecture.
var seccompArchitectures = map[string]specs.Arch{
	"amd64": specs.ArchX86_64,
	"arm64": specs.ArchAARCH64,
}

// Returns the seccomp filter that allows [conditionalSyscalls], goarch's calls
// in [architectureSyscalls], and [ordinarySyscalls], and answers every other
// call with [errnoNotImplemented].
//
// The filter names only goarch's own architecture, so the calls of any other,
// such as those of 32-bit compatibility, are refused. Fails with [ErrContainer]
// when goarch is not an architecture cruxd runs on.
func ordinarySeccompFilter(goarch string) (*specs.LinuxSeccomp, error) {
	arch, ok := seccompArchitectures[goarch]
	if !ok {
		return nil, crex.Fail(ErrContainer).
			Reason("architecture %s has no list of the syscalls containers may make", crex.Safe(goarch)).
			Blame(crex.BlameSystem).
			Err()
	}
	names := slices.Concat(ordinarySyscalls, architectureSyscalls[goarch])
	syscalls := slices.Concat([]specs.LinuxSyscall{{Names: names, Action: specs.ActAllow}}, conditionalSyscalls)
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
