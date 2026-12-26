package containerd

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/agent/containerd/netns"
	"github.com/cruciblehq/crux/crex"
)

// Umask of the main process: files it creates are writable only by its user,
// as the tools that write images expect.
const relaxedUmask uint32 = 0o022

// User the main process runs as when its image names none.
const imageDefaultUser = "0"

// Setting of a network namespace, given as a path below /proc/sys, that holds
// the lowest port that takes privilege to listen on, and the value of it that
// lets processes listen on every port.
const (
	unprivilegedPortStart = "net/ipv4/ip_unprivileged_port_start"
	everyPortUnprivileged = "0"
)

// Resource limits a process cannot start or run without, lifted to those of
// containerd: address space, CPU time, data, file size, open files, processes,
// pending signals, and stack.
var relaxedRlimitTypes = []string{
	"RLIMIT_AS",
	"RLIMIT_CPU",
	"RLIMIT_DATA",
	"RLIMIT_FSIZE",
	"RLIMIT_NOFILE",
	"RLIMIT_NPROC",
	"RLIMIT_SIGPENDING",
	"RLIMIT_STACK",
}

// Cgroup files a container cannot start or run without, lifted to no limit:
// memory, tasks, the CPU quota, and the CPUs and memory nodes.
var relaxedCgroupFiles = []string{
	"memory.max",
	"memory.high",
	"pids.max",
	"cpu.max",
	"cpuset.cpus",
	"cpuset.mems",
}

// Directory of the kernel's process information, on the instance and in the
// container.
const procDir = "/proc"

// Entries below [procDir] a container can reach, because runc reads them
// inside the container after it masks every other entry.
var procKept = []string{
	"sys/kernel/cap_last_cap", // The highest capability, so runc can drop every capability.
}

// Mount of /proc, writable so runc can write the container's settings below
// /proc/sys, which it does through this mount in a user namespace. runc makes
// it read only afterwards ([withMaskedProc]).
var procMount = specs.Mount{
	Destination: procDir,
	Type:        "proc",
	Source:      "proc",
	Options:     []string{"nosuid", "noexec", "nodev"},
}

// Relaxes the baseline for every container, with the user of img.
//
// Each relaxation lifts something a container cannot run without, because
// nothing expresses yet what each container needs. Each goes away when the
// mechanism that expresses it exists, as the composition plan plans.
func withRelaxationsToRun(img containerd.Image) oci.SpecOpts {
	return oci.Compose(
		withSeccompAllowingOrdinaryCalls(),
		withMaskedProc(),
		withImageUser(img),
		withReadableNewFiles(),
		withoutQuotaRlimits(),
		withoutCgroupQuotas(),
	)
}

// Replaces the seccomp filter that kills at the first syscall with one that
// allows the calls ordinary programs make ([ordinarySeccompFilter]), since no
// list of the syscalls each container needs exists.
func withSeccompAllowingOrdinaryCalls() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		filter, err := instanceSeccompFilter()
		if err != nil {
			return err
		}
		s.Linux.Seccomp = filter
		return nil
	}
}

// Mounts /proc, made read only once runc has written the container's settings,
// with every entry masked but [procKept], the container's own processes, and
// the links into them.
//
// runc's init process reads /proc inside the container before it starts the
// main process, and the mount stays. The entries come from the instance's
// /proc, which has the same entries as the container's, since both come from
// the same kernel.
func withMaskedProc() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		masked, err := procMasks(procDir)
		if err != nil {
			return err
		}
		proc := procMount
		proc.Options = slices.Clone(procMount.Options)
		s.Mounts = append(s.Mounts, proc)
		s.Linux.ReadonlyPaths = append(s.Linux.ReadonlyPaths, procDir)
		s.Linux.MaskedPaths = masked
		return nil
	}
}

// Returns the paths below root, the instance's /proc, to mask in the
// container: every entry but [procKept] and the directories that hold them,
// the directories of processes, and links, which lead into those.
//
// A system without root, such as one other than Linux, has nothing to mask.
func procMasks(root string) ([]string, error) {
	var masked []string
	err := maskBelow(root, "", &masked)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return masked, err
}

// Adds to masked the paths in the container of the entries of root/rel that
// [procMasks] masks, and goes into the directories that hold kept entries.
func maskBelow(root, rel string, masked *[]string) error {
	entries, err := os.ReadDir(filepath.Join(root, rel))
	if err != nil {
		return crex.Wrapf(ErrContainer, crex.Explain(err), "directory %s could not be read", filepath.Join(root, rel))
	}
	for _, e := range entries {
		path := filepath.Join(rel, e.Name())
		switch {
		case slices.Contains(procKept, path), e.Type()&fs.ModeSymlink != 0, rel == "" && isProcess(e.Name()):
		case holdsKept(path):
			if err := maskBelow(root, path, masked); err != nil {
				return err
			}
		default:
			*masked = append(*masked, filepath.Join(procDir, path))
		}
	}
	return nil
}

// Whether name, an entry of /proc, is the directory of a process.
func isProcess(name string) bool {
	_, err := strconv.ParseUint(name, 10, 32)
	return err == nil
}

// Whether the directory at path, below /proc, holds an entry of [procKept].
func holdsKept(path string) bool {
	return slices.ContainsFunc(procKept, func(kept string) bool {
		return strings.HasPrefix(kept, path+"/")
	})
}

// Runs the main process as the user img names, root when it names none,
// with the groups the image gives that user, since services do not request
// users yet.
func withImageUser(img containerd.Image) oci.SpecOpts {
	return func(ctx context.Context, client oci.Client, c *containers.Container, s *specs.Spec) error {
		spec, err := img.Spec(ctx)
		if err != nil {
			return crex.Wrapf(ErrContainer, err, "the configuration of image %s could not be read", img.Name())
		}
		user := spec.Config.User
		if user == "" {
			user = imageDefaultUser
		}
		if err := oci.WithUser(user)(ctx, client, c, s); err != nil {
			return crex.Wrapf(ErrContainer, err, "user %s of image %s could not be found", user, img.Name())
		}
		uid := strconv.FormatUint(uint64(s.Process.User.UID), 10)
		if err := oci.WithAdditionalGIDs(uid)(ctx, client, c, s); err != nil {
			return crex.Wrapf(ErrContainer, err, "the groups of user %s of image %s could not be read", user, img.Name())
		}
		return nil
	}
}

// Sets [relaxedUmask], since files that grant nothing break the images
// containers write.
func withReadableNewFiles() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		umask := relaxedUmask
		s.Process.User.Umask = &umask
		return nil
	}
}

// Lifts [relaxedRlimitTypes], since quotas are not declared yet.
func withoutQuotaRlimits() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		s.Process.Rlimits = slices.DeleteFunc(s.Process.Rlimits, func(l specs.POSIXRlimit) bool {
			return slices.Contains(relaxedRlimitTypes, l.Type)
		})
		return nil
	}
}

// Lifts [relaxedCgroupFiles], since quotas are not declared yet.
func withoutCgroupQuotas() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		for _, f := range relaxedCgroupFiles {
			delete(s.Linux.Resources.Unified, f)
		}
		return nil
	}
}

// Brings loopback up in the network namespace at path, since services do not
// declare their networks yet.
func bringLoopbackUp(path string) error {
	return netns.EnableLoopback(path)
}

// Relaxes the baseline network of every worker container, in the network
// namespace at path.
//
// Each relaxation lifts something a container cannot run without, because
// nothing expresses yet what each container needs, as [withRelaxationsToRun]
// does for the specification.
func relaxNetworkToRun(path string) error {
	if err := bringLoopbackUp(path); err != nil {
		return err
	}
	return allowEveryPort(path)
}

// Lets every process in the network namespace at path listen on any port,
// since services do not declare the ports they listen on yet.
//
// Ports below 1024 take privilege so that no user can pose as a service of
// the system. The namespace holds one container and nothing else, so there
// is no one to pose as.
func allowEveryPort(path string) error {
	return netns.WriteSysctl(path, unprivilegedPortStart, everyPortUnprivileged)
}
