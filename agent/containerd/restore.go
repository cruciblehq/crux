package containerd

import (
	"context"
	"log/slog"

	"github.com/cruciblehq/crux/crex"
)

// Creates again every blueprint whose record is in the blueprint directory,
// and starts those whose record says they are running.
//
// Must run once when the agent starts, before any other blueprint operation.
// Containers, leases, and writable snapshots left in the namespace of each
// blueprint with a record are deleted first, so every worker starts from its
// image with a new writable layer. Blueprint namespaces with no record are
// deleted. An image missing from a blueprint's store is pulled again without
// a token. A worker that fails to start is retried like one that exits.
func (a *Agent) Restore(ctx context.Context) (err error) {
	defer describe(&err, "failed to restore the blueprints")
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return err
	}
	a.blueprintOps.Lock()
	defer a.blueprintOps.Unlock()

	records, err := readAllBlueprintRecords(a.blueprintDir)
	if err != nil {
		return err
	}
	restored := make([]*blueprint, 0, len(records))
	kept := make(map[string]bool, len(records))
	for _, rec := range records {
		ns, err := a.blueprintNamespace(rec.ID)
		if err != nil {
			return err
		}
		b := a.newBlueprint(rec.ID, ns, rec.Info, rec.Images)
		restored = append(restored, b)
		kept[b.namespace] = true
	}
	if err := a.pruneBlueprintNamespaces(ctx, kept); err != nil {
		return err
	}

	for i, b := range restored {
		a.restoreBlueprint(ctx, b, records[i].Running)
	}
	return nil
}

// Puts the blueprint's images back in its store, registers the blueprint, and
// starts it when running is true.
//
// Failures are logged rather than returned. A missing image is pulled again
// later, and a worker that fails to start is retried like one that exits.
func (a *Agent) restoreBlueprint(ctx context.Context, b *blueprint, running bool) {
	ctx = crex.WithLogAttrs(ctx, "blueprint", b.id)
	a.restoreAllImages(ctx, b)
	a.mu.Lock()
	a.blueprints[b.id] = b
	a.mu.Unlock()
	slog.DebugContext(ctx, "blueprint restored", "running", running)
	if !running {
		return
	}
	if err := a.takeSubnet(ctx, b); err != nil {
		logFailure(ctx, "failed to choose a subnet for a restored blueprint", "", err)
		return
	}
	a.setEndpoints(ctx, b, newEndpointPerBoundPort(b.info, a.endpointSubnet))
	supervision, cancel := context.WithCancel(b.backgroundContext())
	b.cancel = cancel
	a.startRestoredWorkers(ctx, b)
	a.updateFirewallAfterChange(ctx)
	a.setRunning(b, true)
	a.supervise(supervision, b)
}

// Starts each of the restored blueprint's workers, logging the workers that
// fail to start, which their supervisors start again.
func (a *Agent) startRestoredWorkers(ctx context.Context, b *blueprint) {
	for _, pl := range b.allWorkers() {
		ctx := pl.withLogAttrs(ctx)
		if err := a.startWorker(ctx, pl); err != nil {
			logFailure(ctx, "failed to start a restored blueprint's worker", "", err)
		}
	}
}
