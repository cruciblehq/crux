package containerd

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"

	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/errdefs"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// Recovery of the failures of removing leases that their clients ended.
const recoveryLease = "Restart cruxd, which removes the containers and images that leases left behind."

// The images and containers of one piece of work.
//
// A lease is in use while a request that names it, or one of its containers
// or images, is in progress.
type lease struct {
	containers map[agent.ContainerID]struct{} // Containers created into the lease.
	images     map[agent.ImageID]struct{}     // Images imported, committed, or used to create containers in the lease.
	inUse      int                            // Requests in progress that use the lease.
	ended      bool                           // Whether the context that created the lease ended, so it is removed once not in use.
}

// Creates a lease that lasts until [Agent.RemoveLease] removes it or ctx ends.
//
// When ctx ends, the lease is removed at once, or, while requests use it,
// when the last of them ends.
func (a *Agent) CreateLease(ctx context.Context) (_ agent.LeaseID, err error) {
	defer describe(&err, "cannot create a lease")
	if err := a.checkOpen(); err != nil {
		return "", err
	}
	id := agent.LeaseID(rand.Text())
	a.mu.Lock()
	a.leases[id] = &lease{
		containers: make(map[agent.ContainerID]struct{}),
		images:     make(map[agent.ImageID]struct{}),
	}
	a.mu.Unlock()
	context.AfterFunc(ctx, func() {
		a.endLease(id)
	})
	return id, nil
}

// Removes the lease with its containers and images.
//
// Running containers are stopped first. An image that another lease also
// holds stays. Every container and image is attempted, and every failure is
// returned. Fails with [agent.ErrLeaseNotFound] when there
// is no such lease.
func (a *Agent) RemoveLease(ctx context.Context, id agent.LeaseID) (err error) {
	defer describe(&err, "cannot remove lease %s", id)
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return err
	}
	ctrs, imgs, err := a.detachLease(id)
	if err != nil {
		return err
	}
	var errs []error
	for _, ctr := range ctrs {
		errs = append(errs, discardContainer(ctx, ctr))
	}
	nsCtx := namespaces.WithNamespace(ctx, a.namespace)
	for _, img := range imgs {
		if err := a.conn.ImageService().Delete(nsCtx, string(img)); err != nil && !errdefs.IsNotFound(err) {
			errs = append(errs, crex.Wrapf(ErrContainer, err, "image %s could not be deleted", img))
		}
	}
	return errors.Join(errs...)
}

// Forgets the lease id with its containers, and returns them with the images
// of the lease that no other lease holds.
//
// Fails with [agent.ErrLeaseNotFound] when there is no such
// lease.
func (a *Agent) detachLease(id agent.LeaseID) ([]*container, []agent.ImageID, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	l, ok := a.leases[id]
	if !ok {
		return nil, nil, crex.Newf(agent.ErrLeaseNotFound, "lease %q is not on the instance", id)
	}
	delete(a.leases, id)
	ctrs := make([]*container, 0, len(l.containers))
	for cid := range l.containers {
		if ctr, ok := a.containers[cid]; ok {
			ctrs = append(ctrs, ctr)
			delete(a.containers, cid)
		}
	}
	var imgs []agent.ImageID
	for img := range l.images {
		if !a.imageHeld(img) {
			imgs = append(imgs, img)
		}
	}
	return ctrs, imgs, nil
}

// Stops ctr when it is running, then removes it.
func discardContainer(ctx context.Context, ctr *container) error {
	if err := ctr.stop(ctx); err != nil && !errors.Is(err, agent.ErrContainerNotRunning) {
		return err
	}
	return ctr.remove(ctx)
}

// Whether a lease holds the image. The caller holds a.mu.
func (a *Agent) imageHeld(img agent.ImageID) bool {
	for _, l := range a.leases {
		if _, ok := l.images[img]; ok {
			return true
		}
	}
	return false
}

// Marks the lease id in use until the returned function is called.
//
// Fails with [agent.ErrLeaseNotFound] when there is no such
// lease, or when it ended.
func (a *Agent) useLease(id agent.LeaseID) (func(), error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	l, ok := a.leases[id]
	if !ok || l.ended {
		return nil, crex.Newf(agent.ErrLeaseNotFound, "lease %q is not on the instance", id)
	}
	return a.use(id, l), nil
}

// Marks every lease that holds the image in use until the returned function
// is called.
//
// Leases that ended count too, so their images stay while the request reads them.
func (a *Agent) useImage(img agent.ImageID) func() {
	a.mu.Lock()
	defer a.mu.Unlock()
	var releases []func()
	for id, l := range a.leases {
		if _, ok := l.images[img]; ok {
			releases = append(releases, a.use(id, l))
		}
	}
	return func() {
		for _, release := range releases {
			release()
		}
	}
}

// Marks l, the lease id, in use until the returned function is called. The
// last request to use a lease that ended removes it. The caller holds a.mu.
func (a *Agent) use(id agent.LeaseID, l *lease) func() {
	l.inUse++
	return func() {
		a.mu.Lock()
		l.inUse--
		remove := l.ended && l.inUse == 0
		a.mu.Unlock()
		if remove {
			a.removeEndedLease(id)
		}
	}
}

// Adds the image to the images lease id holds, if the lease still exists.
func (a *Agent) holdImage(id agent.LeaseID, img agent.ImageID) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if l, ok := a.leases[id]; ok {
		l.images[img] = struct{}{}
	}
}

// Marks the lease id ended, since the context that created it ended, and
// removes it unless a request uses it. The last such request removes it then.
func (a *Agent) endLease(id agent.LeaseID) {
	a.mu.Lock()
	l, ok := a.leases[id]
	if ok {
		l.ended = true
	}
	remove := ok && l.inUse == 0
	a.mu.Unlock()
	if remove {
		a.removeEndedLease(id)
	}
}

// Removes the lease id, which ended, logging a failure.
//
// A lease removed meanwhile, or an agent closed meanwhile, is not a failure:
// cruxd removes what is left at its next start.
func (a *Agent) removeEndedLease(id agent.LeaseID) {
	err := crex.Catch(func() error {
		return a.RemoveLease(context.Background(), id)
	})
	switch {
	case err == nil:
		slog.Info("lease removed after its client ended it", "lease", id)
	case errors.Is(err, agent.ErrLeaseNotFound), errors.Is(err, agent.ErrClosed):
	default:
		logFailure("cannot remove a lease its client ended", recoveryLease, err, "lease", id)
	}
}
