package workload

import (
	"github.com/cruciblehq/crux/spec/manifest"
	"github.com/cruciblehq/crux/utils/crex"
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
