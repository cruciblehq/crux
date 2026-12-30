package containerd

import (
	"context"
	"log/slog"
	"maps"
	"net/netip"
	"slices"
	"sync"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
)

// One blueprint on the instance and the workers that run it.
//
// The blueprint's images and containers live in its own containerd namespace,
// and its cgroup holds one cgroup per slice. Each slice holds a cgroup for
// each replica in it, which holds a cgroup for each of its workers. While the
// blueprint runs, each worker has a goroutine of its own that supervises it,
// its containers get addresses in the blueprint's subnet, and its bindings have
// endpoints. Whether it runs, and its endpoints, are read from other goroutines,
// so [Agent.mu] guards them. The subnet changes only while no supervisor runs,
// under [Agent.blueprintOps].
type blueprint struct {
	id        bundle.BlueprintID       // The blueprint's identity.
	info      agent.BlueprintInfo      // Description the client created the blueprint from, without its token.
	images    map[string]agent.ImageID // Each service's image in the blueprint's store, by service ID.
	namespace string                   // The blueprint's containerd namespace.
	replicas  []*replica               // Replicas, ordered by slice ID.
	subnet    netip.Prefix             // The /64 of the instance's prefix its containers take addresses from; zero when its workers are stopped.
	endpoints []*endpoint              // Endpoints of the ports its bindings ask for; nil when its workers are stopped.
	running   bool                     // Whether the blueprint is running.
	cancel    context.CancelFunc       // Ends the context the supervisors run under.
	done      sync.WaitGroup           // Tracks the supervisors.
}

// Returns the placement of each of the blueprint's workers, replica by replica,
// in the order each replica declares them.
func (b *blueprint) allWorkers() []placement {
	var all []placement
	for _, rp := range b.replicas {
		for _, w := range rp.stations {
			all = append(all, placement{
				b:  b,
				rp: rp,
				w:  w,
			})
		}
	}
	return all
}

// Creates blueprint id on the instance from info, without starting it.
//
// Each service's image is put in the blueprint's store ([Agent.serviceImage]),
// and must have an entrypoint or a command. A blueprint's record is written
// without its token, so [Agent.Restore] creates it again after a restart. The
// bundle cache is trimmed afterwards ([Agent.trimCache]). Fails with
// [agent.ErrBlueprintExists] when the instance has the blueprint, and
// [agent.ErrInvalidBlueprintInfo] when info is not valid.
func (a *Agent) CreateBlueprint(ctx context.Context, id bundle.BlueprintID, info agent.BlueprintInfo) (err error) {
	defer describe(&err, "failed to create blueprint %s", id)
	defer tagUnavailable(&err)
	ctx = crex.WithLogAttrs(ctx, "blueprint", id)
	if err := a.checkOpen(); err != nil {
		return err
	}
	if err := info.Validate(); err != nil {
		return err
	}
	ns, err := a.blueprintNamespace(id)
	if err != nil {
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
	b := a.newBlueprint(id, ns, info, nil)
	if err := a.storeBlueprint(ctx, b, token); err != nil {
		return err
	}
	a.mu.Lock()
	a.blueprints[id] = b
	a.mu.Unlock()
	slog.DebugContext(ctx, "blueprint created")
	a.trimCache(ctx)
	return nil
}

// Puts every service's image in the blueprint's store, pulled with token, and
// writes the blueprint's record. Deletes the blueprint's namespace when either
// fails.
func (a *Agent) storeBlueprint(ctx context.Context, b *blueprint, token pullToken) error {
	err := a.storeAllServiceImages(ctx, b, token)
	if err == nil {
		err = writeBlueprintRecord(a.blueprintDir, b.record(false))
	}
	if err != nil {
		_ = a.deleteBlueprintNamespace(ctx, b.namespace)
	}
	return err
}

// Returns a context for the blueprint's work in the background, whose records
// name the blueprint.
//
// Work in the background, such as supervising the workers, outlives the
// request that starts it, so it never runs under the request's context.
// Otherwise its records would name a request that ended long before.
func (b *blueprint) backgroundContext() context.Context {
	return crex.WithLogAttrs(context.Background(), "blueprint", b.id)
}

// Starts the workers of blueprint id.
//
// Each worker starts from its image with a new writable layer, in its slice's
// cgroup, and starts again when it exits. Its record says it is running,
// so [Agent.Restore] starts it again after a restart. When a worker fails to
// start, the workers already running are stopped and the error returned. Fails
// with [agent.ErrBlueprintRunning] when the blueprint is running.
func (a *Agent) StartBlueprint(ctx context.Context, id bundle.BlueprintID) (err error) {
	defer describe(&err, "failed to start blueprint %s", id)
	defer tagUnavailable(&err)
	ctx = crex.WithLogAttrs(ctx, "blueprint", id)
	if err := a.checkOpen(); err != nil {
		return err
	}
	if err := id.Validate(); err != nil {
		return err
	}
	a.blueprintOps.Lock()
	defer a.blueprintOps.Unlock()

	b, err := a.blueprint(id)
	if err != nil {
		return err
	}
	if a.isRunning(b) {
		return crex.Newf(agent.ErrBlueprintRunning, "blueprint %q is running", id)
	}
	if err := a.takeSubnet(ctx, b); err != nil {
		return err
	}
	a.setEndpoints(ctx, b, newEndpointPerBoundPort(b.info, a.endpointSubnet))
	// Supervision outlives the request; it ends with StopBlueprint or Close.
	supervision, cancel := context.WithCancel(b.backgroundContext())
	b.cancel = cancel
	if err := a.startAllWorkers(ctx, b); err != nil {
		_ = a.stopAllWorkers(ctx, b)
		return err
	}
	if err := a.updateFirewall(ctx); err != nil {
		_ = a.stopAllWorkers(ctx, b)
		return err
	}
	if err := writeBlueprintRecord(a.blueprintDir, b.record(true)); err != nil {
		_ = a.stopAllWorkers(ctx, b)
		return err
	}
	a.setRunning(b, true)
	a.supervise(supervision, b)
	slog.DebugContext(ctx, "blueprint started")
	return nil
}

// Stops the workers of blueprint id.
//
// Fails with [agent.ErrBlueprintNotRunning] when the blueprint is not running.
func (a *Agent) StopBlueprint(ctx context.Context, id bundle.BlueprintID) (err error) {
	defer describe(&err, "failed to stop blueprint %s", id)
	defer tagUnavailable(&err)
	ctx = crex.WithLogAttrs(ctx, "blueprint", id)
	if err := a.checkOpen(); err != nil {
		return err
	}
	if err := id.Validate(); err != nil {
		return err
	}
	a.blueprintOps.Lock()
	defer a.blueprintOps.Unlock()

	b, err := a.blueprint(id)
	if err != nil {
		return err
	}
	if !a.isRunning(b) {
		return crex.Newf(agent.ErrBlueprintNotRunning, "blueprint %q is not running", id)
	}
	if err := writeBlueprintRecord(a.blueprintDir, b.record(false)); err != nil {
		return err
	}
	a.setRunning(b, false)
	if err := a.stopAllWorkers(ctx, b); err != nil {
		return err
	}
	slog.DebugContext(ctx, "blueprint stopped")
	return nil
}

// Returns the state of blueprint id.
func (a *Agent) ReadBlueprint(_ context.Context, id bundle.BlueprintID) (_ agent.Blueprint, err error) {
	defer describe(&err, "failed to read blueprint %s", id)
	if err := a.checkOpen(); err != nil {
		return agent.Blueprint{}, err
	}
	if err := id.Validate(); err != nil {
		return agent.Blueprint{}, err
	}
	b, err := a.blueprint(id)
	if err != nil {
		return agent.Blueprint{}, err
	}
	return b.state(a.isRunning(b)), nil
}

// Returns the blueprints on the instance, ordered by name and version.
func (a *Agent) ListBlueprints(_ context.Context) (_ []bundle.BlueprintID, err error) {
	defer describe(&err, "failed to list the blueprints")
	if err := a.checkOpen(); err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]bundle.BlueprintID, 0, len(a.blueprints))
	for id := range a.blueprints {
		out = append(out, id)
	}
	slices.SortFunc(out, bundle.BlueprintID.Compare)
	return out, nil
}

// Deletes the record, namespace with its images, and cgroups of blueprint id.
//
// The record goes first, so a blueprint whose namespace fails to go away is
// not created again by [Agent.Restore], which deletes the namespace instead.
// Fails with [agent.ErrBlueprintRunning] when the blueprint is running.
func (a *Agent) DeleteBlueprint(ctx context.Context, id bundle.BlueprintID) (err error) {
	defer describe(&err, "failed to delete blueprint %s", id)
	defer tagUnavailable(&err)
	ctx = crex.WithLogAttrs(ctx, "blueprint", id)
	if err := a.checkOpen(); err != nil {
		return err
	}
	if err := id.Validate(); err != nil {
		return err
	}
	a.blueprintOps.Lock()
	defer a.blueprintOps.Unlock()

	b, err := a.blueprint(id)
	if err != nil {
		return err
	}
	if a.isRunning(b) {
		return crex.Newf(agent.ErrBlueprintRunning, "blueprint %q is running", id)
	}
	if err := removeBlueprintRecord(a.blueprintDir, id); err != nil {
		return err
	}
	a.mu.Lock()
	delete(a.blueprints, id)
	a.mu.Unlock()
	if err := a.deleteBlueprintNamespace(ctx, b.namespace); err != nil {
		return err
	}
	slog.DebugContext(ctx, "blueprint deleted")
	return nil
}

// Returns blueprint id described by info, in containerd namespace ns, not
// running.
//
// imgs gives each service's image already in the blueprint's store, and may be
// nil. Replicas are ordered by slice ID.
func (a *Agent) newBlueprint(id bundle.BlueprintID, ns string, info agent.BlueprintInfo, imgs map[string]agent.ImageID) *blueprint {
	b := &blueprint{
		id:        id,
		info:      info,
		images:    make(map[string]agent.ImageID, len(info.Services)),
		namespace: ns,
	}
	maps.Copy(b.images, imgs)
	for _, sliceID := range slices.Sorted(maps.Keys(info.Slices)) {
		for _, desc := range info.Slices[sliceID].Replicas {
			b.replicas = append(b.replicas, a.newReplica(b, sliceID, desc))
		}
	}
	return b
}

// Returns the blueprint with identity id.
//
// Fails with [agent.ErrBlueprintNotFound] when the instance does not have it.
func (a *Agent) blueprint(id bundle.BlueprintID) (*blueprint, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	b, ok := a.blueprints[id]
	if !ok {
		return nil, crex.Newf(agent.ErrBlueprintNotFound, "blueprint %q is not on the instance", id)
	}
	return b, nil
}

// Returns every blueprint on the instance, in no particular order.
func (a *Agent) allBlueprints() []*blueprint {
	a.mu.Lock()
	defer a.mu.Unlock()
	all := make([]*blueprint, 0, len(a.blueprints))
	for _, b := range a.blueprints {
		all = append(all, b)
	}
	return all
}

// Whether b is running.
func (a *Agent) isRunning(b *blueprint) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return b.running
}

// Sets whether b is running.
func (a *Agent) setRunning(b *blueprint, running bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	b.running = running
}

// Returns the blueprint's record, with running as whether it is running.
func (b *blueprint) record(running bool) blueprintRecord {
	return blueprintRecord{
		ID:      b.id,
		Info:    b.info,
		Images:  b.images,
		Running: running,
	}
}

// Returns the blueprint's state, with running as whether it is running.
func (b *blueprint) state(running bool) agent.Blueprint {
	st := agent.Blueprint{
		ID:       b.id,
		Running:  running,
		Replicas: make([]agent.ReplicaState, 0, len(b.replicas)),
	}
	for _, rp := range b.replicas {
		rs := agent.ReplicaState{
			ID:      rp.desc.ID,
			Service: rp.desc.Service,
			Slice:   rp.slice,
			Workers: make([]agent.WorkerState, 0, len(rp.stations)),
		}
		for _, w := range rp.stations {
			w.mu.Lock()
			rs.Workers = append(rs.Workers, agent.WorkerState{
				Name:      w.desc.Name,
				Image:     b.images[rp.desc.Service],
				Running:   w.running,
				Readiness: w.readiness,
				Restarts:  w.restarts,
			})
			w.mu.Unlock()
		}
		st.Replicas = append(st.Replicas, rs)
	}
	return st
}
