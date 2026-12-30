package main

import (
	"context"
	"fmt"

	"github.com/cruciblehq/crux/compute"
)

// Represents the 'crux local state' command.
type LocalStateCmd struct{}

// Shows the local instance's current state.
func (c *LocalStateCmd) Run(ctx context.Context) error {
	p, err := providerFor(compute.Local)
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
	return localError(err, "failed to read local instance state", "Run 'crux local start' to start the local instance first.")
}
