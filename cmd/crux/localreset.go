package main

import (
	"context"
	"log/slog"

	"github.com/cruciblehq/crux/compute"
)

// Classifies an error of 'reset' ([localError]).
func localResetError(err error) error {
	return localError(err, "failed to reset local instance", "Run 'crux local start' to start the local instance first.")
}

// Represents the 'crux local reset' command.
type LocalResetCmd struct{}

// Deletes the local instance if it exists and creates it again from scratch.
//
// Creating the instance also starts it.
func (c *LocalResetCmd) Run(ctx context.Context) error {
	slog.InfoContext(ctx, "resetting local instance...")

	p, err := providerFor(compute.Local)
	if err != nil {
		return localResetError(err)
	}

	name := compute.DefaultLocalInstanceID()
	state, err := p.ReadInstanceState(ctx, name)
	if err != nil {
		return localResetError(err)
	}
	if state == compute.StateRunning {
		if err := p.StopInstance(ctx, name); err != nil {
			return localResetError(err)
		}
	}
	if state != compute.StateNotCreated {
		if err := p.DeleteInstance(ctx, name); err != nil {
			return localResetError(err)
		}
	}

	if err := createLocal(ctx, p, localResetError); err != nil {
		return err
	}

	slog.InfoContext(ctx, "local instance reset")
	return nil
}
