package containerd

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/errdefs"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// How often the agent looks for leases that went unused for [agent.LeaseIdleTimeout].
const leaseExpiryInterval = time.Minute

// Recovery of the failures of removing idle leases.
const recoveryLease = "Restart cruxd, which removes the containers and images that leases left behind."

// The images and containers of one piece of work.
//
// A lease is in use while a request that names it, or one of its containers
// or images, is in progress.
type lease struct {
	containers map[agent.ContainerID]struct{} // Containers created into the lease.
	images     map[agent.ImageID]struct{}     // Images imported, committed, or used to create containers in the lease.
	inUse      int                            // Requests in progress that use the lease.
	lastUsed   time.Time                      // When the last request that used the lease ended.
}

// Creates a lease.
func (a *Agent) CreateLease(_ context.Context) (agent.LeaseID, error) {
	if err := a.checkOpen(); err != nil {
		return "", err
	}
	id := agent.LeaseID(rand.Text())
	a.mu.Lock()
	a.leases[id] = &lease{
		containers: make(map[agent.ContainerID]struct{}),
		images:     make(map[agent.ImageID]struct{}),
		lastUsed:   time.Now(),
	}
	a.mu.Unlock()
	return id, nil
}

// Removes the lease with its containers and images.
//
// Started containers are stopped first. An image that another lease also
// holds stays. Every container and image is attempted, and every failure is
// returned. Fails with an error wrapping [agent.ErrLeaseNotFound] when there
// is no such lease.
func (a *Agent) RemoveLease(ctx context.Context, id agent.LeaseID) (err error) {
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
	is := a.conn.ImageService()
	nsCtx := namespaces.WithNamespace(ctx, a.namespace)
	for _, img := range imgs {
		if err := is.Delete(nsCtx, string(img)); err != nil && !errdefs.IsNotFound(err) {
			errs = append(errs, crex.Wrap(ErrContainer, err))
		}
	}
	return errors.Join(errs...)
}

// Forgets the lease id with its containers, and returns them with the images
// of the lease that no other lease holds.
//
// Fails with an error wrapping [agent.ErrLeaseNotFound] when there is no such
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

// Stops ctr when it is started, then removes it.
func discardContainer(ctx context.Context, ctr *container) error {
	if err := ctr.stop(ctx); err != nil && !errors.Is(err, agent.ErrContainerNotStarted) {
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
// Fails with an error wrapping [agent.ErrLeaseNotFound] when there is no such
// lease.
func (a *Agent) useLease(id agent.LeaseID) (func(), error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	l, ok := a.leases[id]
	if !ok {
		return nil, crex.Newf(agent.ErrLeaseNotFound, "lease %q is not on the instance", id)
	}
	return a.use(l), nil
}

// Marks every lease that holds the image in use until the returned function
// is called.
func (a *Agent) useImage(img agent.ImageID) func() {
	a.mu.Lock()
	defer a.mu.Unlock()
	var releases []func()
	for _, l := range a.leases {
		if _, ok := l.images[img]; ok {
			releases = append(releases, a.use(l))
		}
	}
	return func() {
		for _, release := range releases {
			release()
		}
	}
}

// Marks l in use until the returned function is called. The caller holds a.mu.
func (a *Agent) use(l *lease) func() {
	l.inUse++
	return func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		l.inUse--
		l.lastUsed = time.Now()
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

// Removes the leases that went unused for [agent.LeaseIdleTimeout], every
// [leaseExpiryInterval], until done is closed.
func (a *Agent) expireLeases(done <-chan struct{}) {
	ticker := time.NewTicker(leaseExpiryInterval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if err := crex.Catch(func() error {
				a.removeIdleLeases()
				return nil
			}); err != nil {
				logFailure("cannot remove idle leases", recoveryLease, err)
			}
		}
	}
}

// Removes the leases that are idle now, logging those that cannot be removed.
func (a *Agent) removeIdleLeases() {
	for _, id := range a.idleLeases(time.Now()) {
		if err := a.RemoveLease(context.Background(), id); err != nil {
			logFailure("cannot remove an idle lease", recoveryLease, err, "lease", id)
			continue
		}
		slog.Info("idle lease removed", "lease", id)
	}
}

// Returns the leases not in use whose last use ended at least
// [agent.LeaseIdleTimeout] before now, in a stable order.
func (a *Agent) idleLeases(now time.Time) []agent.LeaseID {
	a.mu.Lock()
	defer a.mu.Unlock()
	var idle []agent.LeaseID
	for id, l := range a.leases {
		if l.inUse == 0 && now.Sub(l.lastUsed) >= agent.LeaseIdleTimeout {
			idle = append(idle, id)
		}
	}
	slices.Sort(idle)
	return idle
}
