package main

import (
	"context"
	"log/slog"

	"github.com/cruciblehq/crux/compute"
)

// Represents the 'crux local stop' command.
type LocalStopCmd struct{}

// Stops the local instance.
func (c *LocalStopCmd) Run(ctx context.Context) error {
	slog.InfoContext(ctx, "stopping local instance...")

	p, err := providerFor(compute.Local)
	if err != nil {
		return localStopError(err)
	}
	name := compute.DefaultLocalInstanceID()

	state, err := p.ReadInstanceState(ctx, name)
	if err != nil {
		return localStopError(err)
	}
	switch state {
	case compute.StateNotCreated:
		return localStopError(compute.ErrInstanceNotFound)
	case compute.StateStopped:
		return localStopError(compute.ErrInstanceNotRunning)
	}

	if err := p.StopInstance(ctx, name); err != nil {
		return localStopError(err)
	}

	slog.InfoContext(ctx, "local instance stopped")
	return nil
}

// Classifies an error of 'stop' ([localError]).
func localStopError(err error) error {
	return localError(err, "failed to stop local instance", "Run 'crux local start' to start the local instance.")
}
