package cli

import (
	"context"
	"log/slog"

	"github.com/cruciblehq/crux/compute"
)

// Represents the 'crux local stop' command.
type LocalStopCmd struct{}

// Stops the local instance.
func (c *LocalStopCmd) Run(ctx context.Context) error {
	slog.Info("stopping local instance...")

	p, err := compute.ProviderFor(compute.Local)
	if err != nil {
		return err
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
		return localStopError(compute.ErrInstanceNotStarted)
	}

	if err := p.StopInstance(ctx, name); err != nil {
		return localStopError(err)
	}

	slog.Info("local instance stopped")
	return nil
}

// Returns a user error for a failed 'stop' when the cause is a known local
// instance state.
func localStopError(err error) error {
	return localError(err, "cannot stop local instance", "Run 'crux local start' to start the local instance.")
}
