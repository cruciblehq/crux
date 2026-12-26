package containerd

import (
	"log/slog"

	"github.com/cruciblehq/crux/crex"
)

// Logs err, a failure of background work, at error level for whoever runs
// the agent.
//
// The description names the step that failed. The recovery, when not empty,
// says what whoever runs the agent can do, and replaces the one err gives.
// attrs are key and value pairs naming what the failure concerns.
func logFailure(description, recovery string, err error, attrs ...any) {
	b := crex.From(err).Description(description)
	if recovery != "" {
		b.Recovery(recovery)
	}
	crex.LogError(slog.Default(), b.Err(), attrs...)
}

// Logs err, a failure of background work that the agent recovers from on its
// own, at debug level.
//
// The description names the step that failed. attrs are key and value pairs
// naming what the failure concerns.
func logHandledFailure(description string, err error, attrs ...any) {
	failure := crex.From(err).
		Description(description).
		Err()
	slog.Debug(description, append(attrs, slog.Any("error", failure))...)
}
