package containerd

import (
	"errors"

	"github.com/containerd/errdefs"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// Adds [agent.ErrUnavailable] to *err when containerd could not be reached.
//
// The exported methods that call containerd defer it, so a request that fails
// because containerd is down is answered as unavailable, and may be tried again.
func tagUnavailable(err *error) {
	if *err != nil && errdefs.IsUnavailable(*err) && !errors.Is(*err, agent.ErrUnavailable) {
		*err = crex.From(*err).
			Is(agent.ErrUnavailable).
			Transient().
			Err()
	}
}

// Describes *err, when it is not nil, with what failed, given by format and
// args.
//
// The exported methods defer it, so every failure they return names the
// operation that failed.
func describe(err *error, format string, args ...any) {
	if *err != nil {
		*err = crex.From(*err).
			Description(format, args...).
			Err()
	}
}
