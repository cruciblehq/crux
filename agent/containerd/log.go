package containerd

import (
	"log/slog"

	"github.com/cruciblehq/crux/crex"
)

// Recoveries of the failures the agent logs from its background work.
const (
	recoveryContainerd = "Check that containerd is running."
	recoveryWorker     = "cruxd starts the worker again after the next delay. If it keeps failing, check the service image and that containerd is running."
	recoveryCache      = "cruxd trims the cache again the next time it imports a package or creates a blueprint. If it keeps failing, check that the cache directory can be read and written."
	recoverySocket     = "cruxd removes what the socket left the next time it starts."
	recoveryLease      = "Restart cruxd, which removes the containers and images that leases left behind."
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
