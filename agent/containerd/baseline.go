package containerd

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"strconv"
	"strings"

	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/crex"
)

// Every container's hostname.
const baselineHostname = "localhost"

// OOM score adjustment that makes the kernel kill a container's processes
// first when the instance runs out of memory.
const oomScoreKillFirst = 1000

// Propagation of the container's root mount: none of the instance's mount
// events reaches the container, and none leaves it.
const rootfsPrivate = "rprivate"

// Umask that gives files the main process creates no permission at all.
const umaskNone uint32 = 0o777

// Files where the kernel gives the user and group IDs it shows for an ID
// that maps to none, and the value it uses when they cannot be read.
const (
	overflowUIDFile  = "/proc/sys/kernel/overflowuid"
	overflowGIDFile  = "/proc/sys/kernel/overflowgid"
	kernelOverflowID = 65534
)

// Directory where the kernel lists the instance's huge page sizes, one
// subdirectory each, named with [hugepagesPrefix], the size in kB, and
// [hugepagesSuffix].
const (
	hugepagesDir    = "/sys/kernel/mm/hugepages"
	hugepagesPrefix = "hugepages-"
	hugepagesSuffix = "kB"
)

// Every resource limit of a process, each at 0 in the baseline.
var baselineRlimitTypes = []string{
	"RLIMIT_AS",
	"RLIMIT_CORE",
	"RLIMIT_CPU",
	"RLIMIT_DATA",
	"RLIMIT_FSIZE",
	"RLIMIT_LOCKS",
	"RLIMIT_MEMLOCK",
	"RLIMIT_MSGQUEUE",
	"RLIMIT_NICE",
	"RLIMIT_NOFILE",
	"RLIMIT_NPROC",
	"RLIMIT_RSS",
	"RLIMIT_RTPRIO",
	"RLIMIT_RTTIME",
	"RLIMIT_SIGPENDING",
	"RLIMIT_STACK",
}

// Every namespace type the kernel has, each new in the baseline.
var baselineNamespaceTypes = []specs.LinuxNamespaceType{
	specs.PIDNamespace,
	specs.IPCNamespace,
	specs.UTSNamespace,
	specs.MountNamespace,
	specs.CgroupNamespace,
	specs.NetworkNamespace,
	specs.TimeNamespace,
	specs.UserNamespace,
}

// The baseline's cgroup files and the value each holds: no memory, swap,
// or tasks, the smallest CPU quota on one CPU and memory node at idle
// priority, the lowest disk weight at idle class, and the whole cgroup
// killed when it runs out of memory.
var baselineCgroupFiles = map[string]string{
	"memory.max":       "0",
	"memory.high":      "0",
	"memory.swap.max":  "0",
	"memory.zswap.max": "0",
	"memory.oom.group": "1",
	"pids.max":         "0",
	"cpu.max":          "1000 1000000",
	"cpu.max.burst":    "0",
	"cpu.idle":         "1",
	"cpu.uclamp.max":   "0",
	"cpuset.cpus":      "0",
	"cpuset.mems":      "0",
	"io.weight":        "default 1",
	"io.prio.class":    "idle",
}

// Kernel settings of the container's IPC namespace that allow no System V
// shared memory, message queue, or semaphore, and no POSIX message queue.
var baselineSysctls = map[string]string{
	"kernel.shmmax":        "0",
	"kernel.shmall":        "0",
	"kernel.shmmni":        "0",
	"kernel.msgmax":        "0",
	"kernel.msgmnb":        "0",
	"kernel.msgmni":        "0",
	"kernel.sem":           "0 0 0 0",
	"fs.mqueue.queues_max": "0",
}

// Sets the specification every container starts from, which allows nothing,
// so that a container cannot even start. The container's profile ([profile])
// relaxes it.
func withNothingAllowed() oci.SpecOpts {
	return oci.Compose(
		withEmptySpec(),
		withAnonymousHostname(),
		withReadOnlyRoot(),
		withPrivateRootPropagation(),
		withOverflowUser(),
		withPermissionlessUmask(),
		withNoCapabilities(),
		withNoNewPrivileges(),
		withEveryRlimitAtZero(),
		withIdlePriority(),
		withFirstToKillOnOOM(),
		withNewNamespaces(),
		withSeccompKillingEveryCall(),
		withNoIPCObjects(),
		withNoDevices(),
		withNoHugepages(),
		withMinimalCgroupLimits(),
	)
}

// Replaces the specification with an empty one, with nothing mounted, which
// the other options of [withNothingAllowed] fill in.
func withEmptySpec() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		*s = specs.Spec{
			Version: specs.Version,
			Root: &specs.Root{
				Path: rootfsPath,
			},
			Process: &specs.Process{
				Cwd: "/",
			},
			Linux: &specs.Linux{
				Resources: &specs.LinuxResources{},
			},
		}
		return nil
	}
}

// Sets [baselineHostname], which tells nothing about the instance.
func withAnonymousHostname() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		s.Hostname = baselineHostname
		return nil
	}
}

// Makes the root filesystem read only.
func withReadOnlyRoot() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		s.Root.Readonly = true
		return nil
	}
}

// Keeps every one of the instance's mount events out of the container, and
// every one of the container's in it.
func withPrivateRootPropagation() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		s.Linux.RootfsPropagation = rootfsPrivate
		return nil
	}
}

// Runs the main process as the kernel's overflow user and group, the IDs it
// shows for an ID that maps to none, with no other group.
func withOverflowUser() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		uid, gid, err := overflowUserAndGroup()
		if err != nil {
			return err
		}
		s.Process.User.UID = uid
		s.Process.User.GID = gid
		s.Process.User.AdditionalGids = nil
		return nil
	}
}

// Sets a umask that gives the files the main process creates no permission.
func withPermissionlessUmask() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		umask := umaskNone
		s.Process.User.Umask = &umask
		return nil
	}
}

// Gives the main process no capability in any set.
func withNoCapabilities() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		s.Process.Capabilities = &specs.LinuxCapabilities{}
		return nil
	}
}

// Keeps the main process and its children from gaining privileges, such as
// through set user ID programs or file capabilities.
func withNoNewPrivileges() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		s.Process.NoNewPrivileges = true
		return nil
	}
}

// Sets each of [baselineRlimitTypes] to 0.
func withEveryRlimitAtZero() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		limits := make([]specs.POSIXRlimit, len(baselineRlimitTypes))
		for i, name := range baselineRlimitTypes {
			limits[i] = specs.POSIXRlimit{
				Type: name,
			}
		}
		s.Process.Rlimits = limits
		return nil
	}
}

// Gives the main process the idle CPU scheduling policy and the idle disk
// class, so it runs only when nothing else wants the CPU or the disk.
func withIdlePriority() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		s.Process.Scheduler = &specs.Scheduler{
			Policy: specs.SchedIdle,
		}
		s.Process.IOPriority = &specs.LinuxIOPriority{
			Class: specs.IOPRIO_CLASS_IDLE,
		}
		return nil
	}
}

// Makes the kernel kill the container's processes first when the instance
// runs out of memory.
func withFirstToKillOnOOM() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		score := oomScoreKillFirst
		s.Process.OOMScoreAdj = &score
		return nil
	}
}

// Gives the container a new namespace of each of [baselineNamespaceTypes],
// the user namespace without any ID mapped.
func withNewNamespaces() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		namespaces := make([]specs.LinuxNamespace, len(baselineNamespaceTypes))
		for i, t := range baselineNamespaceTypes {
			namespaces[i] = specs.LinuxNamespace{
				Type: t,
			}
		}
		s.Linux.Namespaces = namespaces
		return nil
	}
}

// Sets a seccomp filter that kills the process at its first syscall.
func withSeccompKillingEveryCall() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		s.Linux.Seccomp = &specs.LinuxSeccomp{
			DefaultAction: specs.ActKillProcess,
		}
		return nil
	}
}

// Sets [baselineSysctls], so the container's IPC namespace allows no IPC object.
func withNoIPCObjects() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		s.Linux.Sysctl = maps.Clone(baselineSysctls)
		return nil
	}
}

// Makes the container's cgroup deny every device.
func withNoDevices() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		s.Linux.Resources.Devices = []specs.LinuxDeviceCgroup{
			{
				Allow:  false,
				Access: "rwm",
			},
		}
		return nil
	}
}

// Makes the container's cgroup allow no huge page of any size the instance has.
func withNoHugepages() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		limits, err := hugepageLimitsAtZero()
		if err != nil {
			return err
		}
		s.Linux.Resources.HugepageLimits = limits
		return nil
	}
}

// Sets [baselineCgroupFiles], the smallest limits the container's cgroup
// files take.
func withMinimalCgroupLimits() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		s.Linux.Resources.Unified = maps.Clone(baselineCgroupFiles)
		return nil
	}
}

// Returns the kernel's overflow user and group IDs.
//
// A system without the files (e.g., not Linux) uses the kernel's default.
func overflowUserAndGroup() (uint32, uint32, error) {
	uid, err := readOverflowID(overflowUIDFile)
	if err != nil {
		return 0, 0, err
	}
	gid, err := readOverflowID(overflowGIDFile)
	if err != nil {
		return 0, 0, err
	}
	return uid, gid, nil
}

// Returns the ID in the kernel file at path, or [kernelOverflowID] when the
// file does not exist.
func readOverflowID(path string) (uint32, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return kernelOverflowID, nil
	}
	if err != nil {
		return 0, crex.Wrapf(ErrContainer, crex.Explain(err), "file %s could not be read", path)
	}
	id, err := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 32)
	if err != nil {
		return 0, crex.Wrapf(ErrContainer, err, "%s does not hold an ID", path)
	}
	return uint32(id), nil
}

// Returns a limit of 0 for each of the instance's huge page sizes.
//
// An instance without huge pages (e.g., not Linux) has no sizes.
func hugepageLimitsAtZero() ([]specs.LinuxHugepageLimit, error) {
	entries, err := os.ReadDir(hugepagesDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, crex.Wrapf(ErrContainer, crex.Explain(err), "directory %s could not be read", hugepagesDir)
	}
	var limits []specs.LinuxHugepageLimit
	for _, e := range entries {
		size, ok := hugepageSize(e.Name())
		if !ok {
			continue
		}
		limits = append(limits, specs.LinuxHugepageLimit{
			Pagesize: size,
		})
	}
	return limits, nil
}

// Returns the size named by name, an entry of [hugepagesDir], as runc names
// it in a cgroup file, such as "2MB" for "hugepages-2048kB".
//
// Returns false when name names no size.
func hugepageSize(name string) (string, bool) {
	kb, ok := strings.CutPrefix(name, hugepagesPrefix)
	if !ok {
		return "", false
	}
	kb, ok = strings.CutSuffix(kb, hugepagesSuffix)
	if !ok {
		return "", false
	}
	n, err := strconv.ParseUint(kb, 10, 64)
	if err != nil || n == 0 {
		return "", false
	}
	switch {
	case n%(1<<20) == 0:
		return fmt.Sprintf("%dGB", n>>20), true
	case n%(1<<10) == 0:
		return fmt.Sprintf("%dMB", n>>10), true
	default:
		return fmt.Sprintf("%dKB", n), true
	}
}
