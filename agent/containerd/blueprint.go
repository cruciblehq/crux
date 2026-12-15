package containerd

import (
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/retry"
)

// One blueprint on the instance and the workers that run it.
//
// The blueprint's images and containers live in its own containerd namespace,
// and its cgroup holds one cgroup per slice. Each slice holds a cgroup for
// each replica in it, which holds a cgroup for each of its workers. While the
// blueprint is started, each worker is supervised by its own goroutine, which
// runs until cancel is called and is tracked by done. started is protected by
// [Agent.mu].
type blueprint struct {
	id        manifest.BlueprintID     // Identity of the blueprint.
	info      agent.BlueprintInfo      // Description the client created the blueprint from, without its token.
	images    map[string]agent.ImageID // Image of each service in the blueprint's store, by service ID.
	namespace string                   // Containerd namespace of the blueprint.
	replicas  []*replica               // Replicas, ordered by slice ID.
	started   bool                     // Whether the blueprint is started.
	cancel    context.CancelFunc       // Ends the context the supervisors run under.
	done      sync.WaitGroup           // Tracks the supervisors.
}

// One replica of a blueprint.
type replica struct {
	desc    manifest.Replica // Replica as the description gives it.
	slice   string           // ID of the slice the replica runs in.
	cgroup  string           // Cgroup path of the replica's slice, relative to the cgroup root.
	workers []*worker        // Workers in the order the replica declares them.
}

// Creates blueprint id on the instance from info, without starting it.
//
// The image of each service is put in the blueprint's store ([Agent.serviceImage]),
// and each must have an entrypoint or a command. A record of the blueprint is
// written, without its token, so [Agent.Restore] creates it again after a
// restart. The package cache is trimmed afterwards ([Agent.trimCache]). Fails
// with an error wrapping [agent.ErrBlueprintExists] when the instance has the
// blueprint, and [agent.ErrInvalidBlueprintInfo] when info is not valid.
func (a *Agent) CreateBlueprint(ctx context.Context, id manifest.BlueprintID, info agent.BlueprintInfo) (err error) {
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return err
	}
	if err := info.Validate(); err != nil {
		return err
	}
	if err := a.checkConfinement(info); err != nil {
		return err
	}
	token, err := pullTokenOf(info)
	if err != nil {
		return err
	}
	info.Token = ""
	info.TokenRegistry = ""

	a.blueprintOps.Lock()
	defer a.blueprintOps.Unlock()

	if _, err := a.blueprint(id); err == nil {
		return crex.Newf(agent.ErrBlueprintExists, "blueprint %q is on the instance", id)
	}
	b, err := a.newBlueprint(id, info, nil)
	if err != nil {
		return err
	}
	if err := a.storeBlueprint(ctx, b, token); err != nil {
		return err
	}
	a.mu.Lock()
	a.blueprints[id] = b
	a.mu.Unlock()
	a.trimCache()
	return nil
}

// Puts the image of each service of b in its store, pulled with token, and
// writes the record of b. Removes the namespace of b when either fails.
func (a *Agent) storeBlueprint(ctx context.Context, b *blueprint, token pullToken) error {
	for _, s := range b.info.Services {
		if err := a.serviceImage(ctx, b, s, token); err != nil {
			_ = a.removeBlueprintNamespace(ctx, b.namespace)
			return err
		}
	}
	if err := writeBlueprintRecord(a.blueprintDir, b.record(false)); err != nil {
		_ = a.removeBlueprintNamespace(ctx, b.namespace)
		return err
	}
	return nil
}

// Starts the workers of blueprint id.
//
// Each worker starts from its image with a fresh writable layer, in the cgroup
// of its slice, and starts again when it exits. Its record says it is started,
// so [Agent.Restore] starts it again after a restart. When a worker fails to
// start, the workers already started are stopped and the error returned. Fails
// with an error wrapping [agent.ErrBlueprintStarted] when the blueprint is started.
func (a *Agent) StartBlueprint(ctx context.Context, id manifest.BlueprintID) (err error) {
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return err
	}
	a.blueprintOps.Lock()
	defer a.blueprintOps.Unlock()

	b, err := a.blueprint(id)
	if err != nil {
		return err
	}
	if a.isStarted(b) {
		return crex.Newf(agent.ErrBlueprintStarted, "blueprint %q is started", id)
	}
	// Supervision outlives the request; it ends with StopBlueprint or Close.
	supervision, cancel := context.WithCancel(context.WithoutCancel(ctx))
	b.cancel = cancel
	if err := a.startWorkers(ctx, b); err != nil {
		_ = a.stopWorkers(ctx, b)
		return err
	}
	if err := writeBlueprintRecord(a.blueprintDir, b.record(true)); err != nil {
		_ = a.stopWorkers(ctx, b)
		return err
	}
	a.setStarted(b, true)
	a.supervise(supervision, b)
	return nil
}

// Stops the workers of blueprint id.
//
// Keeps its images and its record, which now says the blueprint is not
// started. Fails with an error wrapping [agent.ErrBlueprintNotStarted] when
// the blueprint is not started.
func (a *Agent) StopBlueprint(ctx context.Context, id manifest.BlueprintID) (err error) {
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return err
	}
	a.blueprintOps.Lock()
	defer a.blueprintOps.Unlock()

	b, err := a.blueprint(id)
	if err != nil {
		return err
	}
	if !a.isStarted(b) {
		return crex.Newf(agent.ErrBlueprintNotStarted, "blueprint %q is not started", id)
	}
	if err := writeBlueprintRecord(a.blueprintDir, b.record(false)); err != nil {
		return err
	}
	a.setStarted(b, false)
	return a.stopWorkers(ctx, b)
}

// Returns the state of blueprint id.
func (a *Agent) ReadBlueprint(_ context.Context, id manifest.BlueprintID) (agent.Blueprint, error) {
	if err := a.checkOpen(); err != nil {
		return agent.Blueprint{}, err
	}
	b, err := a.blueprint(id)
	if err != nil {
		return agent.Blueprint{}, err
	}
	return b.state(a.isStarted(b)), nil
}

// Returns the blueprints on the instance, ordered by name and version.
func (a *Agent) ListBlueprints(_ context.Context) ([]manifest.BlueprintID, error) {
	if err := a.checkOpen(); err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]manifest.BlueprintID, 0, len(a.blueprints))
	for id := range a.blueprints {
		out = append(out, id)
	}
	slices.SortFunc(out, manifest.BlueprintID.Compare)
	return out, nil
}

// Removes the record, namespace with its images, and cgroups of blueprint id.
//
// The record goes first, so a blueprint whose namespace fails to go away is
// not created again by [Agent.Restore], which removes the namespace instead.
// Fails with an error wrapping [agent.ErrBlueprintStarted] when the blueprint
// is started.
func (a *Agent) RemoveBlueprint(ctx context.Context, id manifest.BlueprintID) (err error) {
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return err
	}
	a.blueprintOps.Lock()
	defer a.blueprintOps.Unlock()

	b, err := a.blueprint(id)
	if err != nil {
		return err
	}
	if a.isStarted(b) {
		return crex.Newf(agent.ErrBlueprintStarted, "blueprint %q is started", id)
	}
	if err := removeBlueprintRecord(a.blueprintDir, id); err != nil {
		return err
	}
	a.mu.Lock()
	delete(a.blueprints, id)
	a.mu.Unlock()
	return a.removeBlueprintNamespace(ctx, b.namespace)
}

// Creates again every blueprint whose record is in the blueprint directory,
// and starts those whose record says they are started.
//
// Must run once when the agent starts, before any other blueprint operation.
// Containers, leases, and writable snapshots left in the namespace of each
// blueprint with a record are removed first, so every worker starts from its
// image with a fresh writable layer. Blueprint namespaces with no record are
// removed. An image missing from a blueprint's store is pulled again without a
// token. A worker that fails to start is retried like one that exits.
func (a *Agent) Restore(ctx context.Context) (err error) {
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return err
	}
	a.blueprintOps.Lock()
	defer a.blueprintOps.Unlock()

	records, err := readBlueprintRecords(a.blueprintDir)
	if err != nil {
		return err
	}
	restored := make([]*blueprint, 0, len(records))
	kept := make(map[string]bool, len(records))
	for _, rec := range records {
		b, err := a.newBlueprint(rec.ID, rec.Info, rec.Images)
		if err != nil {
			return err
		}
		restored = append(restored, b)
		kept[b.namespace] = true
	}
	if err := a.clearBlueprintNamespaces(ctx, kept); err != nil {
		return err
	}

	for i, b := range restored {
		a.restoreBlueprint(ctx, b, records[i].Started)
	}
	return nil
}

// Puts the images of b back in its store, registers b, and starts it when
// started is true.
//
// Failures are logged rather than returned: a missing image is pulled again
// later, and a worker that fails to start is retried like one that exits.
func (a *Agent) restoreBlueprint(ctx context.Context, b *blueprint, started bool) {
	a.restoreImages(ctx, b)
	a.mu.Lock()
	a.blueprints[b.id] = b
	a.mu.Unlock()
	if !started {
		return
	}
	supervision, cancel := context.WithCancel(context.WithoutCancel(ctx))
	b.cancel = cancel
	a.startRestoredWorkers(ctx, b)
	a.setStarted(b, true)
	a.supervise(supervision, b)
}

// Puts the image of each service of b back in its store, logging the images
// that cannot be put back.
func (a *Agent) restoreImages(ctx context.Context, b *blueprint) {
	for _, s := range b.info.Services {
		if err := a.serviceImage(ctx, b, s, pullToken{}); err != nil {
			logFailure("cannot restore the image of a service", "cruxd pulls the image again when the service needs it.", err,
				"blueprint", b.id,
				"service", s.ID,
			)
		}
	}
}

// Starts each worker of b, a restored blueprint, logging the workers that
// fail to start, which their supervisors start again.
func (a *Agent) startRestoredWorkers(ctx context.Context, b *blueprint) {
	for _, rp := range b.replicas {
		for _, w := range rp.workers {
			if err := a.startWorker(ctx, b, rp, w); err != nil {
				logFailure("cannot start a worker of a restored blueprint", "cruxd starts the worker again after the next delay. If it keeps failing, check the service image and that containerd is running.", err, "blueprint", b.id)
			}
		}
	}
}

// Returns blueprint id described by info, not started.
//
// imgs gives the image of each service already in the blueprint's store, and
// may be nil. Replicas are ordered by slice ID.
func (a *Agent) newBlueprint(id manifest.BlueprintID, info agent.BlueprintInfo, imgs map[string]agent.ImageID) (*blueprint, error) {
	ns, err := a.blueprintNamespace(id)
	if err != nil {
		return nil, err
	}
	b := &blueprint{
		id:        id,
		info:      info,
		images:    make(map[string]agent.ImageID, len(info.Services)),
		namespace: ns,
	}
	maps.Copy(b.images, imgs)
	for _, sliceID := range slices.Sorted(maps.Keys(info.Slices)) {
		for _, desc := range info.Slices[sliceID].Replicas {
			rp, err := a.newReplica(b, sliceID, desc)
			if err != nil {
				return nil, err
			}
			b.replicas = append(b.replicas, rp)
		}
	}
	return b, nil
}

// Returns replica desc of b, which runs in slice sliceID.
//
// Its workers use the network of the instance and the variables of the
// environment of the replica.
func (a *Agent) newReplica(b *blueprint, sliceID string, desc manifest.Replica) (*replica, error) {
	rp := &replica{
		desc:   desc,
		slice:  sliceID,
		cgroup: sliceCgroup(b.namespace, sliceID),
	}
	env := b.info.Environments[desc.Environment].Variables
	for _, w := range desc.Workers {
		delays, err := retry.NewBackoff(a.restarts, restartReset)
		if err != nil {
			return nil, err
		}
		rp.workers = append(rp.workers, &worker{
			desc: w,
			opts: agent.ExecOptions{
				Env:         env,
				HostNetwork: true,
			},
			cgroup: workerCgroup(rp.cgroup, desc.ID, w.Name),
			delays: delays,
		})
	}
	return rp, nil
}

// Returns the blueprint with identity id.
//
// Fails with an error wrapping [agent.ErrBlueprintNotFound] when the instance
// does not have it.
func (a *Agent) blueprint(id manifest.BlueprintID) (*blueprint, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	b, ok := a.blueprints[id]
	if !ok {
		return nil, crex.Newf(agent.ErrBlueprintNotFound, "blueprint %q is not on the instance", id)
	}
	return b, nil
}

// Whether b is started.
func (a *Agent) isStarted(b *blueprint) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return b.started
}

// Sets whether b is started.
func (a *Agent) setStarted(b *blueprint, started bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	b.started = started
}

// Returns the record of b, with started as whether it is started.
func (b *blueprint) record(started bool) blueprintRecord {
	return blueprintRecord{
		ID:      b.id,
		Info:    b.info,
		Images:  b.images,
		Started: started,
	}
}

// Returns the state of b, with started as whether it is started.
func (b *blueprint) state(started bool) agent.Blueprint {
	st := agent.Blueprint{
		ID:       b.id,
		Started:  started,
		Replicas: make([]agent.ReplicaState, 0, len(b.replicas)),
	}
	for _, rp := range b.replicas {
		rs := agent.ReplicaState{
			ID:      rp.desc.ID,
			Service: rp.desc.Service,
			Slice:   rp.slice,
			Workers: make([]agent.WorkerState, 0, len(rp.workers)),
		}
		for _, w := range rp.workers {
			w.mu.Lock()
			rs.Workers = append(rs.Workers, agent.WorkerState{
				Name:     w.desc.Name,
				Image:    b.images[rp.desc.Service],
				Running:  w.running,
				Restarts: w.restarts,
			})
			w.mu.Unlock()
		}
		st.Replicas = append(st.Replicas, rs)
	}
	return st
}
