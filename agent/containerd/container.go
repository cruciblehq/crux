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
	"github.com/containerd/containerd/v2/core/snapshots"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/containerd/errdefs"
	"github.com/opencontainers/image-spec/identity"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// Suffixes appended to random IDs when naming container records and writable
// snapshots.
const (
	containerIDSuffix   = "container" // Suffix appended to random IDs when naming container records.
	snapshotIDSuffix    = "snapshot"  // Suffix appended to random IDs when naming writable snapshots.
	emptySnapshotSuffix = "empty"     // Suffix appended to random IDs when naming the empty parents of snapshots.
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
	id           agent.ContainerID            // The container's identity.
	lease        agent.LeaseID                // Lease that holds the container; empty for the workers of blueprints.
	namespace    string                       // Containerd namespace for all operations.
	cgroupParent string                       // Cgroup path the container's own cgroup is created under.
	leaseID      string                       // Lease protecting the snapshot and build content from GC.
	conn         *containerd.Client           // Containerd connection borrowed from the creating Client.
	img          containerd.Image             // Image the container was created from.
	config       *ocispec.ImageConfig         // Configuration of the image a commit creates; nil means use img's configuration.
	snapshotID   string                       // Key of the active writable snapshot in the store.
	snapshotter  string                       // Snapshotter name ("overlayfs").
	ids          idBlock                      // Block of IDs the container's IDs map onto.
	pool         *idBlocks                    // Pool ids goes back to when the container is removed; nil when ids belongs to a worker.
	profile      agent.Profile                // What the container's baseline is relaxed for; none for workers.
	opts         agent.ExecOptions            // Process settings the main process starts with.
	mounts       []specs.Mount                // Mounts added to the main process's specification; nil for none.
	netns        string                       // Path of the network namespace the main process joins; empty for a new one.
	mu           sync.Mutex                   // Serializes operations on the container.
	ctr          containerd.Container         // Container record while running; nil when stopped.
	task         containerd.Task              // Main task (PID 1) while running; nil when stopped.
	exitCh       <-chan containerd.ExitStatus // Exit status channel from task.Wait; nil when stopped.
}

// Creates a container from the image in the agent's namespace.
//
// The container gets a persistent writable snapshot with the image as parent,
// and a block of IDs of its own, which goes back to the pool when it removed.
// Its main process starts from the baseline specification, relaxed by profile,
// with opts applied. The lease also holds the image, so the image stays while
// the container exists. Fails with [agent.ErrInvalidContainerInfo] when image,
// profile, or opts is not valid ([agent.ContainerInfo.Validate]),
// [agent.ErrLeaseNotFound] when there is no such lease,
// [agent.ErrImageNotFound] when the store has no such image, and [ErrContainer]
// when every block of IDs is held.
func (a *Agent) CreateContainer(ctx context.Context, lease agent.LeaseID, image agent.ImageID, profile agent.Profile, opts agent.ExecOptions) (_ agent.ContainerID, err error) {
	defer describe(&err, "cannot create a container from image %s", image)
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return "", err
	}
	info := agent.ContainerInfo{
		Image:   image,
		Profile: profile,
		Options: opts,
	}
	if err := info.Validate(); err != nil {
		return "", err
	}
	release, err := a.useLease(lease)
	if err != nil {
		return "", err
	}
	defer release()
	ids, err := a.ids.take()
	if err != nil {
		return "", err
	}
	ctr, err := a.createContainer(ctx, a.namespace, namespaceCgroup(a.namespace), image, opts, nil, ids)
	if err != nil {
		a.ids.release(ids)
		return "", err
	}
	ctr.pool = a.ids
	ctr.profile = profile
	ctr.lease = lease
	a.mu.Lock()
	defer a.mu.Unlock()
	l, ok := a.leases[lease]
	if !ok {
		if err := ctr.remove(context.WithoutCancel(ctx)); err != nil {
			// Prune removes what is left at the next start.
			slog.Debug("container of a removed lease was not removed", "error", err)
		}
		return "", crex.Newf(agent.ErrLeaseNotFound, "lease %q was removed while the container was created", lease)
	}
	l.containers[ctr.id] = struct{}{}
	l.images[image] = struct{}{}
	a.containers[ctr.id] = ctr
	return ctr.id, nil
}

// Starts the container's main process.
//
// Fails with [agent.ErrContainerRunning] when the container
// is running.
func (a *Agent) StartContainer(ctx context.Context, id agent.ContainerID) (err error) {
	defer describe(&err, "cannot start container %s", id)
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return err
	}
	ctr, release, err := a.container(id)
	if err != nil {
		return err
	}
	defer release()
	return ctr.start(ctx)
}

// Stops the container's main process.
//
// Fails with [agent.ErrContainerNotRunning] when the
// container is not running.
func (a *Agent) StopContainer(ctx context.Context, id agent.ContainerID) (err error) {
	defer describe(&err, "cannot stop container %s", id)
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return err
	}
	ctr, release, err := a.container(id)
	if err != nil {
		return err
	}
	defer release()
	return ctr.stop(ctx)
}

// Removes the container and its writable snapshot.
//
// Fails with [agent.ErrContainerRunning] when the container
// is running.
func (a *Agent) RemoveContainer(ctx context.Context, id agent.ContainerID) (err error) {
	defer describe(&err, "cannot remove container %s", id)
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return err
	}
	ctr, release, err := a.container(id)
	if err != nil {
		return err
	}
	defer release()
	if err := ctr.remove(ctx); err != nil {
		return err
	}
	a.mu.Lock()
	delete(a.containers, id)
	if l, ok := a.leases[ctr.lease]; ok {
		delete(l.containers, id)
	}
	a.mu.Unlock()
	return nil
}

// Removes every container, writable snapshot, image, and containerd lease an
// earlier run left in the agent's namespace.
//
// The Agent keeps its leases and containers only in memory, so after cruxd
// restarts nothing can reach what an earlier run left behind. Every image in
// the agent's namespace belongs to a lease, so the images go too. Must run
// before any lease is created. Running containers are killed. Blueprints live
// in other namespaces and are not affected.
func (a *Agent) Prune(ctx context.Context) (err error) {
	defer describe(&err, "cannot prune what an earlier agent left")
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return err
	}
	ctx = namespaces.WithNamespace(ctx, a.namespace)
	if err := a.removeAllContainers(ctx); err != nil {
		return err
	}
	return a.removeAllImages(ctx)
}

// Returns the container created with [Agent.CreateContainer] with identity
// id, with its lease marked in use until the returned function is called.
//
// Fails with [agent.ErrContainerNotFound] when there is no
// such container.
func (a *Agent) container(id agent.ContainerID) (*container, func(), error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	ctr, ok := a.containers[id]
	if !ok {
		return nil, nil, crex.Newf(agent.ErrContainerNotFound, "container %q is not on the instance", id)
	}
	if l, ok := a.leases[ctr.lease]; ok {
		return ctr, a.use(ctr.lease, l), nil
	}
	return ctr, func() {
		// The workers of blueprints belong to no lease, so there is nothing to release.
	}, nil
}

// Creates a container from the image in namespace, with its IDs mapped onto ids.
//
// The container's cgroup is created under cgroupParent when it starts. Its
// main process starts from the baseline specification, with opts applied and
// mounts added. See [Agent.CreateContainer] for the rest.
func (a *Agent) createContainer(ctx context.Context, namespace, cgroupParent string, image agent.ImageID, opts agent.ExecOptions, mounts []specs.Mount, ids idBlock) (*container, error) {
	ctx = namespaces.WithNamespace(ctx, namespace)
	img, err := a.unpackedImage(ctx, image)
	if err != nil {
		return nil, err
	}
	lease, snapshotID, err := a.leasedSnapshot(ctx, img, ids)
	if err != nil {
		return nil, err
	}
	return &container{
		id:           agent.ContainerID(rand.Text()),
		conn:         a.conn,
		namespace:    namespace,
		cgroupParent: cgroupParent,
		leaseID:      lease.ID,
		img:          img,
		snapshotID:   snapshotID,
		snapshotter:  overlayfsSnapshotter,
		ids:          ids,
		opts:         opts,
		mounts:       mounts,
	}, nil
}

// Returns image from the namespace of ctx, with its layers unpacked.
func (a *Agent) unpackedImage(ctx context.Context, image agent.ImageID) (containerd.Image, error) {
	img, err := a.image(ctx, image)
	if err != nil {
		return nil, err
	}
	// Unpack is idempotent; safe to call even when layers are already present.
	if err := img.Unpack(ctx, overlayfsSnapshotter); err != nil {
		return nil, crex.Wrapf(ErrContainer, err, "the layers of image %s could not be unpacked", image)
	}
	return img, nil
}

// Prepares a writable snapshot for img under a new lease, with its files
// mapped onto ids, and returns the lease and the snapshot's key.
//
// The lease keeps the snapshot and its content alive for the container's
// lifetime. No container record references the snapshot until the container
// starts, so without a lease the garbage collector can remove it (and with it
// its directory on disk), which later breaks layer application.
func (a *Agent) leasedSnapshot(ctx context.Context, img containerd.Image, ids idBlock) (leases.Lease, string, error) {
	lease, err := a.conn.LeasesService().Create(ctx, leases.WithRandomID())
	if err != nil {
		return leases.Lease{}, "", crex.Wrapf(ErrContainer, err, "could not create lease")
	}
	snapshotID, err := a.prepareSnapshot(leases.WithLease(ctx, lease.ID), img, ids)
	if err != nil {
		_ = a.conn.LeasesService().Delete(ctx, lease)
		return leases.Lease{}, "", err
	}
	return lease, snapshotID, nil
}

// Prepares a new writable snapshot for img, with its files mapped onto ids,
// and returns its key.
//
// Computes the chain ID from img's diff IDs, then calls Prepare on the
// overlayfs snapshotter with that chain ID as parent. The snapshotter mounts
// the image's layers with the image's IDs mapped onto ids, so no file is
// changed and the layers stay shared. The container keeps the returned key,
// and [container.remove] removes the snapshot.
func (a *Agent) prepareSnapshot(ctx context.Context, img containerd.Image, ids idBlock) (string, error) {
	diffIDs, err := img.RootFS(ctx)
	if err != nil {
		return "", crex.Wrapf(ErrContainer, err, "could not read image rootfs")
	}
	parent := identity.ChainID(diffIDs).String()
	if parent == "" {
		if parent, err = a.prepareEmptyParent(ctx); err != nil {
			return "", err
		}
	}

	snapshotID := fmt.Sprintf("%s-%s", rand.Text(), snapshotIDSuffix)
	mapped := snapshots.WithLabels(ids.snapshotLabels())
	if _, err := a.conn.SnapshotService(overlayfsSnapshotter).Prepare(ctx, snapshotID, parent, mapped); err != nil {
		return "", crex.Wrapf(ErrContainer, err, "the container's writable snapshot could not be prepared")
	}
	return snapshotID, nil
}

// Commits an empty snapshot, held by the lease of ctx, and returns its key.
//
// Works as a parent of the snapshot for a container whose image has no layers.
// A snapshot without a parent is bound to its directory with the container's
// IDs mapped, which the instance's root cannot create files through. With a
// parent, the snapshotter uses an overlay, as for every other container. The
// container's own files are then in its upper directory, with the IDs of its
// block, and the instance's root writes there directly.
func (a *Agent) prepareEmptyParent(ctx context.Context) (string, error) {
	sn := a.conn.SnapshotService(overlayfsSnapshotter)
	key := fmt.Sprintf("%s-%s", rand.Text(), emptySnapshotSuffix)
	active := fmt.Sprintf("%s-%s", key, snapshotIDSuffix)
	if _, err := sn.Prepare(ctx, active, ""); err != nil {
		return "", crex.Wrapf(ErrContainer, err, "an empty snapshot could not be prepared")
	}
	if err := sn.Commit(ctx, key, active); err != nil {
		_ = sn.Remove(ctx, active)
		return "", crex.Wrapf(ErrContainer, err, "an empty snapshot could not be committed")
	}
	return key, nil
}

// Starts the container's main process.
//
// The process command is derived from the image's Entrypoint and Cmd fields.
// If the image has neither, a command that only keeps the container alive runs
// instead, so commands can still be executed with [container.exec]. The
// environment, working directory, and user from the container's options apply
// to the main process. Fails with [agent.ErrContainerRunning]
// when the container is running.
func (c *container) start(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.task != nil {
		return crex.Newf(agent.ErrContainerRunning, "container %q is running", c.id)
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

// Returns the options that build the OCI specification of container record id.
//
// The options apply in order, and each changes what the ones before it set:
//
//   - the baseline ([withNothingAllowed]), which allows nothing;
//   - the image's command, environment, and working directory, the rootfs and
//     cgroup paths, the mapping of the container's IDs onto its block, and a
//     process that keeps the container alive when the image has no command;
//   - the relaxations every container gets ([withRelaxationsToRun]);
//   - the network namespace the agent created for the container, if any;
//   - the main process's options, and what the container's profile grants
//     ([container.grants]);
//   - the mounts the container was created with, such as a worker's socket.
func (c *container) specOpts(id string) []oci.SpecOpts {
	opts := []oci.SpecOpts{
		withNothingAllowed(),
		withImageCommand(c.img),
		withRootfsAndCgroupPaths(containerCgroup(c.cgroupParent, id)),
		withIDsMappedOnto(c.ids),
		withKeepAliveCommand(),
		withRelaxationsToRun(c.img),
	}
	if c.netns != "" {
		opts = append(opts, oci.WithLinuxNamespace(specs.LinuxNamespace{
			Type: specs.NetworkNamespace,
			Path: c.netns,
		}))
	}
	opts = append(opts, c.grants()...)
	if len(c.mounts) > 0 {
		opts = append(opts, oci.WithMounts(c.mounts))
	}
	return opts
}

// Returns the options that set the main process's options and grant what the
// container's profile grants ([profileGrants]).
func (c *container) grants() []oci.SpecOpts {
	return append([]oci.SpecOpts{withProcessOptions(c.opts)}, profileGrants[c.profile].specOpts()...)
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
// [container.exec] are preserved. Fails with
// [agent.ErrContainerNotRunning] when the container is not running.
func (c *container) stop(ctx context.Context) error {
	c.mu.Lock()
	task, ctr, exitCh := c.task, c.ctr, c.exitCh
	c.task, c.ctr, c.exitCh = nil, nil, nil
	c.mu.Unlock()

	if task == nil {
		return crex.Newf(agent.ErrContainerNotRunning, "container %q is not running", c.id)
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

// Stops task and removes it.
//
// Sends SIGTERM and waits up to [stopGraceTimeout] for exitCh to report the
// exit before sending SIGKILL. A task that has already exited is only removed.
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

// Removes the container's writable snapshot and its lease, and returns its
// block of IDs to the pool when the block is the container's own.
//
// No process runs as the block's IDs once the container is not running, so the
// block goes back first. A snapshot or lease that no longer exists is not an
// error. Fails with [agent.ErrContainerRunning] when the container is running.
func (c *container) remove(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.task != nil {
		return crex.Newf(agent.ErrContainerRunning, "container %q is running", c.id)
	}
	if c.pool != nil {
		c.pool.release(c.ids)
		c.pool = nil
	}
	ctx = namespaces.WithNamespace(ctx, c.namespace)
	if err := c.conn.SnapshotService(c.snapshotter).Remove(ctx, c.snapshotID); err != nil && !errdefs.IsNotFound(err) {
		return crex.Wrapf(ErrContainer, err, "the container's writable snapshot could not be removed")
	}
	if c.leaseID != "" {
		if err := c.conn.LeasesService().Delete(ctx, leases.Lease{ID: c.leaseID}); err != nil && !errdefs.IsNotFound(err) {
			return crex.Wrapf(ErrContainer, err, "the container's lease could not be deleted")
		}
	}
	return nil
}
