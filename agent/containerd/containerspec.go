package containerd

import (
	"cmp"
	"context"
	"slices"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xexec"
)

// Environment of a main process whose image sets none, as containerd gives it.
const defaultPath = "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// Defaults and limits of container specifications.
const (
	defaultShell = "/bin/sh" // Shell used by default.
	rootfsPath   = "rootfs"  // Path of the rootfs directory within a containerd snapshot mount.

	// DNS resolver configuration shared from the instance into containers on
	// the instance's network.
	resolvConfPath = "/etc/resolv.conf"
)

// Sets the main process's command, environment, and working directory from
// img's configuration.
//
// The image's user is not taken: the baseline's user stays unless a relaxation
// or a grant replaces it.
func withImageCommand(img containerd.Image) oci.SpecOpts {
	return func(ctx context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		spec, err := img.Spec(ctx)
		if err != nil {
			return crex.Wrapf(ErrContainer, err, "the configuration of image %s could not be read", img.Name())
		}
		cfg := spec.Config
		s.Process.Args = append(slices.Clone(cfg.Entrypoint), cfg.Cmd...)
		s.Process.Env = slices.Clone(cfg.Env)
		if len(s.Process.Env) == 0 {
			s.Process.Env = []string{defaultPath}
		}
		s.Process.Cwd = cmp.Or(cfg.WorkingDir, "/")
		return nil
	}
}

// Makes the container's only process a shell running command.
//
// The shell is opts.Shell, or the default one when opts names none. The
// environment, working directory, and user in opts replace the container's
// own. Fails when opts names a user that cannot be parsed.
func withCommand(command string, opts agent.ExecOptions) oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		s.Process.Terminal = false
		s.Process.Args = []string{cmp.Or(opts.Shell, defaultShell), "-c", command}
		return applyProcessOptions(s.Process, &opts)
	}
}

// Refuses to start a container that would have nothing to run.
//
// A worker runs its image's entrypoint and command. An image with neither
// would leave the container empty, so this fails, naming img, the image the
// container comes from, so the user can see which service is at fault.
func withCommandRequired(img string) oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		if s.Process == nil || len(s.Process.Args) == 0 {
			return crex.Fail(ErrContainer).
				Reason("image %s has no entrypoint or command", img).
				Blame(crex.BlameUser).
				Err()
		}
		return nil
	}
}

// Applies the environment, working directory, and user of opts to proc.
//
// Environment entries from opts win over those in proc. An empty working
// directory or user leaves proc unchanged. Returns an error when the user
// does not parse.
func applyProcessOptions(proc *specs.Process, opts *agent.ExecOptions) error {
	if len(opts.Env) > 0 {
		proc.Env = xexec.MergeEnv(proc.Env, xexec.EnvList(opts.Env))
	}

	if opts.Workdir != "" {
		proc.Cwd = opts.Workdir
	}

	if opts.User != "" {
		uid, gid, err := agent.ParseUser(opts.User)
		if err != nil {
			return err
		}
		proc.User.UID = uid
		if gid != nil {
			proc.User.GID = *gid
		}
	}
	return nil
}

// Applies the environment, working directory, and user of opts to the
// specification's main process.
func withProcessOptions(opts agent.ExecOptions) oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		return applyProcessOptions(s.Process, &opts)
	}
}

// Bind-mounts the instance's resolv.conf into the container so commands in it
// can resolve package mirrors and other hosts.
//
// Commands such as "apt-get update" need working DNS. A base image's
// /etc/resolv.conf is typically empty or points at a resolver that is not
// present in the container, so the instance's file is mounted over it. The
// container shares the instance's network namespace ([oci.WithHostNamespace]),
// so the instance's resolver is reachable.
func withInstanceResolvConf() oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		s.Mounts = append(s.Mounts, specs.Mount{
			Destination: resolvConfPath,
			Type:        "bind",
			Source:      resolvConfPath,
			Options:     []string{"rbind", "ro"},
		})
		return nil
	}
}

// Sets the two specification fields only containerd knows: the rootfs path
// ("rootfs" under containerd's overlayfs snapshotter) and the cgroup path.
func withRootfsAndCgroupPaths(cgroupsPath string) oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		s.Root.Path = rootfsPath
		s.Linux.CgroupsPath = cgroupsPath
		return nil
	}
}

// Maps the user and group IDs of the container's user namespace onto ids, so
// its root is an unprivileged user of the instance.
func withIDsMappedOnto(ids idBlock) oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		s.Linux.UIDMappings = ids.mappings()
		s.Linux.GIDMappings = ids.mappings()
		return nil
	}
}
