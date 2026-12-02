package cli

import (
	"context"
	"fmt"

	"github.com/cruciblehq/crux/compute"
)

// Represents the 'crux local state' command.
type LocalStateCmd struct{}

// Shows the current state of the local instance.
func (c *LocalStateCmd) Run(ctx context.Context) error {
	p, err := compute.ProviderFor(compute.Local)
	if err != nil {
		return err
	}
	name := compute.DefaultLocalInstanceID()

	state, err := p.ReadInstanceState(ctx, name)
	if err != nil {
		return localError(err, "cannot read local instance state", "Run 'crux local start' to start the local instance first.")
	}

	fmt.Println(state)
	return nil
}
