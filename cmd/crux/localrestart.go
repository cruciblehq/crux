package main

import (
	"context"
	"log/slog"

	"github.com/cruciblehq/crux/compute"
)

// Classifies an error of 'restart' ([localError]).
func localRestartError(err error) error {
	return localError(err, "failed to restart local instance", "Run 'crux local start' instead of 'crux local restart'.")
}

// Represents the 'crux local restart' command.
type LocalRestartCmd struct{}

// Stops the local instance if it is running, then starts it, keeping its data.
func (c *LocalRestartCmd) Run(ctx context.Context) error {
	slog.InfoContext(ctx, "restarting local instance...")

	p, err := providerFor(compute.Local)
	if err != nil {
		return localRestartError(err)
	}
	name := compute.DefaultLocalInstanceID()

	state, err := p.ReadInstanceState(ctx, name)
	if err != nil {
		return localRestartError(err)
	}
	switch state {
	case compute.StateNotCreated:
		return localRestartError(compute.ErrInstanceNotFound)
	case compute.StateRunning:
		if err := p.StopInstance(ctx, name); err != nil {
			return localRestartError(err)
		}
	}

	if err := startInstance(ctx, p, name, name); err != nil {
		return localRestartError(err)
	}

	slog.InfoContext(ctx, "local instance restarted")
	return nil
}
