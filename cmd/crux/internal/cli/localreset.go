package cli

import (
	"context"
	"log/slog"

	"github.com/cruciblehq/crux/compute"
)

// Returns a user error for a failed 'reset' when the cause is a known
// local instance state.
func localResetError(err error) error {
	return localError(err, "cannot reset local instance", "Run 'crux local start' to start the local instance first.")
}

// Represents the 'crux local reset' command.
type LocalResetCmd struct{}

// Removes the local instance if it exists and creates it again from scratch.
//
// Creating the instance also starts it.
func (c *LocalResetCmd) Run(ctx context.Context) error {
	slog.Info("resetting local instance...")

	p, err := compute.ProviderFor(compute.Local)
	if err != nil {
		return err
	}

	name := compute.DefaultLocalInstanceID()
	state, err := p.ReadInstanceState(ctx, name)
	if err != nil {
		return localResetError(err)
	}
	if state == compute.StateStarted {
		if err := p.StopInstance(ctx, name); err != nil {
			return localResetError(err)
		}
	}
	if state != compute.StateNotCreated {
		if err := p.RemoveInstance(ctx, name); err != nil {
			return localResetError(err)
		}
	}

	if err := createLocal(ctx, p, localResetError); err != nil {
		return err
	}

	slog.Info("local instance reset complete")
	return nil
}
