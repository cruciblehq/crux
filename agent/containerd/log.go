package containerd

import (
	"log/slog"

	"github.com/cruciblehq/crux/crex"
)

// Logs err, a failure of background work, for whoever runs the agent.
//
// The description says what failed and the recovery is meant for whoever runs
// the agent. attrs are key and value pairs naming what the failure concerns.
func logFailure(description, recovery string, err error, attrs ...any) {
	failure := crex.From(err).
		Description(description).
		Recovery(recovery).
		Err()
	crex.LogError(slog.Default(), failure, attrs...)
}
