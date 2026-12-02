package cli

import (
	"context"
	"log/slog"

	"github.com/cruciblehq/crux/compute"
)

// Returns a user error for a failed 'restart' when the cause is a known
// local instance state.
func localRestartError(err error) error {
	return localError(err, "cannot restart local instance", "Run 'crux local start' instead of 'crux local restart'.")
}

// Represents the 'crux local restart' command.
type LocalRestartCmd struct{}

// Stops the local instance if it is started, then starts it, keeping its data.
func (c *LocalRestartCmd) Run(ctx context.Context) error {
	slog.Info("restarting local instance...")

	p, err := compute.ProviderFor(compute.Local)
	if err != nil {
		return err
	}
	name := compute.DefaultLocalInstanceID()

	state, err := p.ReadInstanceState(ctx, name)
	if err != nil {
		return localRestartError(err)
	}
	switch state {
	case compute.StateNotCreated:
		return localRestartError(compute.ErrInstanceNotFound)
	case compute.StateStarted:
		if err := p.StopInstance(ctx, name); err != nil {
			return localRestartError(err)
		}
	}

	if err := p.StartInstance(ctx, name); err != nil {
		return localRestartError(err)
	}

	slog.Info("local instance restarted")
	return nil
}
