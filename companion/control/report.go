package control

import (
	"github.com/cruciblehq/crux/cgroup"
	"github.com/cruciblehq/crux/companion"
	"github.com/cruciblehq/crux/crex"
)

// Something a worker told its companion, passed on to the agent.
//
// The companion adds the cgroup of the process that sent it, which it gets from
// the kernel rather than from the worker. That tells the agent which of the
// worker's containers the report came from.
type Report struct {
	Cgroup    string                    `codec:"cgroup"`    // Cgroup of the process that sent the report.
	Readiness companion.WorkerReadiness `codec:"readiness"` // What the worker says about serving.
}

// Checks that the report's cgroup is a proper path in the cgroup hierarchy
// ([cgroup.Validate]), and that its readiness is one a worker can report
// ([companion.WorkerReadiness.Validate]).
//
// Fails with [ErrInvalidReport].
func (r Report) Validate() error {
	if err := cgroup.Validate(r.Cgroup); err != nil {
		return crex.Wrap(ErrInvalidReport, err)
	}
	if err := r.Readiness.Validate(); err != nil {
		return crex.Wrap(ErrInvalidReport, err)
	}
	return nil
}
