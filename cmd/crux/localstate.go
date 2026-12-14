package cli

import (
	"context"
	"fmt"

	"github.com/cruciblehq/crux/crux/compute"
)

// Represents the 'crux local state' command.
type LocalStateCmd struct{}

// Shows the current state of the local instance.
func (c *LocalStateCmd) Run(ctx context.Context) error {
	p, err := compute.ProviderFor(compute.Local)
	if err != nil {
		return localStateError(err)
	}
	name := compute.DefaultLocalInstanceID()

	state, err := p.ReadInstanceState(ctx, name)
	if err != nil {
		return localStateError(err)
	}

	fmt.Println(state)
	return nil
}

// Classifies an error of 'state' ([localError]).
func localStateError(err error) error {
	return localError(err, "cannot read local instance state", "Run 'crux local start' to start the local instance first.")
}
