package companion

import "github.com/cruciblehq/crux/crex"

// What a worker says about serving.
//
// Only a worker that is ready gets requests. Unavailable and stopping both
// keep requests away, and differ in what follows; an unavailable worker may
// be ready again, while a stopping one is about to exit on purpose, so its
// exit is expected rather than a crash.
type WorkerReadinessState string

const (
	WorkerReadinessStarting    WorkerReadinessState = ""            // It has not reported since its container started.
	WorkerReadinessReady       WorkerReadinessState = "ready"       // It can serve, and gets requests.
	WorkerReadinessUnavailable WorkerReadinessState = "unavailable" // It runs, but cannot serve now, such as after losing a dependency.
	WorkerReadinessStopping    WorkerReadinessState = "stopping"    // It is about to exit on purpose, and will not be ready again.
)

// Returns the state as plain text.
func (s WorkerReadinessState) String() string {
	return string(s)
}

// Checks that the state is one the companion protocol defines.
//
// Fails with [ErrInvalidWorkerReadiness].
func (s WorkerReadinessState) Validate() error {
	switch s {
	case WorkerReadinessStarting, WorkerReadinessReady, WorkerReadinessUnavailable, WorkerReadinessStopping:
		return nil
	}
	return crex.Newf(ErrInvalidWorkerReadiness, "readiness state %q is not one the companion protocol defines", s)
}
