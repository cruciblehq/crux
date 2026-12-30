package containerd

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/agent/containerd/netns"
	"github.com/cruciblehq/crux/companion/control"
	"github.com/cruciblehq/crux/companion/supervisor"
	"github.com/cruciblehq/crux/crex"
)

// The main process's umask: files it creates are writable only by its user,
// as the tools that write images expect.
const relaxedUmask uint32 = 0o022

// User the main process runs as when its image names none.
const imageDefaultUser = "0"

// A network namespace's setting, given as a path below /proc/sys, that holds
// the lowest port that takes privilege to listen on, and the value of it that
// lets processes listen on every port.
const (
	unprivilegedPortStart = "net/ipv4/ip_unprivileged_port_start"
	everyPortUnprivileged = "0"
)

// Options of the mount of the resolver's configuration. Containers can read
// it, but cannot change it, run it, or use it as a device.
var resolvConfMountOptions = []string{"rbind", "ro", "nosuid", "nodev", "noexec"}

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

// Capabilities a build's steps use, by their names in the kernel.
//
// Capabilities act only on what the container's user namespace owns, such as
// its own files and processes, so none acts on the instance or another
// container. None that acts on the instance's network or audit log could work
// in a container, and none is in the list.
var buildCapabilities = []string{
	"CAP_CHOWN",        // Change the owner of the container's files.
	"CAP_DAC_OVERRIDE", // Ignore the permissions of the container's files.
	"CAP_FOWNER",       // Act as the owner of the container's files.
	"CAP_FSETID",       // Keep the set user and group ID bits of a changed file.
	"CAP_KILL",         // Signal the container's processes.
	"CAP_SETFCAP",      // Set the capabilities of files.
	"CAP_SETGID",       // Change group IDs to those the container maps.
	"CAP_SETPCAP",      // Drop capabilities from the process's sets.
	"CAP_SETUID",       // Change user IDs to those the container maps.
	"CAP_SYS_CHROOT",   // Change the root directory.
}

// An empty /dev in memory, which holds the devices the runtime creates.
var devMount = specs.Mount{
	Destination: "/dev",
	Type:        "tmpfs",
	Source:      "tmpfs",
	Options:     []string{"nosuid", "noexec", "strictatime", "mode=755"},
}

// The container's own terminals at /dev/pts.
var devptsMount = specs.Mount{
	Destination: "/dev/pts",
	Type:        "devpts",
	Source:      "devpts",
	Options:     []string{"nosuid", "noexec", "newinstance", "ptmxmode=0666", "mode=0620"},
}

// Shared memory at /dev/shm.
var shmMount = specs.Mount{
	Destination: "/dev/shm",
	Type:        "tmpfs",
	Source:      "shm",
	Options:     []string{"nosuid", "noexec", "nodev", "mode=1777"},
}

// System filesystems a build's steps use, mounted in this order.
var buildMounts = []specs.Mount{devMount, devptsMount, shmMount}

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

// What a profile allows one container beyond its baseline.
//
// A profile compiles it for a container ([profile]), and the agent applies it
// once, before the container starts ([Agent.relax]). Deleting the container
// undoes what was applied. The zero value allows nothing.
type relaxations struct {
	spec        func(opts agent.ExecOptions) oci.SpecOpts // Relaxes the specification of each process, for the options it starts with; nil for none.
	network     []networkOpt                              // Relax the container's network namespace, in order.
	concessions []*concession                             // Concessions of the instance the container holds while it exists.
}

// Relaxes a container's network n, when the agent applies the container's
// relaxations.
//
// It is the network's counterpart of [oci.SpecOpts]. A profile builds the
// options, and the agent runs them once, after it creates the container's
// network namespace and before the container starts.
type networkOpt func(ctx context.Context, a *Agent, n *network) error

// Runs the process as the user named by opts.
//
// The user is from the container's user namespace, so it owns nothing outside
// the container. Fails with [agent.ErrInvalidExecOptions] when the user does
// not parse.
func withRequestedUser(opts agent.ExecOptions) oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		if opts.User == "" {
			return nil
		}
		uid, gid, err := agent.ParseUser(opts.User)
		if err != nil {
			return err
		}
		s.Process.User.UID = uid
		if gid != nil {
			s.Process.User.GID = *gid
		}
		return nil
	}
}

// Puts the container in the instance's network namespace, with the instance's
// resolver configuration, since builds do not have networks of their own yet.
//
// Steps such as "apt-get update" reach package mirrors. A base image's
// /etc/resolv.conf is typically empty or names a DNS server the container
// cannot reach, so the instance's file is mounted over it, and the instance's
// DNS server is reachable from the instance's network.
func withInstanceNetwork() oci.SpecOpts {
	return func(ctx context.Context, client oci.Client, c *containers.Container, s *specs.Spec) error {
		if err := oci.WithHostNamespace(specs.NetworkNamespace)(ctx, client, c, s); err != nil {
			return err
		}
		s.Mounts = append(s.Mounts, specs.Mount{
			Destination: resolvConfPath,
			Type:        "bind",
			Source:      resolvConfPath,
			Options:     []string{"rbind", "ro"},
		})
		return nil
	}
}

// Grants caps, by their names in the kernel, to the container's main process,
// in every set the kernel checks for a process that keeps its user.
func withCapabilities(caps []string) oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		s.Process.Capabilities = &specs.LinuxCapabilities{
			Bounding:  slices.Clone(caps),
			Effective: slices.Clone(caps),
			Permitted: slices.Clone(caps),
		}
		return nil
	}
}

// Mounts each of mounts into the container, in order.
func withSystemMounts(mounts []specs.Mount) oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		for _, m := range mounts {
			m.Options = slices.Clone(m.Options)
			s.Mounts = append(s.Mounts, m)
		}
		return nil
	}
}

// Lets the container write to its root filesystem.
func withWritableRoot() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		s.Root.Readonly = false
		return nil
	}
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

// Mounts /proc in the container, with nearly every entry masked.
//
// The mount is made read only once runc has written the container's settings.
// Every entry is masked except [procKept], the container's own processes, and
// the links into them. runc's init process reads /proc inside the container
// before it starts the main process, and the mount stays. The entries come
// from the instance's /proc, which has the same entries as the container's,
// since both come from the same kernel.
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

// Returns the paths of /proc to mask in the container.
//
// The entries come from root, the instance's /proc. Every entry is masked
// except those in [procKept] and the directories that hold them, the processes'
// directories, and links, which lead into those. A system without root, such as
// one other than Linux, has nothing to mask.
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

// Whether name, an entry of /proc, is a process's directory.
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

// Runs the main process as the user img names, root when it names none, with
// the groups the image gives that user.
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

// Mounts the worker's socket into its container, so the worker can talk to
// the agent.
func withWorkerSocket(w *station) oci.SpecOpts {
	return oci.WithMounts([]specs.Mount{w.socket.Mount()})
}

// Mounts the resolver's configuration over the container's, so its resolver
// asks the DNS server in its network namespace ([withNamesServed]), since
// services do not declare yet whether they resolve names.
func (a *Agent) withWorkerResolvConf() oci.SpecOpts {
	return oci.WithMounts([]specs.Mount{a.resolvConfMount()})
}

// Joins the container's network to the instance with a link, with addr as
// the container's address, since services do not declare their networks yet.
//
// The link carries only what the firewall lets through
// ([Agent.allowBoundConnections]). When joining fails, the network is left
// without a link.
func withLinkToInstance(addr netip.Addr) networkOpt {
	return func(ctx context.Context, a *Agent, n *network) error {
		addrs := []netip.Addr{addr}
		link, err := a.links.AddLinkToNamespace(n.netns, addrs)
		if err != nil {
			return err
		}
		n.link, n.addrs = link, addrs
		slog.DebugContext(ctx, "network joined to the instance",
			"link", n.link,
			"addresses", n.addrs,
		)
		return nil
	}
}

// Brings loopback up in the container's network namespace, since services do
// not declare their networks yet.
func withLoopbackUp() networkOpt {
	return func(_ context.Context, _ *Agent, n *network) error {
		return netns.EnableLoopback(n.netns)
	}
}

// Lets every process in the container's network namespace listen on any port.
//
// Ports below 1024 take privilege so that no user can pose as a service of
// the system. The namespace holds one container and nothing else, so there
// is no one to pose as.
func withEveryPortOpen() networkOpt {
	return func(_ context.Context, _ *Agent, n *network) error {
		return netns.WriteSysctl(n.netns, unprivilegedPortStart, everyPortUnprivileged)
	}
}

// Has the companion of the worker's socket answer names, the names of the
// worker's dependencies' ports, in the container's network namespace, since
// services do not declare yet whether they resolve names.
//
// The DNS server takes UDP and TCP port 53 at ::1 ([dnsServerAddr]), on
// loopback, which [withLoopbackUp] brings up. Its sockets are opened before
// the container starts, so no process in the container can take the port
// first. They belong to the container's namespace, but the worker's companion,
// outside the container, answers on them.
func withNamesServed(socket *supervisor.Socket, names control.Names) networkOpt {
	return func(ctx context.Context, _ *Agent, n *network) error {
		packet, stream, err := openDNSSockets(n.netns, dnsServerAddr)
		if err != nil {
			return err
		}
		return socket.ServeNames(ctx, names, packet, stream)
	}
}

// Returns the mount that places the resolver's configuration at
// [resolvConfPath] in a worker container.
func (a *Agent) resolvConfMount() specs.Mount {
	return specs.Mount{
		Destination: resolvConfPath,
		Type:        "bind",
		Source:      a.resolvConf,
		Options:     resolvConfMountOptions,
	}
}
