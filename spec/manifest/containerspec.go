package manifest

import (
	"github.com/cruciblehq/crux/utils/crex"
	"github.com/opencontainers/runtime-spec/specs-go"
)

// Spec of a worker's container.
//
// Covers what the OCI runtime applies when it creates the container: the OCI
// runtime spec, the network rules of the container, and related settings.
type ContainerSpec struct {

	// Full OCI runtime spec passed to the OCI runtime at container creation.
	//
	// Contains namespaces, capabilities, seccomp filter, cgroup device rules,
	// mounts, environment, and every other setting the OCI runtime applies.
	OCI specs.Spec `codec:"oci"`

	// Network rules of the container.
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
