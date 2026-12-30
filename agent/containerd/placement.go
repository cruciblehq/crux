package containerd

import (
	"context"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
)

// Where a worker sits in its blueprint: its station, replica, and blueprint.
//
// The agent keeps each blueprint as a tree. The blueprint holds its replicas,
// and each replica holds its workers' stations. Nothing points back up the
// tree, so code that acts on a worker and needs its replica or its blueprint
// gets the three together. The zero value has no worker, as for a container
// that a client creates.
type placement struct {
	b  *blueprint // The worker's blueprint; nil for no worker.
	rp *replica   // The worker's replica; nil for no worker.
	w  *station   // The worker's station; nil for no worker.
}

// Returns ctx with log attributes that name the worker, its replica, and its
// service.
//
// The blueprint is not among them, since a context about a worker comes from
// one about its blueprint, which names it already.
func (pl placement) withLogAttrs(ctx context.Context) context.Context {
	return crex.WithLogAttrs(ctx,
		"service", pl.rp.desc.Service,
		"replica", pl.rp.desc.ID,
		"worker", pl.w.desc.Name,
	)
}

// Wraps err, a failure of the worker, with where the worker is in its
// blueprint.
func (pl placement) at(err error) error {
	return crex.AtName(crex.AtName(err, "worker", pl.w.desc.Name), "replica", pl.rp.desc.ID)
}

// Fails with [bundle.ErrInvalidProfile] when the placement has no worker, for
// a profile that acts on one.
func (pl placement) checkWorker() error {
	if pl.w != nil {
		return nil
	}
	return crex.Fail(bundle.ErrInvalidProfile).
		Reason("the profile acts on a worker, and no worker runs in the container").
		Public().
		Err()
}

// Returns the containerd namespace and the parent cgroup of a container at
// this placement.
//
// They are the worker's blueprint's namespace and the worker's cgroup. A
// container that no worker runs in goes in the agent's own namespace, given
// as agentNamespace, below that namespace's cgroup.
func (pl placement) home(agentNamespace string) (string, string) {
	if pl.w == nil {
		return agentNamespace, namespaceCgroup(agentNamespace)
	}
	return pl.b.namespace, pl.w.cgroup
}
