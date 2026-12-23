package bundle

import "github.com/cruciblehq/crux/crex"

// Compute allocated by the blueprint builder.
//
// The plan holds it so that the executor can provision the compute and boot
// an instance on each.
type Infrastructure struct {

	// The plan's compute, by compute ID.
	//
	// Slices refer to compute by ID. The executor provisions each compute,
	// boots an instance on it, and sends the instance its slices.
	Compute map[string]Compute `codec:"compute,omitempty"`
}

// Validates all compute entries.
func (i *Infrastructure) Validate() error {
	for id, c := range i.Compute {
		if err := c.Validate(); err != nil {
			return crex.AtName(crex.Wrap(ErrInvalidInfrastructure, err), "compute", id)
		}
	}
	return nil
}
