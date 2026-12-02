package cli

import (
	"context"
	"log/slog"

	"github.com/cruciblehq/crux/compute"
	"github.com/cruciblehq/utils-go/crex"
)

// Returns a user error for a failed 'start' when the cause is a known
// local instance state.
func localStartError(err error) error {
	return localError(err, "cannot start local instance", "Run 'crux local reset' to create the local instance again.")
}

// Represents the 'crux local start' command.
type LocalStartCmd struct{}

// Creates the local instance if needed and starts it.
func (c *LocalStartCmd) Run(ctx context.Context) error {
	slog.Info("starting local instance...")

	p, err := compute.ProviderFor(compute.Local)
	if err != nil {
		return err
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
		if err := p.StartInstance(ctx, name); err != nil {
			return localStartError(err)
		}
	case compute.StateStarted:
		return localStartError(compute.ErrInstanceStarted)
	default:
		return crex.Newf(ErrUnexpectedState, "cannot start, local instance is %s", state)
	}

	slog.Info("local instance started")
	return nil
}
