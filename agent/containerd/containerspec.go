package containerd

import (
	"cmp"
	"context"
	"maps"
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

	// Where a container's resolver reads which DNS servers to ask.
	resolvConfPath = "/etc/resolv.conf"
)

// Sets the main process's command, environment, and working directory from
// img's configuration.
//
// The image's user is not taken: the baseline's user stays unless the
// container's profile replaces it.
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

// Makes the container's only process shell running command.
func withCommand(command, shell string) oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		s.Process.Terminal = false
		s.Process.Args = []string{shell, "-c", command}
		return nil
	}
}

// Returns the options a command runs with: those of the command, over those
// of its container.
//
// The command's environment is added to the container's, and the command's
// shell, working directory, and user replace the container's when it names
// them. The shell is the default one when neither names one.
func commandOptions(container, command agent.ExecOptions) agent.ExecOptions {
	env := maps.Clone(container.Env)
	if env == nil && len(command.Env) > 0 {
		env = make(map[string]string, len(command.Env))
	}
	maps.Copy(env, command.Env)
	return agent.ExecOptions{
		Shell:   cmp.Or(command.Shell, container.Shell, defaultShell),
		Env:     env,
		Workdir: cmp.Or(command.Workdir, container.Workdir),
		User:    cmp.Or(command.User, container.User),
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

// Applies the environment and working directory of opts to proc, and checks
// that proc runs as the user opts names.
//
// Environment entries from opts win over those in proc. An empty working
// directory leaves proc unchanged. The user is the profile's to set
// ([withRequestedUser]), so a user proc does not run as was not allowed.
// Fails with [agent.ErrInvalidExecOptions] for such a user, or one that
// does not parse.
func applyProcessOptions(proc *specs.Process, opts *agent.ExecOptions) error {
	if len(opts.Env) > 0 {
		proc.Env = xexec.MergeEnv(proc.Env, xexec.EnvList(opts.Env))
	}
	if opts.Workdir != "" {
		proc.Cwd = opts.Workdir
	}
	if opts.User == "" {
		return nil
	}
	uid, gid, err := agent.ParseUser(opts.User)
	if err != nil {
		return err
	}
	if proc.User.UID != uid || (gid != nil && proc.User.GID != *gid) {
		return crex.Fail(agent.ErrInvalidExecOptions).
			Reason("user %s is not one the container's profile lets a request choose", opts.User).
			Err()
	}
	return nil
}

// Applies the environment and working directory of opts to the specification's
// main process, and checks its user ([applyProcessOptions]).
func withProcessOptions(opts agent.ExecOptions) oci.SpecOpts {
	return func(_ context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		return applyProcessOptions(s.Process, &opts)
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
