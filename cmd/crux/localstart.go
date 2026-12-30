package main

import (
	"context"
	"log/slog"

	"github.com/cruciblehq/crux/compute"
	"github.com/cruciblehq/crux/crex"
)

// Classifies an error of 'start' ([localError]).
func localStartError(err error) error {
	return localError(err, "failed to start local instance", "Run 'crux local reset' to create the local instance again.")
}

// Represents the 'crux local start' command.
type LocalStartCmd struct{}

// Creates the local instance if needed and starts it.
func (c *LocalStartCmd) Run(ctx context.Context) error {
	slog.InfoContext(ctx, "starting local instance...")

	p, err := providerFor(compute.Local)
	if err != nil {
		return localStartError(err)
	}

	name := compute.DefaultLocalInstanceID()
	state, err := p.ReadInstanceState(ctx, name)
	if err != nil {
		return localStartError(err)
	}

	switch state {
	case compute.StateNotCreated:
		if err := createLocal(ctx, p, localStartError); err != nil {
			return err
		}
	case compute.StateStopped:
		if err := startInstance(ctx, p, name, name); err != nil {
			return localStartError(err)
		}
	case compute.StateRunning:
		return localStartError(compute.ErrInstanceRunning)
	default:
		return crex.Fail(nil).
			Description("failed to start local instance").
			Reason("the local instance is in state %s, which crux does not handle", crex.Safe(state)).
			Blame(crex.BlameDeveloper).
			Err()
	}

	slog.InfoContext(ctx, "local instance started")
	return nil
}
