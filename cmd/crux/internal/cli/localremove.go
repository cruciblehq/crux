package cli

import (
	"context"
	"log/slog"

	"github.com/cruciblehq/crux/compute"
)

// Represents the 'crux local remove' command.
type LocalRemoveCmd struct{}

// Removes the local instance and all its data.
func (c *LocalRemoveCmd) Run(ctx context.Context) error {
	slog.Info("removing local instance...")

	p, err := compute.ProviderFor(compute.Local)
	if err != nil {
		return err
	}
	name := compute.DefaultLocalInstanceID()

	state, err := p.ReadInstanceState(ctx, name)
	if err != nil {
		return localRemoveError(err)
	}
	if state == compute.StateNotCreated {
		return localRemoveError(compute.ErrInstanceNotFound)
	}

	if err := p.RemoveInstance(ctx, name); err != nil {
		return localRemoveError(err)
	}

	slog.Info("local instance removed")
	return nil
}

// Returns a user error for a failed 'remove' when the cause is a known
// local instance state.
func localRemoveError(err error) error {
	return localError(err, "cannot remove local instance", "Run 'crux local start' to start the local instance first.")
}
