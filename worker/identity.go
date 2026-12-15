package worker

import (
	"log/slog"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
)

// A worker of a blueprint on an instance.
type Identity struct {
	Blueprint manifest.BlueprintID `codec:"blueprint"` // Blueprint the worker belongs to.
	Service   string               `codec:"service"`   // ID of the service the worker runs.
	Replica   string               `codec:"replica"`   // ID of the replica the worker belongs to.
	Worker    string               `codec:"worker"`    // Name of the worker in its replica.
}

// Validates the identity.
//
// The blueprint must be valid, and the service, the replica, and the worker
// must be set.
func (i Identity) Validate() error {
	if err := i.Blueprint.Validate(); err != nil {
		return crex.Wrap(ErrInvalidIdentity, err)
	}
	switch {
	case i.Service == "":
		return crex.Newf(ErrInvalidIdentity, "the identity names no service")
	case i.Replica == "":
		return crex.Newf(ErrInvalidIdentity, "the identity names no replica")
	case i.Worker == "":
		return crex.Newf(ErrInvalidIdentity, "the identity names no worker")
	}
	return nil
}

// Returns the identity as a group of its four fields, for log records.
func (i Identity) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("blueprint", i.Blueprint.String()),
		slog.String("service", i.Service),
		slog.String("replica", i.Replica),
		slog.String("worker", i.Worker),
	)
}
