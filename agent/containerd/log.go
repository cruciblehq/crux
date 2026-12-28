package containerd

import (
	"context"
	"log/slog"

	"github.com/cruciblehq/crux/crex"
)

// Logs err, a failure of background work, at error level for whoever runs
// the agent ([backgroundFailure]).
//
// The record carries ctx's log attributes, and attrs as key and value pairs
// naming what else the failure concerns.
func logFailure(ctx context.Context, description, recovery string, err error, attrs ...any) {
	crex.LogError(ctx, backgroundFailure(description, recovery, err), attrs...)
}

// Returns err described as a failure of background work, as whoever runs the
// agent reads it.
//
// The description names the step that failed. The recovery, when not empty,
// says what whoever runs the agent can do, and replaces the one err gives.
func backgroundFailure(description, recovery string, err error) error {
	b := crex.From(err).Description(description)
	if recovery != "" {
		b.Recovery(recovery)
	}
	return b.Err()
}

// Logs err, a failure of background work that the agent recovers from on its
// own, at debug level.
//
// The description names the step that failed. The record carries ctx's log
// attributes, and attrs as key and value pairs naming what else the failure
// concerns.
func logHandledFailure(ctx context.Context, description string, err error, attrs ...any) {
	failure := crex.From(err).
		Description(description).
		Err()
	slog.DebugContext(ctx, description, append(attrs, slog.Any("error", failure))...)
}
