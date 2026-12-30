package containerd

import (
	"context"
	"crypto/rand"
	"fmt"
	"syscall"
	"time"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/containerd/errdefs"
	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// Suffix appended to random IDs when naming container records.
const containerIDSuffix = "container"

// Grace period for SIGTERM before SIGKILL is sent when a container stops.
const stopGraceTimeout = 10 * time.Second

// Starts a worker's container, running its image's entrypoint and command.
//
// The caller picks the containerd record's ID with [newRecordID]. The
// container's cgroup is named after that ID ([containerCgroup]), so the caller
// knows the cgroup before the container starts. Fails with [ErrContainer]
// when the image has no entrypoint or command, since nothing would run.
func (c *container) start(ctx context.Context, id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.task != nil {
		return crex.Fail(ErrContainer).
			Reason("container %q is running", c.id).
			Blame(crex.BlameDeveloper).
			Err()
	}

	ctx = namespaces.WithNamespace(ctx, c.namespace)

	ctn, err := c.newRecord(ctx, id, c.opts, withCommandRequired(c.img.Name()))
	if err != nil {
		return err
	}

	task, exitCh, err := startTask(ctx, ctn)
	if err != nil {
		_ = ctn.Delete(context.WithoutCancel(ctx))
		return err
	}

	c.ctr = ctn
	c.task = task
	c.exitCh = exitCh
	return nil
}

// Returns a new random ID for a container's containerd record. Each start of
// a container gets a record of its own.
func newRecordID() string {
	return fmt.Sprintf("%s-%s", rand.Text(), containerIDSuffix)
}

// Creates a containerd record for one start of the container, with the given ID.
//
// The record's specification is the container's usual one ([container.recordOpts]),
// with extra applied on top, such as the command to run.
func (c *container) newRecord(ctx context.Context, id string, opts agent.ExecOptions, extra ...oci.SpecOpts) (containerd.Container, error) {
	ctn, err := c.conn.NewContainer(ctx, id,
		containerd.WithImage(c.img),
		containerd.WithSnapshotter(c.snapshotter),
		containerd.WithSnapshot(c.snapshotID),
		containerd.WithNewSpec(append(c.recordOpts(id, opts), extra...)...),
	)
	if err != nil {
		return nil, crex.Wrapf(ErrContainer, err, "could not create container")
	}
	return ctn, nil
}

// Returns the options that build the OCI specification of container record
// id, whose main process starts with opts.
//
// The options apply in order, and each changes what the ones before it set:
//
//   - the baseline ([withNothingAllowed]), which allows nothing;
//   - the image's command, environment, and working directory, the rootfs and
//     cgroup paths, the mapping of the container's IDs onto its block, and
//     the container's own network namespace, which are part of the baseline;
//   - the options the container adds to every process ([container.spec]);
//   - the main process's options.
func (c *container) recordOpts(id string, opts agent.ExecOptions) []oci.SpecOpts {
	all := []oci.SpecOpts{
		withNothingAllowed(),
		withImageCommand(c.img),
		withRootfsAndCgroupPaths(containerCgroup(c.cgroupParent, id)),
		withIDsMappedOnto(c.ids),
		oci.WithLinuxNamespace(specs.LinuxNamespace{
			Type: specs.NetworkNamespace,
			Path: c.network.netns,
		}),
	}
	if c.spec != nil {
		all = append(all, c.spec(opts))
	}
	return append(all, withProcessOptions(opts))
}

// Creates and starts the container's main task and returns it with its exit
// channel.
//
// The exit channel outlives ctx, because the task keeps running after the
// request that started it ends. The task is deleted again when any step fails.
func startTask(ctx context.Context, ctn containerd.Container) (containerd.Task, <-chan containerd.ExitStatus, error) {
	task, err := ctn.NewTask(ctx, cio.NullIO)
	if err != nil {
		return nil, nil, crex.Wrapf(ErrContainer, err, "could not create task")
	}
	exitCh, err := task.Wait(context.WithoutCancel(ctx))
	if err != nil {
		_, _ = task.Delete(context.WithoutCancel(ctx))
		return nil, nil, crex.Wrapf(ErrContainer, err, "could not wait for task")
	}
	if err := task.Start(ctx); err != nil {
		_, _ = task.Delete(context.WithoutCancel(ctx))
		return nil, nil, crex.Wrapf(ErrContainer, err, "could not start task")
	}
	return task, exitCh, nil
}

// Stops the container's main process.
//
// Sends SIGTERM and waits up to [stopGraceTimeout] for a graceful exit before
// sending SIGKILL, then deletes the task and the container record. The
// writable snapshot is not affected.
func (c *container) stop(ctx context.Context) error {
	c.mu.Lock()
	task, ctr, exitCh := c.task, c.ctr, c.exitCh
	c.task, c.ctr, c.exitCh = nil, nil, nil
	c.mu.Unlock()

	if task == nil {
		return crex.Fail(ErrContainer).
			Reason("container %q is not running", c.id).
			Blame(crex.BlameDeveloper).
			Err()
	}

	cleanupCtx := namespaces.WithNamespace(context.WithoutCancel(ctx), c.namespace)
	if err := terminate(cleanupCtx, task, exitCh); err != nil {
		return err
	}
	if err := ctr.Delete(cleanupCtx); err != nil && !errdefs.IsNotFound(err) {
		return crex.Wrapf(ErrContainer, err, "the container's record could not be deleted")
	}
	return nil
}

// Stops task and deletes it.
//
// Sends SIGTERM and waits up to [stopGraceTimeout] for exitCh to report the
// exit before sending SIGKILL. A task that has already exited is only deleted.
// A task that cannot be killed is not waited for. ctx should not be cancelled
// while the task stops.
func terminate(ctx context.Context, task containerd.Task, exitCh <-chan containerd.ExitStatus) error {
	// A failed SIGTERM is followed by SIGKILL after the grace period.
	_ = task.Kill(ctx, syscall.SIGTERM)

	stopCtx, cancel := context.WithTimeout(ctx, stopGraceTimeout)
	defer cancel()
	select {
	case <-exitCh:
	case <-stopCtx.Done():
		if err := task.Kill(ctx, syscall.SIGKILL); err != nil && !errdefs.IsNotFound(err) {
			return crex.Wrapf(ErrContainer, err, "could not kill the main process")
		}
		<-exitCh
	}

	if _, err := task.Delete(ctx); err != nil && !errdefs.IsNotFound(err) {
		return crex.Wrapf(ErrContainer, err, "the container's main task could not be deleted")
	}
	return nil
}
