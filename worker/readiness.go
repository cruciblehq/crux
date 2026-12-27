package worker

// Whether a worker can serve, as the worker reports it.
//
// A worker reports ready once it has started, and not ready whenever it
// cannot serve, such as after losing a dependency. The state covers every
// port of the worker. A worker that never reports is never ready.
type Readiness struct {
	Ready bool `codec:"ready"` // Whether the worker can serve.
}
