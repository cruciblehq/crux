package worker

import "github.com/cruciblehq/crux/crex"

// What a worker says about serving, as it reports it.
//
// Readiness is the worker's intent, not evidence that it serves. The worker
// reports it whenever it changes. Until a worker reports, after its container
// starts, it is starting, and gets no requests. The state covers every port
// of the worker.
type Readiness struct {
	State ReadinessState `codec:"state"` // What the worker says about serving.
}

// Checks that the readiness holds a state a worker can report.
//
// A worker reports that it is ready, unavailable, or stopping. Starting is
// only what a worker is until it reports, so it cannot be reported. Fails
// with [ErrInvalidReadiness].
func (r Readiness) Validate() error {
	if err := r.State.Validate(); err != nil {
		return err
	}
	if r.State == ReadinessStarting {
		return crex.Newf(ErrInvalidReadiness, "the report names no state")
	}
	return nil
}
