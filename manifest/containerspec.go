package manifest

import (
	"github.com/cruciblehq/crux/crex"
)

// Spec of a worker's container.
//
// Holds only what Crucible models. The agent builds the OCI runtime spec of
// the container itself, so a blueprint cannot ask the runtime for anything
// the agent does not grant.
type ContainerSpec struct {

	// The container's network rules.
	//
	// These entries are derived from the deployment topology and describe the
	// allowed inbound and outbound traffic for the service. The rules are
	// validated as part of plan validation.
	Network Network `codec:"network"`
}

// Validates the container spec.
func (c *ContainerSpec) Validate() error {
	if err := c.Network.Validate(); err != nil {
		return crex.Wrap(ErrInvalidContainerSpec, err)
	}
	return nil
}
