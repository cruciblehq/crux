package cli

import (
	"context"
	"log/slog"

	"github.com/cruciblehq/crux/crux/compute"
	"github.com/cruciblehq/crux/utils/crex"
)

// Classifies an error of 'start' ([localError]).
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
		if err := p.StartInstance(ctx, name); err != nil {
			return localStartError(err)
		}
	case compute.StateStarted:
		return localStartError(compute.ErrInstanceStarted)
	default:
		return crex.Fail(nil).
			Description("cannot start local instance").
			Reason("the local instance is in state %s, which crux does not handle", crex.Safe(state)).
			Blame(crex.BlameDeveloper).
			Err()
	}

	slog.Info("local instance started")
	return nil
}
