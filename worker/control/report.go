package control

import (
	"github.com/cruciblehq/crux/cgroup"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/worker"
)

// What a server passes on to the agent from the worker it serves.
type Report struct {
	Cgroup    string           `codec:"cgroup"`    // Cgroup of the worker's process that made the report.
	Readiness worker.Readiness `codec:"readiness"` // The worker's readiness, as it reports it.
}

// Checks that the cgroup is a clean path below the root of the cgroup
// hierarchy ([cgroup.Validate]).
//
// Fails with [ErrInvalidReport].
func (r Report) Validate() error {
	if err := cgroup.Validate(r.Cgroup); err != nil {
		return crex.Wrap(ErrInvalidReport, err)
	}
	return nil
}
