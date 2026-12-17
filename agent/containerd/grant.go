package containerd

import (
	"context"
	"slices"

	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/agent"
)

// Mounts the agent grants, by the system mount that names each, in the order
// they are mounted.
var systemMounts = []struct {
	name  agent.SystemMount
	mount specs.Mount
}{
	{agent.SystemMountDev, specs.Mount{Destination: "/dev", Type: "tmpfs", Source: "tmpfs", Options: []string{"nosuid", "noexec", "strictatime", "mode=755"}}},
	{agent.SystemMountDevpts, specs.Mount{Destination: "/dev/pts", Type: "devpts", Source: "devpts", Options: []string{"nosuid", "noexec", "newinstance", "ptmxmode=0666", "mode=0620"}}},
	{agent.SystemMountShm, specs.Mount{Destination: "/dev/shm", Type: "tmpfs", Source: "shm", Options: []string{"nosuid", "noexec", "nodev", "mode=1777"}}},
}

// Grants caps to the container's main process, in every set the kernel checks
// for a process that keeps its user.
func withCapabilities(caps []agent.Capability) oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		names := make([]string, len(caps))
		for i, c := range caps {
			names[i] = c.String()
		}
		s.Process.Capabilities = &specs.LinuxCapabilities{
			Bounding:  names,
			Effective: slices.Clone(names),
			Permitted: slices.Clone(names),
		}
		return nil
	}
}

// Mounts each of mounts into the container.
func withSystemMounts(mounts []agent.SystemMount) oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		for _, sm := range systemMounts {
			if slices.Contains(mounts, sm.name) {
				m := sm.mount
				m.Options = slices.Clone(m.Options)
				s.Mounts = append(s.Mounts, m)
			}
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
