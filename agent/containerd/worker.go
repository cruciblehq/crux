package containerd

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"

	"github.com/cruciblehq/crux/companion"
	"github.com/cruciblehq/crux/crex"
)

// Starts each of the blueprint's workers, with no restarts counted, and stops
// at the first that fails to start.
func (a *Agent) startAllWorkers(ctx context.Context, b *blueprint) error {
	for _, pl := range b.allWorkers() {
		pl.w.mu.Lock()
		pl.w.restarts = 0
		pl.w.mu.Unlock()
		if err := a.startWorker(pl.withLogAttrs(ctx), pl); err != nil {
			return err
		}
	}
	return nil
}

// Starts the worker in a new container, in a cgroup below the worker's cgroup.
//
// The worker's socket is opened when the worker first starts. The container
// gets the baseline and the profile the blueprint's plan names for the
// worker, and nothing else.
func (a *Agent) startWorker(ctx context.Context, pl placement) error {
	if err := a.openSocket(pl); err != nil {
		return pl.at(crex.Wrap(ErrBlueprint, err))
	}
	ctr, err := a.runWorker(ctx, pl)
	if err != nil {
		return err
	}
	pl.w.setRunning(ctr, a.firewallNetwork(ctr))
	slog.DebugContext(ctx, "worker started",
		"link", ctr.network.link,
		"addresses", ctr.network.addrs,
	)
	return nil
}

// Creates and starts a container for the worker, with the profile the
// blueprint's plan names for it.
//
// The worker learns the container's cgroup before the container starts, so a
// report the container sends the moment it starts is not lost.
func (a *Agent) runWorker(ctx context.Context, pl placement) (*container, error) {
	w := pl.w
	ctr, err := a.createContainer(ctx, pl.b.images[pl.rp.desc.Service], w.opts, w.ids, profiles[w.desc.Profile], pl)
	if err != nil {
		return nil, pl.at(crex.Wrap(ErrBlueprint, err))
	}
	id := newRecordID()
	w.setContainerCgroup(containerCgroup(w.cgroup, id))
	if err := ctr.start(ctx, id); err != nil {
		w.setContainerCgroup("")
		_ = ctr.delete(context.WithoutCancel(ctx))
		return nil, pl.at(crex.Wrap(ErrBlueprint, err))
	}
	return ctr, nil
}

// Stops the worker's container, if it has one, and deletes it.
//
// The worker counts as having no network and not being ready from the start,
// so the firewall stops sending it connections before the container goes.
func (a *Agent) discardWorker(ctx context.Context, w *station) error {
	if w.ctr == nil {
		return nil
	}
	w.mu.Lock()
	w.network = network{}
	w.running = false
	w.container = ""
	w.readiness = companion.WorkerReadinessStarting
	w.mu.Unlock()
	if err := w.ctr.stop(ctx); err != nil {
		return err
	}
	err := w.ctr.delete(ctx)
	w.ctr = nil
	return err
}

// Stops all of a blueprint's workers and cleans up after them.
//
// Supervision stops first, and the blueprint's endpoints are taken out of the
// firewall. Then each worker's container is stopped and deleted, its socket
// closed, and finally the blueprint's subnet is freed and its cgroups deleted.
// Cleanup carries on even when ctx ends or the firewall cannot be updated.
func (a *Agent) stopAllWorkers(ctx context.Context, b *blueprint) error {
	b.stopSupervision()
	a.setEndpoints(ctx, b, nil)
	firewallErr := a.updateFirewall(ctx)
	ctx = context.WithoutCancel(ctx)
	for _, pl := range b.allWorkers() {
		if err := a.stopWorker(pl.withLogAttrs(ctx), pl.w); err != nil {
			return errors.Join(firewallErr, pl.at(err))
		}
	}
	b.subnet = netip.Prefix{}
	return errors.Join(firewallErr, deleteNamespaceCgroup(b.namespace))
}

// Stops and deletes the worker's container, and closes its socket.
func (a *Agent) stopWorker(ctx context.Context, w *station) error {
	if err := a.discardWorker(ctx, w); err != nil {
		return err
	}
	if err := a.closeSocket(w); err != nil {
		return err
	}
	slog.DebugContext(ctx, "worker stopped")
	return nil
}
