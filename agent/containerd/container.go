package containerd

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"sync"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/leases"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/containerd/errdefs"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/agent/containerd/netns"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
)

// A container with a writable snapshot that persists between runs.
//
// The snapshot is a writable layer over the image the container was created
// from. A worker's container runs its image's command, from [container.start]
// until [container.stop]. A container of a lease, such as one a build uses,
// runs only while [container.exec] runs a command in it. Between commands,
// [container.importFiles] can add files. Everything commands and imports
// change stays in the snapshot, which [container.commit] turns into a new
// image and [container.delete] deletes.
type container struct {
	id           agent.ContainerID                    // The container's identity.
	lease        agent.LeaseID                        // Lease that holds the container; empty for a blueprint's workers.
	namespace    string                               // Containerd namespace for all operations.
	cgroupParent string                               // Cgroup path the container's own cgroup is created under.
	leaseID      string                               // Lease protecting the snapshot and build content from GC.
	conn         *containerd.Client                   // Containerd connection borrowed from the creating Client.
	img          containerd.Image                     // Image the container was created from.
	config       *ocispec.ImageConfig                 // Configuration of the image a commit creates; nil means use img's configuration.
	snapshotID   string                               // Key of the active writable snapshot in the store.
	snapshotter  string                               // Snapshotter name ("overlayfs").
	ids          idBlock                              // Block of IDs the container's IDs map onto.
	pool         *idPool                              // Pool ids goes back to when the container is deleted; nil when ids belongs to a worker.
	spec         func(agent.ExecOptions) oci.SpecOpts // Options added to the specification of each of the container's processes, for the options it starts with; nil for none.
	opts         agent.ExecOptions                    // Process settings each of the container's main processes starts with.
	network      network                              // The network namespace each of the container's processes joins.
	links        *netns.Conn                          // The instance's routing netlink, borrowed from the agent, through which the network's link is deleted.
	holds        []*concession                        // Concessions of the instance the container holds; nil for none.
	mu           sync.Mutex                           // Serializes operations on the container.
	ctr          containerd.Container                 // Container record while running; nil when stopped.
	task         containerd.Task                      // Main task (PID 1) while running; nil when stopped.
	exitCh       <-chan containerd.ExitStatus         // Exit status channel from task.Wait; nil when stopped.
}

// Creates a container from the image in the agent's namespace.
//
// The container gets a persistent writable snapshot with the image as parent,
// and a block of IDs of its own, which goes back to the pool when it is deleted.
// Each command executed in it starts from the baseline specification, relaxed
// by profile, with opts applied. The lease also holds the image, so the image
// stays while the container exists. Fails with [agent.ErrInvalidContainerInfo]
// when image, profile, or opts is not valid ([agent.ContainerInfo.Validate]),
// [agent.ErrLeaseNotFound] when there is no such lease, [agent.ErrImageNotFound]
// when the store has no such image, and [ErrContainer] when every block of IDs
// is held.
func (a *Agent) CreateContainer(ctx context.Context, lease agent.LeaseID, image agent.ImageID, profile bundle.Profile, opts agent.ExecOptions) (_ agent.ContainerID, err error) {
	defer describe(&err, "failed to create a container from image %s", image)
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
	ids, err := a.ids.acquire()
	if err != nil {
		return "", err
	}
	ctr, err := a.createContainer(ctx, image, opts, ids, profiles[profile], placement{})
	if err != nil {
		a.ids.release(ids)
		return "", err
	}
	ctr.pool = a.ids
	ctr.lease = lease
	a.mu.Lock()
	defer a.mu.Unlock()
	l, ok := a.leases[lease]
	if !ok {
		if err := ctr.delete(context.WithoutCancel(ctx)); err != nil {
			// Prune deletes what is left at the next start.
			logHandledFailure(ctx, "failed to delete a container whose lease was deleted", err, "container", ctr.id)
		}
		return "", crex.Newf(agent.ErrLeaseNotFound, "lease %q was deleted while the container was created", lease)
	}
	l.containers[ctr.id] = struct{}{}
	l.images[image] = struct{}{}
	a.containers[ctr.id] = ctr
	slog.DebugContext(ctx, "container created",
		"container", ctr.id,
		"image", image,
		"lease", lease,
	)
	return ctr.id, nil
}

// Deletes the container and its writable snapshot.
func (a *Agent) DeleteContainer(ctx context.Context, id agent.ContainerID) (err error) {
	defer describe(&err, "failed to delete container %s", id)
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return err
	}
	ctr, release, err := a.container(id)
	if err != nil {
		return err
	}
	defer release()
	if err := ctr.delete(ctx); err != nil {
		return err
	}
	a.mu.Lock()
	delete(a.containers, id)
	if l, ok := a.leases[ctr.lease]; ok {
		delete(l.containers, id)
	}
	a.mu.Unlock()
	slog.DebugContext(ctx, "container deleted", "container", id)
	return nil
}

// Deletes every container, writable snapshot, image, and containerd lease an
// earlier run left in the agent's namespace.
//
// The Agent keeps its leases and containers only in memory, so after cruxd
// restarts nothing can reach what an earlier run left behind. Every image in
// the agent's namespace belongs to a lease, so the images go too. Must run
// before any lease is created. Running containers are killed. Blueprints live
// in other namespaces and are not affected.
func (a *Agent) Prune(ctx context.Context) (err error) {
	defer describe(&err, "failed to prune what an earlier agent left")
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return err
	}
	ctx = namespaces.WithNamespace(ctx, a.namespace)
	if err := a.deleteAllContainers(ctx); err != nil {
		return err
	}
	return a.deleteAllImages(ctx)
}

// Returns the container created with [Agent.CreateContainer] with identity
// id, with its lease marked in use until the returned function is called.
//
// Fails with [agent.ErrContainerNotFound] when there is no such container.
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
		// A blueprint's workers belong to no lease, so there is nothing to release.
	}, nil
}

// Creates a container from the image, with its IDs mapped onto ids, and relaxes
// it by p for the worker at placement pl, if it has one.
//
// The container lives in the containerd namespace of that worker's blueprint,
// or in the agent's own when pl has no worker. Its cgroup is created when it
// starts, below the worker's cgroup or the agent's namespace's. It gets a
// network namespace of its own, which holds nothing until a relaxation adds
// to it. The profile is compiled before anything is created, so a profile that
// cannot relax the container fails first. Its main process starts from the
// baseline specification, relaxed by p, with opts applied.
func (a *Agent) createContainer(ctx context.Context, image agent.ImageID, opts agent.ExecOptions, ids idBlock, p profile, pl placement) (*container, error) {
	namespace, cgroupParent := pl.home(a.namespace)
	ctx = namespaces.WithNamespace(ctx, namespace)
	img, err := a.unpackedImage(ctx, image)
	if err != nil {
		return nil, err
	}
	rel, err := p(a, img, pl)
	if err != nil {
		return nil, crex.Wrap(ErrContainer, err)
	}
	lease, snapshotID, err := a.leasedSnapshot(ctx, img, ids)
	if err != nil {
		return nil, err
	}
	ctr := &container{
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
		links:        a.links,
	}
	if err := a.relax(ctx, ctr, rel); err != nil {
		if delErr := ctr.delete(context.WithoutCancel(ctx)); delErr != nil {
			// What is left is deleted when the agent next opens.
			logHandledFailure(ctx, "failed to delete a container that could not be relaxed", delErr, "container", ctr.id)
		}
		return nil, err
	}
	return ctr, nil
}

// Gives the container a network namespace of its own and applies rel to it.
//
// The namespace is part of the baseline and holds nothing until rel adds to it.
// The network options run first, in order, and the container then acquires the
// instance's concessions. The specification's relaxations are kept for later,
// since they apply each time a process starts. When relaxing fails, the caller
// deletes the container, which undoes whatever was applied.
func (a *Agent) relax(ctx context.Context, ctr *container, rel relaxations) error {
	n, err := a.createNetwork(ctx)
	if err != nil {
		return crex.Wrap(ErrContainer, err)
	}
	ctr.network = n
	for _, opt := range rel.network {
		if err := opt(ctx, a, &ctr.network); err != nil {
			return crex.Wrap(ErrContainer, err)
		}
	}
	if err := ctr.acquire(rel.concessions...); err != nil {
		return crex.Wrap(ErrContainer, err)
	}
	ctr.spec = rel.spec
	return nil
}

// Has the container hold each of the instance's concessions until it is
// deleted ([container.releaseAll]).
//
// When one cannot be acquired, those before it stay held, and deleting the
// container releases them.
func (c *container) acquire(concessions ...*concession) error {
	for _, s := range concessions {
		if err := s.acquire(c); err != nil {
			return err
		}
		c.holds = append(c.holds, s)
	}
	return nil
}

// Releases every concession of the instance the container holds, even when
// taking one back fails.
func (c *container) releaseAll() error {
	var errs []error
	for _, s := range c.holds {
		errs = append(errs, s.release(c))
	}
	c.holds = nil
	return errors.Join(errs...)
}

// Deletes the container's network, its writable snapshot, and its lease,
// releases the instance's concessions it holds, and returns its block of
// IDs to the pool when the block is the container's own.
//
// No process runs as the block's IDs once the container is not running, so the
// block goes back first. A snapshot or lease that no longer exists is not an
// error. A worker's container must be stopped first.
func (c *container) delete(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.task != nil {
		return crex.Fail(ErrContainer).
			Reason("container %q is running", c.id).
			Blame(crex.BlameDeveloper).
			Err()
	}
	if c.pool != nil {
		c.pool.release(c.ids)
		c.pool = nil
	}
	err := errors.Join(c.network.delete(ctx, c.links), c.releaseAll())
	c.network = network{}
	if err != nil {
		return crex.Wrap(ErrContainer, err)
	}
	ctx = namespaces.WithNamespace(ctx, c.namespace)
	if err := c.conn.SnapshotService(c.snapshotter).Remove(ctx, c.snapshotID); err != nil && !errdefs.IsNotFound(err) {
		return crex.Wrapf(ErrContainer, err, "the container's writable snapshot could not be deleted")
	}
	if c.leaseID != "" {
		if err := c.conn.LeasesService().Delete(ctx, leases.Lease{ID: c.leaseID}); err != nil && !errdefs.IsNotFound(err) {
			return crex.Wrapf(ErrContainer, err, "the container's lease could not be deleted")
		}
	}
	return nil
}
