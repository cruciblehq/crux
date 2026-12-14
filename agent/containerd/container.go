package containerd

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"sync"
	"syscall"
	"time"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/leases"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/containerd/errdefs"
	"github.com/opencontainers/image-spec/identity"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/cgroup"
	"github.com/cruciblehq/crux/crex"
)

// Suffixes appended to random IDs when naming container records and writable
// snapshots.
const (
	containerIDSuffix = "container" // Suffix appended to random IDs when naming container records.
	snapshotIDSuffix  = "snapshot"  // Suffix appended to random IDs when naming writable snapshots.
)

// Grace period for SIGTERM before SIGKILL is sent when a container stops.
const stopGraceTimeout = 10 * time.Second

// An isolation boundary with a persistent writable snapshot.
//
// A container holds a writable overlayfs snapshot over the image it was
// created from. [container.start] starts its main process, which can be
// stopped with [container.stop]; the snapshot persists across starts and
// stops. [container.exec] executes a command in the container, and
// [container.importFiles] applies a tar archive to the snapshot; both
// accumulate changes that persist in the snapshot. [container.commit]
// captures the snapshot as a new image. [container.remove] releases the
// snapshot.
type container struct {
	id           agent.ContainerID            // Identity of the container.
	lease        agent.LeaseID                // Lease that holds the container; empty for the workers of blueprints.
	namespace    string                       // Containerd namespace for all operations.
	cgroupParent string                       // Cgroup path the container's own cgroup is created under.
	leaseID      string                       // Lease protecting the snapshot and build content from GC.
	conn         *containerd.Client           // Containerd connection borrowed from the creating Client.
	img          containerd.Image             // Image the container was created from.
	config       *ocispec.ImageConfig         // Config of the image a commit creates; nil means use img's config.
	snapshotID   string                       // Key of the active writable snapshot in the store.
	snapshotter  string                       // Snapshotter name ("overlayfs").
	base         specs.Spec                   // OCI runtime spec the main process starts from; zero for the default of the platform.
	opts         agent.ExecOptions            // Process settings and network the main process starts with.
	mounts       []specs.Mount                // Mounts added to the spec of the main process; nil for none.
	mu           sync.Mutex                   // Serializes operations on the container.
	ctr          containerd.Container         // Container record while started; nil when stopped.
	task         containerd.Task              // Main task (PID 1) while started; nil when stopped.
	exitCh       <-chan containerd.ExitStatus // Exit status channel from task.Wait; nil when stopped.
}

// Creates a container from the image in the agent's namespace, held by the lease.
//
// The container gets a persistent writable snapshot with the image as its
// parent. Its main process starts from the default spec of the platform, with
// opts applied. The container is not started. The lease also holds the image,
// so the image stays while the container exists. Fails with an error wrapping
// [agent.ErrLeaseNotFound] when there is no such lease, and [agent.ErrImageNotFound]
// when the store has no such image.
func (c *Agent) CreateContainer(ctx context.Context, lease agent.LeaseID, image agent.ImageID, opts agent.ExecOptions) (_ agent.ContainerID, err error) {
	defer tagUnavailable(&err)
	if err := c.checkOpen(); err != nil {
		return "", err
	}
	release, err := c.useLease(lease)
	if err != nil {
		return "", err
	}
	defer release()
	ctr, err := c.createContainer(ctx, c.namespace, cgroup.Namespace(c.namespace), image, specs.Spec{}, opts, nil)
	if err != nil {
		return "", err
	}
	ctr.lease = lease
	c.mu.Lock()
	defer c.mu.Unlock()
	l, ok := c.leases[lease]
	if !ok {
		if err := ctr.remove(context.WithoutCancel(ctx)); err != nil {
			// Prune removes what is left at the next start.
			slog.Debug("container of a removed lease was not removed", "error", err)
		}
		return "", crex.Newf(agent.ErrLeaseNotFound, "lease %q was removed while the container was created", lease)
	}
	l.containers[ctr.id] = struct{}{}
	l.images[image] = struct{}{}
	c.containers[ctr.id] = ctr
	return ctr.id, nil
}

// Starts the main process of the container.
//
// Fails with an error wrapping [agent.ErrContainerStarted] when the container
// is started.
func (c *Agent) StartContainer(ctx context.Context, id agent.ContainerID) (err error) {
	defer tagUnavailable(&err)
	if err := c.checkOpen(); err != nil {
		return err
	}
	ctr, release, err := c.container(id)
	if err != nil {
		return err
	}
	defer release()
	return ctr.start(ctx)
}

// Stops the main process of the container.
//
// Fails with an error wrapping [agent.ErrContainerNotStarted] when the
// container is not started.
func (c *Agent) StopContainer(ctx context.Context, id agent.ContainerID) (err error) {
	defer tagUnavailable(&err)
	if err := c.checkOpen(); err != nil {
		return err
	}
	ctr, release, err := c.container(id)
	if err != nil {
		return err
	}
	defer release()
	return ctr.stop(ctx)
}

// Removes the container and its writable snapshot.
//
// Fails with an error wrapping [agent.ErrContainerStarted] when the container
// is started.
func (c *Agent) RemoveContainer(ctx context.Context, id agent.ContainerID) (err error) {
	defer tagUnavailable(&err)
	if err := c.checkOpen(); err != nil {
		return err
	}
	ctr, release, err := c.container(id)
	if err != nil {
		return err
	}
	defer release()
	if err := ctr.remove(ctx); err != nil {
		return err
	}
	c.mu.Lock()
	delete(c.containers, id)
	if l, ok := c.leases[ctr.lease]; ok {
		delete(l.containers, id)
	}
	c.mu.Unlock()
	return nil
}

// Removes every container, writable snapshot, image, and containerd lease an
// earlier run left in the agent's namespace.
//
// The Agent keeps its leases and containers only in memory, so after cruxd
// restarts nothing can reach what an earlier run left behind. Every image in
// the agent's namespace belongs to a lease, so the images go too. Must run
// before any lease is created. Started containers are killed. Blueprints live
// in other namespaces and are not affected.
func (c *Agent) Prune(ctx context.Context) (err error) {
	defer tagUnavailable(&err)
	if err := c.checkOpen(); err != nil {
		return err
	}
	ctx = namespaces.WithNamespace(ctx, c.namespace)
	if err := c.removeContainers(ctx); err != nil {
		return err
	}
	return c.removeImages(ctx)
}

// Returns the container created with [Agent.CreateContainer] with identity
// id, with its lease marked in use until the returned function is called.
//
// Fails with an error wrapping [agent.ErrContainerNotFound] when there is no
// such container.
func (c *Agent) container(id agent.ContainerID) (*container, func(), error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ctr, ok := c.containers[id]
	if !ok {
		return nil, nil, crex.Newf(agent.ErrContainerNotFound, "container %q is not on the instance", id)
	}
	if l, ok := c.leases[ctr.lease]; ok {
		return ctr, c.use(l), nil
	}
	return ctr, func() {
		// The workers of blueprints belong to no lease, so there is nothing to release.
	}, nil
}

// Creates a container from the image in namespace.
//
// The container's cgroup is created under cgroupParent when it starts. Its
// main process starts from base, or from the default spec of the platform when
// base is zero, with opts applied and mounts added. See [Agent.CreateContainer]
// for the rest.
func (c *Agent) createContainer(ctx context.Context, namespace, cgroupParent string, image agent.ImageID, base specs.Spec, opts agent.ExecOptions, mounts []specs.Mount) (*container, error) {
	ctx = namespaces.WithNamespace(ctx, namespace)
	img, err := c.unpackedImage(ctx, image)
	if err != nil {
		return nil, err
	}
	lease, snapshotID, err := c.leasedSnapshot(ctx, img)
	if err != nil {
		return nil, err
	}
	return &container{
		id:           agent.ContainerID(rand.Text()),
		conn:         c.conn,
		namespace:    namespace,
		cgroupParent: cgroupParent,
		leaseID:      lease.ID,
		img:          img,
		snapshotID:   snapshotID,
		snapshotter:  overlayfsSnapshotter,
		base:         base,
		opts:         opts,
		mounts:       mounts,
	}, nil
}

// Returns image from the namespace of ctx, with its layers unpacked.
func (c *Agent) unpackedImage(ctx context.Context, image agent.ImageID) (containerd.Image, error) {
	img, err := c.image(ctx, image)
	if err != nil {
		return nil, err
	}
	// Unpack is idempotent; safe to call even when layers are already present.
	if err := img.Unpack(ctx, overlayfsSnapshotter); err != nil {
		return nil, crex.Wrap(ErrContainer, err)
	}
	return img, nil
}

// Prepares a writable snapshot for img under a new lease, and returns the
// lease and the key of the snapshot.
//
// The lease keeps the snapshot and its content alive for the container's
// lifetime. No container record references the snapshot until the container
// starts, so without a lease the garbage collector can remove it (and with it
// its directory on disk), which later breaks layer application.
func (c *Agent) leasedSnapshot(ctx context.Context, img containerd.Image) (leases.Lease, string, error) {
	lease, err := c.conn.LeasesService().Create(ctx, leases.WithRandomID())
	if err != nil {
		return leases.Lease{}, "", crex.Wrapf(ErrContainer, err, "could not create lease")
	}
	snapshotID, err := c.prepareSnapshot(leases.WithLease(ctx, lease.ID), img)
	if err != nil {
		_ = c.conn.LeasesService().Delete(ctx, lease)
		return leases.Lease{}, "", err
	}
	return lease, snapshotID, nil
}

// Prepares a new writable snapshot for img and returns its key.
//
// Computes the chain ID from img's diff IDs, then calls Prepare on the
// overlayfs snapshotter with that chain ID as parent. The container keeps the
// returned key, and [container.remove] removes the snapshot.
func (c *Agent) prepareSnapshot(ctx context.Context, img containerd.Image) (string, error) {
	diffIDs, err := img.RootFS(ctx)
	if err != nil {
		return "", crex.Wrapf(ErrContainer, err, "could not read image rootfs")
	}
	parent := identity.ChainID(diffIDs).String()

	snapshotID := fmt.Sprintf("%s-%s", rand.Text(), snapshotIDSuffix)
	if _, err := c.conn.SnapshotService(overlayfsSnapshotter).Prepare(ctx, snapshotID, parent); err != nil {
		return "", crex.Wrap(ErrContainer, err)
	}
	return snapshotID, nil
}

// Starts the container's main process.
//
// The process command is derived from the image's Entrypoint and Cmd fields.
// If the image has neither, a command that only keeps the container alive runs
// instead, so commands can still be executed with [container.exec]. The
// environment, working directory, and user from the container's options apply
// to the main process. Fails with an error wrapping [agent.ErrContainerStarted]
// when the container is started.
func (c *container) start(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.task != nil {
		return crex.Newf(agent.ErrContainerStarted, "container %q is started", c.id)
	}

	ctx = namespaces.WithNamespace(ctx, c.namespace)

	containerID := fmt.Sprintf("%s-%s", rand.Text(), containerIDSuffix)
	ctn, err := c.conn.NewContainer(ctx, containerID,
		containerd.WithImage(c.img),
		containerd.WithSnapshotter(c.snapshotter),
		containerd.WithSnapshot(c.snapshotID),
		containerd.WithNewSpec(c.specOpts(containerID)...),
	)
	if err != nil {
		return crex.Wrapf(ErrContainer, err, "could not create container")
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

// Returns the options that build the OCI spec of the container record id.
//
// The spec has no policy by default: a restrictive baseline (isolated network
// from the default platform spec). Relaxations are applied only when the
// container was created with them, keeping container management independent
// of what the container is used for.
func (c *container) specOpts(id string) []oci.SpecOpts {
	opts := []oci.SpecOpts{
		baseSpecOpt(c.base),
		oci.WithImageConfig(c.img),
		withContainerdFields(cgroup.Container(c.cgroupParent, id)),
		withKeepAliveArgs(),
		withProcessOptions(c.opts),
	}
	if c.opts.HostNetwork {
		opts = append(opts, oci.WithHostNamespace(specs.NetworkNamespace), withResolvConf())
	}
	if len(c.mounts) > 0 {
		opts = append(opts, oci.WithMounts(c.mounts))
	}
	return opts
}

// Creates and starts the main task of ctn and returns it with its exit channel.
//
// The exit channel outlives ctx, because the task keeps running after the
// request that started it ends. The task is removed again when any step fails.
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
// sending SIGKILL, then removes the task and the container record. The
// writable snapshot is not affected; changes from [container.importFiles] and
// [container.exec] are preserved. Fails with an error wrapping
// [agent.ErrContainerNotStarted] when the container is not started.
func (c *container) stop(ctx context.Context) error {
	c.mu.Lock()
	task, ctr, exitCh := c.task, c.ctr, c.exitCh
	c.task, c.ctr, c.exitCh = nil, nil, nil
	c.mu.Unlock()

	if task == nil {
		return crex.Newf(agent.ErrContainerNotStarted, "container %q is not started", c.id)
	}

	cleanupCtx := namespaces.WithNamespace(context.WithoutCancel(ctx), c.namespace)
	if err := terminate(cleanupCtx, task, exitCh); err != nil {
		return err
	}
	if err := ctr.Delete(cleanupCtx); err != nil && !errdefs.IsNotFound(err) {
		return crex.Wrap(ErrContainer, err)
	}
	return nil
}

// Stops task and removes it.
//
// Sends SIGTERM and waits up to [stopGraceTimeout] for exitCh to report the
// exit before sending SIGKILL. A task that has already exited is only
// removed. A task that cannot be killed is not waited for. ctx should not be
// cancelled while the task stops.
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
		return crex.Wrap(ErrContainer, err)
	}
	return nil
}

// Removes the container's writable snapshot and its lease.
//
// A snapshot or lease that no longer exists is not an error. Fails with an
// error wrapping [agent.ErrContainerStarted] when the container is started.
func (c *container) remove(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.task != nil {
		return crex.Newf(agent.ErrContainerStarted, "container %q is started", c.id)
	}
	ctx = namespaces.WithNamespace(ctx, c.namespace)
	if err := c.conn.SnapshotService(c.snapshotter).Remove(ctx, c.snapshotID); err != nil && !errdefs.IsNotFound(err) {
		return crex.Wrap(ErrContainer, err)
	}
	if c.leaseID != "" {
		if err := c.conn.LeasesService().Delete(ctx, leases.Lease{ID: c.leaseID}); err != nil && !errdefs.IsNotFound(err) {
			return crex.Wrap(ErrContainer, err)
		}
	}
	return nil
}
