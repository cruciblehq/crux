package worker

import "github.com/cruciblehq/crux/crex"

// What a worker says about serving.
//
// Only a worker that is ready gets requests. Unavailable and stopping both
// keep requests away, and differ in what follows: an unavailable worker may
// be ready again, while a stopping one is about to exit on purpose, so its
// exit is expected rather than a crash.
type ReadinessState string

const (
	ReadinessStarting    ReadinessState = ""            // It has not reported since its container started.
	ReadinessReady       ReadinessState = "ready"       // It can serve, and gets requests.
	ReadinessUnavailable ReadinessState = "unavailable" // It runs, but cannot serve now, such as after losing a dependency.
	ReadinessStopping    ReadinessState = "stopping"    // It is about to exit on purpose, and will not be ready again.
)

// Returns the state as plain text.
func (s ReadinessState) String() string {
	return string(s)
}

// Checks that the state is one the worker protocol defines.
//
// Fails with [ErrInvalidReadiness].
func (s ReadinessState) Validate() error {
	switch s {
	case ReadinessStarting, ReadinessReady, ReadinessUnavailable, ReadinessStopping:
		return nil
	}
	return crex.Newf(ErrInvalidReadiness, "readiness state %q is not one the worker protocol defines", s)
}
