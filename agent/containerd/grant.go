package containerd

import (
	"context"
	"slices"

	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/agent"
)

// What a profile grants a container, beyond the baseline and the relaxations.
type grant struct {
	hostNetwork  bool          // Whether the container uses the instance's network.
	writableRoot bool          // Whether the container may write to its root filesystem.
	mounts       []specs.Mount // System filesystems mounted into the container, in order.
	capabilities []string      // Capabilities of the main process, by their names in the kernel.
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

// What each profile the agent defines grants.
//
// Capabilities act only on what the container's user namespace owns, such as
// its own files and processes, so none acts on the instance or another
// container. None that acts on the instance's network or audit log could work
// in a container, and none is granted.
var profileGrants = map[agent.Profile]grant{
	agent.ProfileNone: {},
	agent.ProfileBuild: {
		hostNetwork:  true,
		writableRoot: true,
		mounts:       []specs.Mount{devMount, devptsMount, shmMount},
		capabilities: []string{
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
		},
	},
}

// Returns the options that grant g, in order.
func (g grant) specOpts() []oci.SpecOpts {
	var opts []oci.SpecOpts
	if g.hostNetwork {
		opts = append(opts, oci.WithHostNamespace(specs.NetworkNamespace), withInstanceResolvConf())
	}
	if len(g.capabilities) > 0 {
		opts = append(opts, withCapabilities(g.capabilities))
	}
	if len(g.mounts) > 0 {
		opts = append(opts, withSystemMounts(g.mounts))
	}
	if g.writableRoot {
		opts = append(opts, withWritableRoot())
	}
	return opts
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
