package manifest

import "github.com/cruciblehq/crux/utils/crex"

// Compute and network resources allocated by the blueprint builder.
//
// The blueprint builder populates the pool based on the compute and network
// requirements declared by services in the blueprint. The pool is included in
// the plan so that the executor can provision the resources and apply the
// configurations when deploying the services.
type Infrastructure struct {

	// Compute of the plan, by compute ID.
	//
	// Slices refer to compute by ID. The executor provisions each compute,
	// boots an instance on it, and sends the instance its slices.
	Compute map[string]Compute `codec:"compute,omitempty"`

	// Perimeter network rules of each compute, by compute ID.
	Networks map[string]Network `codec:"networks,omitempty"`
}

// Validates all compute and network entries in the pool.
func (i *Infrastructure) Validate() error {
	for id, c := range i.Compute {
		if err := c.Validate(); err != nil {
			return crex.AtName(crex.Wrap(ErrInvalidInfrastructure, err), "compute", id)
		}
	}
	for id, n := range i.Networks {
		if err := n.Validate(); err != nil {
			return crex.AtName(crex.Wrap(ErrInvalidInfrastructure, err), "network", id)
		}
	}
	return nil
}
