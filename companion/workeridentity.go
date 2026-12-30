package companion

import (
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
)

// A worker of a blueprint on an instance.
type WorkerIdentity struct {
	Blueprint bundle.BlueprintID `codec:"blueprint"` // Blueprint the worker belongs to.
	Service   string             `codec:"service"`   // ID of the service the worker runs.
	Replica   string             `codec:"replica"`   // ID of the replica the worker belongs to.
	Worker    string             `codec:"worker"`    // The worker's name in its replica.
}

// Validates the identity.
//
// The blueprint must be valid, and the service, the replica, and the worker
// must be set.
func (i WorkerIdentity) Validate() error {
	if err := i.Blueprint.Validate(); err != nil {
		return crex.Wrap(ErrInvalidWorkerIdentity, err)
	}
	switch {
	case i.Service == "":
		return crex.Newf(ErrInvalidWorkerIdentity, "the identity names no service")
	case i.Replica == "":
		return crex.Newf(ErrInvalidWorkerIdentity, "the identity names no replica")
	case i.Worker == "":
		return crex.Newf(ErrInvalidWorkerIdentity, "the identity names no worker")
	}
	return nil
}

// Returns the identity's four fields as key and value pairs for log records.
//
// The pairs are flat rather than a group, so a record about a worker has the
// same keys as a record about its blueprint or its replica.
func (i WorkerIdentity) LogAttrs() []any {
	return []any{
		"blueprint", i.Blueprint.String(),
		"service", i.Service,
		"replica", i.Replica,
		"worker", i.Worker,
	}
}
